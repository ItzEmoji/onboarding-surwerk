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

// profileLinks is the navigation of the profile.
func profileLinks() []adminGroup {
	return []adminGroup{{Links: []adminLink{{"overview", texts.ProfileOverview}, {"picture", texts.ProfilePicture},
		{"appearance", texts.Appearance}, {"security", texts.Security}, {"tokens", texts.APITokens}}}}
}

func profileRoutes() []pageRoute {
	return append(ownTokens.routes(), []pageRoute{
		{"GET /profile", func(r *request) error { return r.redirect(profileBase+"overview", "") }},
		{"GET /profile/overview", (*request).profileOverview},
		{"GET /profile/picture", func(r *request) error { return r.profilePicture(http.StatusOK, "") }},
		{"POST " + uploadPath, (*request).uploadPicture},
		{"POST /profile/picture/{source}", (*request).choosePicture},
		{"GET /profile/appearance", func(r *request) error { return r.renderProfile(http.StatusOK, "appearance", r.chosen) }},
		{"POST /profile/language", (*request).chooseLanguage},
		{"GET /profile/security", (*request).profileSecurity},
		{"POST /profile/sessions", (*request).endOtherSessions},
		{"GET /pictures/{id}", (*request).picture},
	}...)
}

// renderProfile shows a page of the profile. Its key is also the name of the template.
func (r *request) renderProfile(status int, key string, content any) error {
	return r.renderProfilePage(status, key, key, "", content)
}

func (r *request) renderProfilePage(status int, page, key string, help texts.Text, content any) error {
	title := texts.Profile
	for _, link := range profileLinks()[0].Links {
		if link.Key == key {
			title = link.Title
		}
	}
	described := ""
	if help != "" {
		described = help.In(r.lang())
	}
	r.render(status, page, title.In(r.lang()), adminData{Base: profileBase, Area: texts.Profile, Groups: profileLinks(), Current: key, Title: title.In(r.lang()), Help: described, Content: content})
	return nil
}

func (r *request) chooseLanguage() error {
	chosen := texts.Language(r.PostFormValue("language"))
	if err := r.server.Accounts.ChooseLanguage(r.Context(), r.user.ID, chosen); err != nil {
		return err
	}
	r.user.Language = chosen // the message is already in the new language
	return r.redirect("/profile/appearance", texts.LanguageSaved.In(r.lang()))
}

type profileFact struct{ Label, Value, Source string }

func (r *request) profileOverview() error {
	u := r.user
	source := map[model.AccountType]string{model.AccountDomain: texts.SourceDirectory.In(r.lang()), model.AccountSSO: texts.SourceSSO.In(r.lang())}[u.Type]
	source = cmp.Or(source, texts.SourceLocal.In(r.lang()))
	var roles []string
	for _, role := range u.AllRoles() {
		roles = append(roles, role.Label().In(r.lang()))
	}
	facts := []profileFact{{texts.Name.In(r.lang()), u.Name, source}, {texts.UserName.In(r.lang()), u.Username, source}, {texts.Email.In(r.lang()), u.Email, source}, {texts.Department.In(r.lang()), u.Department, source},
		{texts.Roles.In(r.lang()), strings.Join(roles, ", "), texts.SourceRoles.In(r.lang())}, {texts.AccountTypeLabel.In(r.lang()), u.Type.Label().In(r.lang()), ""}}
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
			return refuse(texts.PictureTooLarge.In(r.lang()))
		}
		return refuse(texts.PictureFormat.In(r.lang()))
	}
	upload, _, err := r.FormFile("picture")
	if err != nil {
		return refuse(texts.PictureFormat.In(r.lang()))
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
		return refuse(problem.In(r.lang()))
	}
	if err != nil {
		return err
	}
	return r.redirect(uploadPath, texts.PictureSaved.In(r.lang()))
}

func (r *request) choosePicture() error {
	var err error
	message := texts.PictureInitials.In(r.lang())
	switch r.PathValue("source") {
	case "initials":
		err = r.server.Pictures.UseInitials(r.Context(), r.user.ID)
	case "gravatar":
		message = texts.PictureRequested.In(r.lang())
		err = r.server.Pictures.UseGravatar(r.Context(), r.user.ID)
	default:
		return &tickets.Error{Code: tickets.NotFound, Message: texts.PageUnknown}
	}
	var problem *pictures.Problem
	if errors.As(err, &problem) {
		return r.profilePicture(http.StatusUnprocessableEntity, problem.In(r.lang()))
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
	return r.redirect("/admin/users/"+r.PathValue("id"), texts.PictureRemoved.In(r.lang()))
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
	return r.redirect("/profile/security", texts.OthersSignedOut.In(r.lang()))
}

// device names the browser and the system. It is only a help to recognise a
// session, because a browser can claim anything.
func device(agent string, l texts.Language) string {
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
		return cmp.Or(browser, system, texts.UnknownDevice.In(l))
	}
	return browser + ", " + system
}
