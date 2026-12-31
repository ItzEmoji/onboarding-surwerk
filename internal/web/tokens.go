package web

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/ItzEmoji/onboarding-surwerk/internal/accounts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/tickets"
)

// tokenData is the list of tokens with the form for a new one. The same part of
// a page shows the personal tokens of a user and, for administrators, all tokens.
type tokenData struct {
	Path   string
	Admin  bool
	Tokens []tokenRow
	Form   form
	Secret string // only right after the token was created
	Name   string
}

type tokenRow struct {
	accounts.OwnedToken
	Expired bool
}

const (
	ownTokensPath     = "/profile/tokens"
	serviceTokensPath = "/admin/tokens"
	permissionField   = "permission_"
)

func (r *request) tokenData(admin bool) (tokenData, error) {
	data := tokenData{Path: ownTokensPath, Admin: admin, Form: form{Fields: tokenFields(r.user, admin, r.lang())}}
	ownerID := r.user.ID
	if admin {
		data.Path, ownerID = serviceTokensPath, 0
	}
	tokens, err := r.server.Accounts.Tokens(r.Context(), ownerID)
	for _, token := range tokens {
		data.Tokens = append(data.Tokens, tokenRow{token, !token.ExpiresAt.IsZero() && !r.server.Tickets.Now().Before(token.ExpiresAt)})
	}
	return data, err
}

func tokenFields(user model.User, admin bool, l texts.Language) []tickets.Field {
	fields := []tickets.Field{
		{Name: "name", Label: texts.TokenNameLabel.In(l), Kind: tickets.TextField, Required: true, MaxLength: 60, Help: texts.TokenNameHelp.In(l)},
		{Name: "days", Label: texts.TokenDaysLabel.In(l), Kind: tickets.NumberField, Required: true, Max: 365, Value: strconv.Itoa(accounts.DefaultTokenDays), Help: texts.TokenDaysHelp.In(l)},
	}
	// A personal token can never do more than its owner, so the rest is not offered.
	offered := model.Permissions
	if !admin {
		offered = model.PermissionsOf(user)
	}
	for _, permission := range offered {
		fields = append(fields, tickets.Field{Name: permissionField + string(permission), Label: texts.PermissionPrefix.With(resourceLabel(permission), permission.Label()).In(l),
			Kind: tickets.SwitchField, Help: string(permission), Value: strconv.FormatBool(!admin && permission == model.CreateComments)})
	}
	if admin {
		fields = append(fields, tickets.Field{Name: "hrConfirmation", Label: texts.TokenConfirmLabel.In(l), Kind: tickets.SwitchField, Help: texts.TokenConfirmHelp.In(l)})
	}
	return append(fields, tickets.Field{Name: "allowedFrom", Label: texts.TokenFromLabel.In(l), Kind: tickets.LongField, Help: texts.TokenFromHelp.In(l)})
}

func (r *request) showTokens(status int, data tokenData) error {
	if data.Admin {
		return r.renderAdmin(status, "admintokens", "tokens", texts.ServiceTokensHelp, data)
	}
	return r.renderProfile(status, "tokens", data)
}

func (r *request) tokenPage(admin bool) error {
	data, err := r.tokenData(admin)
	if err != nil {
		return err
	}
	return r.showTokens(http.StatusOK, data)
}

// createToken shows the new token in the answer itself. It is stored nowhere,
// so a reload cannot show it again.
func (r *request) createToken(admin bool) error {
	token := model.APIToken{Kind: model.PersonalToken, Name: r.PostFormValue("name")}
	if admin {
		token.Kind, token.HRConfirmation = model.ServiceToken, r.PostFormValue("hrConfirmation") == "true"
	}
	for _, permission := range model.Permissions {
		if r.PostFormValue(permissionField+string(permission)) == "true" {
			token.Permissions = append(token.Permissions, permission)
		}
	}
	token.AllowedFrom = strings.Fields(r.PostFormValue("allowedFrom"))
	days, _ := strconv.Atoi(r.PostFormValue("days")) // 0 is refused
	secret, err := "", error(nil)
	if token.ExpiresAt, err = r.server.Accounts.EndAfter(days); err == nil {
		secret, err = r.server.Accounts.CreateToken(r.Context(), r.user, token)
	}
	var problem *accounts.TokenError
	if err != nil && !errors.As(err, &problem) {
		return err
	}
	data, err := r.tokenData(admin)
	if err != nil {
		return err
	}
	if problem != nil {
		data.Form = r.fill(data.Form.Fields, &tickets.Error{Message: problem.Message, Field: problem.Field})
		return r.showTokens(http.StatusUnprocessableEntity, data)
	}
	data.Secret, data.Name = secret, token.Name
	return r.showTokens(http.StatusOK, data)
}

func (r *request) revokeToken(admin bool) error {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return &tickets.Error{Code: tickets.NotFound, Message: texts.EntryUnknown}
	}
	if err := r.server.Accounts.RevokeToken(r.Context(), r.user, id); err != nil {
		return err
	}
	if admin {
		return r.redirect(serviceTokensPath, texts.TokenRevoked.In(r.lang()))
	}
	return r.redirect(ownTokensPath, texts.TokenRevoked.In(r.lang()))
}

// forTokens binds a handler to the personal tokens or to all tokens.
func forTokens(handler func(*request, bool) error, admin bool) func(*request) error {
	return func(r *request) error { return handler(r, admin) }
}

func resourceLabel(permission model.Permission) texts.Text {
	resource, _ := model.FindResource(permission.Resource())
	return resource.Label()
}
