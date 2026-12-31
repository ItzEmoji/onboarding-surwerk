package pictures

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/settings"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

const (
	checkAgain = 24 * time.Hour
	retryAfter = time.Hour // if the service did not answer
)

// ErrGravatarOff means that no administrator has allowed the service.
var ErrGravatarOff = texts.NewError(texts.GravatarOff)

// Service manages the profile pictures.
type Service struct {
	Store  store.Store
	Now    func() time.Time
	Client *http.Client  // for Gravatar; see NewClient
	wake   chan struct{} // tells Work that somebody chose Gravatar
	busy   sync.Mutex    // decoding needs memory, so one file at a time
}

// New returns the service.
func New(data store.Store, now func() time.Time) *Service {
	return &Service{Store: data, Now: now, Client: NewClient(), wake: make(chan struct{}, 1)}
}

// NewClient returns a client that gives up quickly and never follows a
// redirect, so that requests only go to the configured address.
func NewClient() *http.Client {
	return &http.Client{Timeout: 5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

// Wake receives a value when Refresh has something to do.
func (s *Service) Wake() <-chan struct{} { return s.wake }

// Upload stores a picture that the user has chosen.
func (s *Service) Upload(ctx context.Context, userID int64, file []byte, crop Crop) error {
	s.busy.Lock()
	picture, err := Normalize(file, crop)
	s.busy.Unlock()
	if err != nil {
		return &Problem{texts.Quote(err)}
	}
	return s.change(ctx, userID, func(tx *store.Tx, user *model.User) error {
		user.PictureSource = model.OwnPicture
		return s.save(tx, user, picture)
	})
}

// Problem is something that the user can solve.
type Problem struct{ Message texts.Phrase }

// Error returns the message in English, for the server log.
func (e *Problem) Error() string { return e.Message.In(texts.English) }

// In returns the message for the user.
func (e *Problem) In(l texts.Language) string { return e.Message.In(l) }

// UseInitials removes the picture.
func (s *Service) UseInitials(ctx context.Context, userID int64) error {
	return s.change(ctx, userID, func(_ *store.Tx, user *model.User) error {
		user.PictureSource = model.Initials
		return nil
	})
}

// RemoveFor lets an administrator remove the picture of somebody.
func (s *Service) RemoveFor(ctx context.Context, actor model.User, userID int64) error {
	return s.change(ctx, userID, func(tx *store.Tx, user *model.User) error {
		user.PictureSource = model.Initials
		return tx.Log.Insert(&model.LogEntry{At: s.Now(), Actor: actor.Name, Text: texts.LogPictureRemoved.With(user.Username).String()})
	})
}

// UseGravatar shows the picture of the service as soon as Refresh has loaded it.
func (s *Service) UseGravatar(ctx context.Context, userID int64) error {
	err := s.change(ctx, userID, func(tx *store.Tx, user *model.User) error {
		values, err := settings.Load(tx)
		if err != nil {
			return err
		}
		if !values.Bool(settings.Gravatar) {
			return &Problem{texts.GravatarOff}
		}
		if strings.TrimSpace(user.Email) == "" {
			return &Problem{texts.GravatarNeedsEmail}
		}
		user.PictureSource = model.Gravatar
		return nil
	})
	if err == nil {
		select {
		case s.wake <- struct{}{}:
		default: // Refresh already knows
		}
	}
	return err
}

// change removes the old picture and saves what fn has decided.
func (s *Service) change(ctx context.Context, userID int64, fn func(*store.Tx, *model.User) error) error {
	return s.Store.Update(ctx, func(tx *store.Tx) error {
		user, err := tx.Users.Lock(userID)
		if err != nil {
			return err
		}
		if err := remove(tx, &user); err != nil {
			return err
		}
		return errors.Join(fn(tx, &user), tx.Users.Update(user))
	})
}

func remove(tx *store.Tx, user *model.User) error {
	user.Picture = ""
	old, err := store.One(tx.Pictures, store.Eq{"user_id": user.ID})
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	return errors.Join(err, tx.Pictures.Delete(old.ID))
}

// save stores a picture. An empty one notes that the service has none.
func (s *Service) save(tx *store.Tx, user *model.User, picture []byte) error {
	if err := remove(tx, user); err != nil {
		return err
	}
	if len(picture) > 0 {
		sum := sha256.Sum256(picture)
		user.Picture = hex.EncodeToString(sum[:8])
	}
	return tx.Pictures.Insert(&model.Picture{UserID: user.ID, Data: base64.StdEncoding.EncodeToString(picture), CheckAt: s.Now().Add(checkAgain)})
}

// Load returns the JPEG file of a user.
func (s *Service) Load(ctx context.Context, userID int64) (file []byte, err error) {
	err = s.Store.View(ctx, func(tx *store.Tx) error {
		picture, err := store.One(tx.Pictures, store.Eq{"user_id": userID})
		if err != nil {
			return err
		}
		file, err = base64.StdEncoding.DecodeString(picture.Data)
		if err == nil && len(file) == 0 {
			return store.ErrNotFound
		}
		return err
	})
	return file, err
}

// Hash is the name of an email address at the service. Gravatar documents it
// at https://docs.gravatar.com/general/hash/.
func Hash(email string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(email))))
	return hex.EncodeToString(sum[:])
}

