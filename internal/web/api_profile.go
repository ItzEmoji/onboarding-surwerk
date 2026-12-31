package web

import (
	"encoding/base64"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/accounts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/admin"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/password"
	"github.com/ItzEmoji/onboarding-surwerk/internal/pictures"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/tickets"
)

// person returns the owner of a personal token. A service token has no profile.
func (r *apiRequest) person() (model.User, error) {
	if r.token.Kind != model.PersonalToken {
		return model.User{}, forbidden(texts.ServiceTokenNobody)
	}
	users, err := r.server.Admin.Users(r.Context(), r.owner.ID)
	if err != nil {
		return model.User{}, err
	}
	return users[0], nil
}

type profileJSON struct {
	Type          model.AccountType `json:"type"`
	Username      string            `json:"username"`
	Name          string            `json:"name"`
	Email         string            `json:"email"`
	Department    string            `json:"department"`
	Roles         []model.Role      `json:"roles"`
	Language      texts.Language    `json:"language"`
	Languages     []texts.Language  `json:"languages"`
	PictureSource string            `json:"pictureSource"`
	PictureURL    string            `json:"pictureUrl"`
}

// The picture source "initials" is stored as an empty text.
const initials = "initials"

func (r *apiRequest) showProfile() error {
	u, err := r.person()
	if err != nil {
		return err
	}
	profile := profileJSON{u.Type, u.Username, u.Name, u.Email, u.Department, listJSON(u.AllRoles(), same), u.Language, texts.Languages(), initials, ""}
	if u.PictureSource != model.Initials {
		profile.PictureSource = string(u.PictureSource)
	}
	if u.PictureURL() != "" {
		profile.PictureURL = r.base() + "/api/v1/pictures/" + strconv.FormatInt(u.ID, 10)
	}
	writeJSON(r.w, http.StatusOK, profile)
	return nil
}

// changeProfile sets the language. Everything else belongs to the
// administration or to the system that manages the account.
func (r *apiRequest) changeProfile() error {
	user, err := r.person()
	if err != nil {
		return err
	}
	text, err := r.onlyText("language")
	if err != nil {
		return err
	}
	language := texts.Language(text)
	if text != "" && !language.Known() {
		return &tickets.Error{Code: tickets.Invalid, Field: "language", Message: texts.UnknownValue.With("language", text)}
	}
	if err := r.server.Accounts.ChooseLanguage(r.Context(), user.ID, language); err != nil {
		return err
	}
	return r.showOwn()
}

// showOwn answers with the profile, but only if the token may read it.
func (r *apiRequest) showOwn() error {
	if !r.may(model.ViewProfile) {
		return r.nothing()
	}
	return r.showProfile()
}

// changePicture expects a source, and for "upload" the file in Base64.
func (r *apiRequest) changePicture() error {
	user, err := r.person()
	if err != nil {
		return err
	}
	values, err := r.values("source", "data", "zoom", "x", "y")
	if err != nil {
		return err
	}
	switch values["source"] {
	case initials:
		err = r.server.Pictures.UseInitials(r.Context(), user.ID)
	case string(model.Gravatar):
		err = r.server.Pictures.UseGravatar(r.Context(), user.ID)
	case string(model.OwnPicture):
		file, problem := base64.StdEncoding.DecodeString(values["data"])
		if problem != nil {
			return &tickets.Error{Code: tickets.Invalid, Field: "data", Message: texts.PictureFormat}
		}
		number := func(name string, otherwise int) int {
			if value, err := strconv.Atoi(values[name]); err == nil {
				return value
			}
			return otherwise
		}
		err = r.server.Pictures.Upload(r.Context(), user.ID, file, pictures.Crop{Zoom: number("zoom", 100), X: number("x", 50), Y: number("y", 50)})
	default:
		return &tickets.Error{Code: tickets.Invalid, Field: "source", Message: texts.UnknownValue.With("source", values["source"])}
	}
	var problem *pictures.Problem
	if errors.As(err, &problem) {
		field := "source"
		if values["source"] == string(model.OwnPicture) {
			field = "data"
		}
		return &tickets.Error{Code: tickets.Invalid, Field: field, Message: texts.Quote(problem)}
	}
	if err != nil {
		return err
	}
	return r.showOwn()
}

