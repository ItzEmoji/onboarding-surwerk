package web

import (
	"errors"
	"net/http"

	"github.com/ItzEmoji/onboarding-surwerk/internal/accounts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/tickets"
)

// passwordPath is the only page for somebody with a one-time password.
const passwordPath = "/password"

type passwordData struct {
	form
	Type        model.AccountType
	Local, Once bool
}

func (r *request) passwordData() passwordData {
	return passwordData{Type: r.user.Type, Local: r.user.Type == model.AccountLocal, Once: r.user.MustChangePassword, form: form{Fields: []tickets.Field{
		{Name: "current", Label: texts.CurrentPassword.String(), Kind: tickets.PasswordField, Required: true},
		{Name: "new", Label: texts.NewPassword.String(), Kind: tickets.PasswordField, Required: true, MinLength: 12, Help: texts.PasswordLength.String()},
		{Name: "repeat", Label: texts.RepeatPassword.String(), Kind: tickets.PasswordField, Required: true},
	}}}
}

func (r *request) passwordPage() error {
	r.render(http.StatusOK, "password", texts.ChangePassword.String(), r.passwordData())
	return nil
}

func (r *request) changePassword() error {
	refuse := func(field, message string) error {
		data := r.passwordData()
		data.Error, data.ErrorField = message, field
		r.render(http.StatusUnprocessableEntity, "password", texts.ChangePassword.String(), data)
		return nil
	}
	next := r.PostFormValue("new")
	if next != r.PostFormValue("repeat") {
		return refuse("repeat", texts.PasswordsDiffer.String())
	}
	user, err := r.server.Accounts.ChangePassword(r.Context(), r.user.ID, clientAddress(r.Request), r.PostFormValue("current"), next)
	var rule accounts.PasswordError
	switch {
	case errors.Is(err, accounts.ErrCurrentPassword), errors.Is(err, accounts.ErrTooManyAttempts):
		return refuse("current", err.Error())
	case errors.As(err, &rule):
		return refuse("new", err.Error())
	case err != nil:
		return err
	}
	r.server.sessions.remove(r.session)
	r.session = r.server.sessions.create(user, r.Request)
	r.server.setCookie(r.w, r.Request, r.session, 0)
	if r.user.MustChangePassword {
		return r.redirect("/tickets", texts.PasswordChanged.String())
	}
	return r.redirect("/profile/security", texts.PasswordChanged.String())
}
