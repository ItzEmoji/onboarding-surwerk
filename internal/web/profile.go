package web

import (
	"cmp"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/pictures"
	"github.com/ItzEmoji/onboarding-surwerk/internal/settings"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/tickets"
)

const profileBase = "/profile/"

func profileLinks() []adminGroup {
	return []adminGroup{{Links: []adminLink{{"overview", texts.ProfileOverview.String()}, {"picture", texts.ProfilePicture.String()},
		{"appearance", texts.Appearance.String()}, {"security", texts.Security.String()}, {"tokens", texts.APITokens.String()}}}}
}

func profileRoutes() []pageRoute {
	return []pageRoute{
		{"GET /profile", func(r *request) error { return r.redirect(profileBase+"overview", "") }},
		{"GET /profile/overview", (*request).profileOverview},
		{"GET /profile/picture", func(r *request) error { return r.profilePicture(http.StatusOK, "") }},
		{"POST " + uploadPath, (*request).uploadPicture},
		{"POST /profile/picture/{source}", (*request).choosePicture},
		{"GET /profile/appearance", func(r *request) error { return r.renderProfile(http.StatusOK, "appearance", nil) }},
		{"GET /profile/security", (*request).profileSecurity},
		{"POST /profile/sessions", (*request).endOtherSessions},
		{"GET " + ownTokensPath, forTokens((*request).tokenPage, false)},
		{"POST " + ownTokensPath, forTokens((*request).createToken, false)},
		{"POST " + ownTokensPath + "/{id}/revoke", forTokens((*request).revokeToken, false)},
		{"GET /pictures/{id}", (*request).picture},
	}
}

// renderProfile shows a page of the profile. Its key is also the name of the template.
func (r *request) renderProfile(status int, key string, content any) error {
	title := texts.Profile.String()
	for _, link := range profileLinks()[0].Links {
		if link.Key == key {
			title = link.Title
		}
	}
	r.render(status, key, title, adminData{Base: profileBase, Area: texts.Profile.String(), Groups: profileLinks(), Current: key, Title: title, Content: content})
	return nil
}

type profileFact struct{ Label, Value, Source string }

func (r *request) profileOverview() error {
	u := r.user
	source := map[model.AccountType]string{model.AccountDomain: texts.SourceDirectory.String(), model.AccountSSO: texts.SourceSSO.String()}[u.Type]
	source = cmp.Or(source, texts.SourceLocal.String())
	var roles []string
	for _, role := range u.AllRoles() {
		roles = append(roles, role.Label())
	}
	facts := []profileFact{{"Name", u.Name, source}, {texts.UserName.String(), u.Username, source}, {texts.Email.String(), u.Email, source}, {texts.Department.String(), u.Department, source},
		{texts.Roles.String(), strings.Join(roles, ", "), texts.SourceRoles.String()}, {texts.AccountTypeLabel.String(), u.Type.Label(), ""}}
	return r.renderProfile(http.StatusOK, "overview", slices.DeleteFunc(facts, func(f profileFact) bool { return f.Value == "" }))
}

type pictureData struct {
	Error, Service string // the service is empty while Gravatar is switched off
}

func (r *request) profilePicture(status int, problem string) error {
	data := pictureData{Error: problem}
	err := r.server.Tickets.Store.View(r.Context(), func(tx *store.Tx) error {
		values, err := settings.Load(tx)
		if values.Bool(settings.Gravatar) {
			data.Service = values[settings.GravatarURL]
		}
		return err
	})
	if err != nil {
		return err
	}
	return r.renderProfile(status, "picture", data)
}

// uploadPath is the only address that accepts more than maxBody.
const uploadPath = "/profile/picture"