// Refresh loads new and outdated pictures from the service. Pages never wait
// for it. If the service is switched off, everybody gets the initials back.
func (s *Service) Refresh(ctx context.Context) error {
	var due []model.User
	var values settings.Values
	err := s.Store.View(ctx, func(tx *store.Tx) (err error) {
		due = nil
		if values, err = settings.Load(tx); err != nil {
			return err
		}
		users, err := tx.Users.Find(store.Eq{"picture_source": model.Gravatar})
		if err != nil {
			return err
		}
		for _, user := range users {
			picture, err := store.One(tx.Pictures, store.Eq{"user_id": user.ID})
			missing := errors.Is(err, store.ErrNotFound)
			if err != nil && !missing {
				return err
			}
			if !values.Bool(settings.Gravatar) && !missing || values.Bool(settings.Gravatar) && user.MayEnter() && (missing || !s.Now().Before(picture.CheckAt)) {
				due = append(due, user)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, user := range due {
		if !values.Bool(settings.Gravatar) {
			err = s.update(ctx, user, remove)
		} else if picture, fetchErr := s.fetch(ctx, values[settings.GravatarURL], user.Email); fetchErr == nil {
			err = s.update(ctx, user, func(tx *store.Tx, user *model.User) error { return s.save(tx, user, picture) })
		} else {
			slog.Warn("Profile picture cannot be loaded", "user", user.Username, "error", fetchErr)
			err = s.update(ctx, user, s.postpone)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// update changes the user, unless they have chosen something else meanwhile.
func (s *Service) update(ctx context.Context, old model.User, fn func(*store.Tx, *model.User) error) error {
	return s.Store.Update(ctx, func(tx *store.Tx) error {
		user, err := tx.Users.Lock(old.ID)
		if err != nil || user.PictureSource != model.Gravatar || user.Email != old.Email {
			return err
		}
		return errors.Join(fn(tx, &user), tx.Users.Update(user))
	})
}

// postpone keeps the picture that is already there.
func (s *Service) postpone(tx *store.Tx, user *model.User) error {
	picture, err := store.One(tx.Pictures, store.Eq{"user_id": user.ID})
	if errors.Is(err, store.ErrNotFound) {
		return tx.Pictures.Insert(&model.Picture{UserID: user.ID, CheckAt: s.Now().Add(retryAfter)})
	} else if err != nil {
		return err
	}
	picture.CheckAt = s.Now().Add(retryAfter)
	return tx.Pictures.Update(picture)
}

// fetch returns nothing without an error if the service has no picture.
func (s *Service) fetch(ctx context.Context, base, email string) ([]byte, error) {
	address := fmt.Sprintf("%s/%s?s=%d&d=404", strings.TrimRight(base, "/"), Hash(email), Size)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	response, err := s.Client.Do(request)
	if err != nil {
		return nil, err
	}
	defer func() { _ = response.Body.Close() }()
	switch response.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return nil, nil
	default:
		return nil, fmt.Errorf("the service answered %s", response.Status)
	}
	file, err := io.ReadAll(io.LimitReader(response.Body, MaxBytes+1))
	if err != nil {
		return nil, err
	}
	s.busy.Lock()
	defer s.busy.Unlock()
	return Normalize(file, Crop{})
}