func (r *apiRequest) showPicture() error {
	id, err := r.id()
	if err != nil {
		return err
	}
	file, err := r.server.Pictures.Load(r.Context(), id)
	if err != nil {
		return err
	}
	r.w.Header().Set("Content-Type", "image/jpeg")
	_, _ = r.w.Write(file) // the caller may have closed the connection
	return nil
}

func (r *apiRequest) changePassword() error {
	user, err := r.person()
	if err != nil {
		return err
	}
	values, err := r.values("current", "new")
	if err != nil {
		return err
	}
	_, err = r.server.Accounts.ChangePassword(r.Context(), user.ID, clientAddress(r.Request), values["current"], values["new"])
	var rule password.Error
	switch {
	case errors.Is(err, accounts.ErrTooManyAttempts):
		return apiProblem(codeTooMany, texts.Quote(err))
	case errors.Is(err, accounts.ErrCurrentPassword):
		return &tickets.Error{Code: tickets.Invalid, Field: "current", Message: texts.Quote(err)}
	case errors.As(err, &rule):
		return &tickets.Error{Code: tickets.Invalid, Field: "new", Message: rule}
	case err != nil:
		return err
	}
	return r.nothing()
}

type sessionJSON struct {
	Device     string     `json:"device"`
	Address    string     `json:"address"`
	CreatedAt  *time.Time `json:"createdAt"`
	LastUsedAt *time.Time `json:"lastUsedAt"`
}

func (r *apiRequest) listSessions() error {
	person, err := r.person()
	if err != nil {
		return err
	}
	user, limits, err := r.server.Accounts.User(r.Context(), person.ID)
	if err != nil {
		return err
	}
	return writeList(r, listOf{"sessions", []string{"lastUsedAt", "createdAt"}, nil},
		listJSON(r.server.sessions.list(user, "", limits), func(s sessionRow) sessionJSON {
			return sessionJSON{s.Device, s.Address, moment(s.Created), moment(s.Seen)}
		}))
}

// endOwnSessions signs the owner out of every browser. The token stays valid.
func (r *apiRequest) endOwnSessions() error {
	user, err := r.person()
	if err != nil {
		return err
	}
	r.server.sessions.removeOthers(user.ID, "")
	return r.nothing()
}

func (r *apiRequest) listOwnTokens() error {
	user, err := r.person()
	if err != nil {
		return err
	}
	return r.tokens(user.ID)
}

func (r *apiRequest) createOwnToken() error {
	if _, err := r.person(); err != nil {
		return err
	}
	return r.createToken(model.PersonalToken)
}

func tokenProblem(err error) error {
	switch {
	case errors.Is(err, accounts.ErrTokenEnded):
		return &tickets.Error{Code: tickets.Conflict, Message: texts.TokenEnded}
	case errors.Is(err, accounts.ErrTokenChanged):
		return &tickets.Error{Code: admin.OldVersion, Message: texts.ChangedMeanwhile}
	}
	var problem *accounts.TokenError
	if errors.As(err, &problem) {
		return &tickets.Error{Code: tickets.Invalid, Field: problem.Field, Message: problem.Message}
	}
	return err
}

// revokeOwnToken ends only tokens from the own list, also for administrators.
func (r *apiRequest) revokeOwnToken() error {
	user, err := r.person()
	if err != nil {
		return err
	}
	id, err := r.id()
	if err != nil {
		return err
	}
	user.Name, user.Roles, user.MappedRoles, user.GroupRoles = r.actor.Name(), nil, nil, nil
	if err := r.server.Accounts.RevokeToken(r.Context(), user, id); err != nil {
		return err
	}
	return r.nothing()
}