func (r *request) uploadPicture() error {
	refuse := func(message string) error { return r.profilePicture(http.StatusUnprocessableEntity, message) }
	if err := r.ParseMultipartForm(maxUpload); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return refuse(texts.PictureTooLarge.String())
		}
		return refuse(texts.PictureFormat.String())
	}
	upload, _, err := r.FormFile("picture")
	if err != nil {
		return refuse(texts.PictureFormat.String())
	}
	defer func() { _ = upload.Close() }()
	file, err := io.ReadAll(upload)
	if err != nil {
		return err
	}
	number := func(name string, otherwise int) int {
		if value, err := strconv.Atoi(r.PostFormValue(name)); err == nil {
			return value
		}
		return otherwise
	}
	err = r.server.Pictures.Upload(r.Context(), r.user.ID, file, pictures.Crop{Zoom: number("zoom", 100), X: number("x", 50), Y: number("y", 50)})
	var problem *pictures.Problem
	if errors.As(err, &problem) {
		return refuse(problem.Message)
	}
	if err != nil {
		return err
	}
	return r.redirect(uploadPath, texts.PictureSaved.String())
}

func (r *request) choosePicture() error {
	var err error
	message := texts.PictureInitials.String()
	switch r.PathValue("source") {
	case "initials":
		err = r.server.Pictures.UseInitials(r.Context(), r.user.ID)
	case "gravatar":
		message = texts.PictureRequested.String()
		err = r.server.Pictures.UseGravatar(r.Context(), r.user.ID)
	default:
		return &tickets.Error{Code: tickets.NotFound, Message: texts.PageUnknown.String()}
	}
	var problem *pictures.Problem
	if errors.As(err, &problem) {
		return r.profilePicture(http.StatusUnprocessableEntity, problem.Message)
	}
	if err != nil {
		return err
	}
	return r.redirect(uploadPath, message)
}

// picture sends a profile picture. Its address contains the version, so the
// browser can keep it.
func (r *request) picture() error {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return store.ErrNotFound
	}
	file, err := r.server.Pictures.Load(r.Context(), id)
	if err != nil {
		return err
	}
	r.w.Header().Set("Content-Type", "image/jpeg")
	r.w.Header().Set("Cache-Control", "private, max-age=86400")
	_, err = r.w.Write(file)
	return err
}

func (r *request) removePicture() error {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return store.ErrNotFound
	}
	if err := r.server.Pictures.RemoveFor(r.Context(), r.user, id); err != nil {
		return err
	}
	return r.redirect("/admin/users/"+r.PathValue("id"), texts.PictureRemoved.String())
}

type sessionRow struct {
	Device, Address string
	Created, Seen   time.Time
	Current         bool
}

type securityData struct {
	Password passwordData
	Sessions []sessionRow
}

func (r *request) profileSecurity() error {
	_, limits, err := r.server.Accounts.User(r.Context(), r.user.ID)
	if err != nil {
		return err
	}
	return r.renderProfile(http.StatusOK, "security", securityData{r.passwordData(), r.server.sessions.list(r.user, r.session, limits)})
}

func (r *request) endOtherSessions() error {
	r.server.sessions.removeOthers(r.user.ID, r.session)
	return r.redirect("/profile/security", texts.OthersSignedOut.String())
}

// device names the browser and the system. It is only a help to recognise a
// session, because a browser can claim anything.
func device(agent string) string {
	first := func(names ...string) string {
		for i := 0; i < len(names); i += 2 {
			if strings.Contains(agent, names[i]) {
				return names[i+1]
			}
		}
		return ""
	}
	// The order matters: Edge also says Chrome, and Chrome also says Safari.
	browser := first("Edg/", "Edge", "OPR/", "Opera", "Firefox/", "Firefox", "Chrome/", "Chrome", "Safari/", "Safari")
	system := first("Windows", "Windows", "Android", "Android", "iPhone", "iPhone", "iPad", "iPad", "Mac OS", "macOS", "Linux", "Linux")
	if browser == "" || system == "" {
		return cmp.Or(browser, system, texts.UnknownDevice.String())
	}
	return browser + ", " + system
}
