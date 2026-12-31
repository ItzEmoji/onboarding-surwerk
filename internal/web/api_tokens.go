package web

import (
	"net/http"
	"slices"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/accounts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/admin"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

type tokenJSON struct {
	ID             int64                  `json:"id"`
	Kind           model.TokenKind        `json:"kind"`
	Name           string                 `json:"name"`
	Description    string                 `json:"description"`
	Status         accounts.Status        `json:"status"`
	Owner          string                 `json:"owner"`
	Permissions    []model.Permission     `json:"permissions"`
	Levels         map[string]model.Level `json:"levels"`
	Restrictions   restrictionsJSON       `json:"restrictions"`
	AllowedFrom    []string               `json:"allowedFrom"` // the same as restrictions.addresses.allow, from version 0.5
	HRConfirmation bool                   `json:"hrConfirmation"`
	CreatedAt      *time.Time             `json:"createdAt"`
	ExpiresAt      *time.Time             `json:"expiresAt"`
	LastUsedAt     *time.Time             `json:"lastUsedAt"`
	LastUsedFrom   string                 `json:"lastUsedFrom"`
	Revoked        bool                   `json:"revoked"`
}

type restrictionsJSON struct {
	CaseType          *string       `json:"caseType"`
	Departments       []string      `json:"departments"`
	Lanes             []model.Role  `json:"lanes"`
	OnlyAssigned      bool          `json:"onlyAssigned"`
	Addresses         addressesJSON `json:"addresses"`
	RequestsPerMinute *int          `json:"requestsPerMinute"`
	ValidFrom         *time.Time    `json:"validFrom"`
	ValidUntil        *time.Time    `json:"validUntil"`
}

type addressesJSON struct {
	Allow []string `json:"allow"`
	Deny  []string `json:"deny"`
}

func newToken(t accounts.OwnedToken) tokenJSON {
	limits := t.Restrictions
	restrictions := restrictionsJSON{Departments: listJSON(t.Departments, same), Lanes: listJSON(limits.Lanes, same), OnlyAssigned: limits.OnlyAssigned,
		Addresses: addressesJSON{listJSON(t.AllowedFrom, same), listJSON(limits.DeniedFrom, same)}, ValidFrom: moment(t.ValidFrom), ValidUntil: moment(t.ExpiresAt)}
	if limits.CaseType != "" {
		name := nameOf(caseTypes, limits.CaseType)
		restrictions.CaseType = &name
	}
	if limits.PerMinute > 0 {
		restrictions.RequestsPerMinute = &limits.PerMinute
	}
	return tokenJSON{t.ID, t.Kind, t.Name, t.Description, t.Status, t.Owner, listJSON(t.Permissions, same), levelsOf(t.Permissions), restrictions, listJSON(t.AllowedFrom, same), t.HRConfirmation,
		moment(t.CreatedAt), moment(t.ExpiresAt), moment(t.LastUsedAt), t.LastUsedFrom, t.Revoked}
}

func (r *apiRequest) tokens(ownerID int64) error {
	tokens, err := r.server.Accounts.Tokens(r.Context(), ownerID)
	if err != nil {
		return err
	}
	return writeList(r, listOf{"tokens", []string{"createdAt", "expiresAt", "lastUsedAt", "name"}, []string{"kind", "revoked", "status"}}, listJSON(tokens, newToken))
}

func (r *apiRequest) listTokens() error { return r.tokens(0) }

// readRestrictions fills the restrictions of a token from the object with this name.
// levelsOf names the level of every resource that a token can use.
func levelsOf(permissions []model.Permission) map[string]model.Level {
	levels := map[string]model.Level{}
	for _, resource := range model.Resources {
		if level := resource.LevelOf(permissions, model.Permissions); level != model.LevelNone {
			levels[resource.Key] = level
		}
	}
	return levels
}

// readToken changes a token by the fields that the object contains. A missing
// field changes nothing, null and an empty list remove a restriction.
func (r *apiRequest) readToken(in *reader, token *model.APIToken) {
	if in.has("name") {
		token.Name = read[string](in, "name")
	}
	if in.has("description") {
		token.Description = read[string](in, "description")
	}
	if in.has("permissions") {
		token.Permissions = readPermissions(in)
	}
	if in.has("hrConfirmation") {
		token.HRConfirmation = read[bool](in, "hrConfirmation")
	}
	in.nested("restrictions", func(in *reader) { r.readRestrictions(in, token) })
}

// readPermissions accepts a list of permissions, or an object with a level or a
// list of actions for each resource: {"tickets": "read", "comments": ["list"],
// "actions": ["tickets:complete"]}.
func readPermissions(in *reader) (permissions []model.Permission) {
	if _, isObject := in.object["permissions"].(map[string]any); !isObject {
		for _, name := range in.list("permissions") {
			permissions = append(permissions, model.Permission(name))
		}
		return model.Unique(permissions)
	}
	in.nested("permissions", func(in *reader) {
		for _, name := range in.list("actions") {
			permissions = append(permissions, model.Permission(name))
		}
		for _, resource := range model.Resources {
			level, isLevel := in.object[resource.Key].(string)
			switch {
			case !isLevel:
				for _, action := range in.list(resource.Key) {
					permission := model.On(resource.Key, action)
					if !permission.Known() {
						in.refuse(resource.Key, texts.UnknownValue.With(in.prefix+resource.Key, action))
					}
					permissions = append(permissions, permission)
				}
			case !slices.Contains([]model.Level{model.LevelNone, model.LevelRead, model.LevelWrite}, model.Level(level)):
				in.refuse(resource.Key, texts.UnknownValue.With(in.prefix+resource.Key, level))
			default:
				in.take(resource.Key)
				permissions = append(permissions, resource.Offers(model.Level(level), model.Permissions)...)
			}
		}
	})
	return model.Unique(permissions)
}

func (r *apiRequest) readRestrictions(in *reader, token *model.APIToken) {
	limits := &token.Restrictions
	if in.has("caseType") {
		name := read[string](in, "caseType")
		known := false
		if limits.CaseType, known = caseTypes[name]; !known {
			limits.CaseType = model.CaseType(name) // is refused with this name, unless it is empty
		}
	}
	if in.has("departments") {
		ids, err := r.server.Accounts.DepartmentIDs(r.Context(), in.list("departments"))
		if err != nil && in.err == nil {
			in.err = tokenProblem(err)
		}
		limits.Departments = ids
	}
	if in.has("lanes") {
		limits.Lanes = nil
		for _, lane := range in.list("lanes") {
			limits.Lanes = append(limits.Lanes, model.Role(lane))
		}
	}
	if in.has("onlyAssigned") {
		limits.OnlyAssigned = read[bool](in, "onlyAssigned")
	}
	if in.has("requestsPerMinute") {
		limits.PerMinute = in.number("requestsPerMinute")
	}
	in.nested("addresses", func(in *reader) {
		if in.has("allow") {
			token.AllowedFrom = in.list("allow")
		}
		if in.has("deny") {
			limits.DeniedFrom = in.list("deny")
		}
	})
	if in.has("validFrom") {
		token.ValidFrom = in.time("validFrom")
	}
	if in.has("validUntil") {
		token.ExpiresAt = in.time("validUntil")
	}
}

// createToken makes a token that can never do more than the present one.
func (r *apiRequest) createToken(kind model.TokenKind) error {
	object, err := r.body()
	if err != nil {
		return err
	}
	in, token := &reader{object: object}, model.APIToken{Kind: kind}
	token.AllowedFrom = in.list("allowedFrom")
	endless := false
	if limits, given := object["restrictions"].(map[string]any); given {
		until, set := limits["validUntil"]
		endless = set && until == nil
	}
	r.readToken(in, &token)
	_, days := object["days"]
	number := in.number("days")
	if err := in.finish(); err != nil {
		return err
	}
	if !days {
		number = accounts.DefaultTokenDays
	}
	if days || token.ExpiresAt.IsZero() && !endless {
		if token.ExpiresAt, err = r.server.Accounts.EndAfter(number); err != nil {
			return tokenProblem(err)
		}
	}
	owner := r.owner
	owner.Name = r.actor.Name()
	secret, created, err := r.server.Accounts.CreateTokenWith(r.Context(), r.token, owner, token)
	if err != nil {
		return tokenProblem(err)
	}
	r.sendSecret(http.StatusCreated, created, secret)
	return nil
}

func (r *apiRequest) createServiceToken() error { return r.createToken(model.ServiceToken) }

func (r *apiRequest) createSCIMToken() error {
	owner := r.owner
	owner.Name = r.actor.Name()
	secret, err := r.server.Accounts.CreateSCIMToken(r.Context(), owner, &r.token)
	if err != nil {
		return tokenProblem(err)
	}
	writeJSON(r.w, http.StatusCreated, map[string]string{"token": secret})
	return nil
}

func (r *apiRequest) revokeToken() error {
	id, err := r.id()
	if err != nil {
		return err
	}
	if err := r.server.Accounts.RevokeToken(r.Context(), r.admin(), id); err != nil {
		return err
	}
	return r.nothing()
}

// keeper is this token when it looks after tokens. others is the permission
// without which it only sees the ones of its owner.
func (r *apiRequest) keeper(others model.Permission) accounts.Keeper {
	return accounts.Keeper{User: r.admin(), All: r.may(others), With: &r.token}
}

type tokenDetailJSON struct {
	tokenJSON
	Effective []model.Permission `json:"effectivePermissions"`
	History   []historyJSON      `json:"history"`
}

func (r *apiRequest) showToken() error {
	id, err := r.id()
	if err != nil {
		return err
	}
	return r.sendToken(id, model.ListAllTokens)
}

func (r *apiRequest) sendToken(id int64, others model.Permission) error {
	token, history, err := r.server.Accounts.Token(r.Context(), r.keeper(others), id)
	if err != nil {
		return err
	}
	r.setVersion(token.Version())
	writeJSON(r.w, http.StatusOK, tokenDetailJSON{newToken(token), listJSON(token.Effective, same),
		listJSON(history, func(e model.LogEntry) historyJSON { return historyJSON{At: moment(e.At), Actor: e.Actor, Text: e.Text} })})
	return nil
}

// changeToken changes a token without a new value.
func (r *apiRequest) changeToken() error {
	id, err := r.id()
	if err != nil {
		return err
	}
	version, err := r.version()
	if err != nil {
		return err
	}
	object, err := r.body()
	if err != nil {
		return err
	}
	keeper := r.keeper(model.ManageOtherTokens)
	present, _, err := r.server.Accounts.Token(r.Context(), keeper, id)
	if err != nil {
		return err
	}
	if version == admin.AnyVersion {
		version = present.Version()
	}
	in, changed := &reader{object: object}, present.APIToken
	if in.has("paused") {
		changed.Paused = read[bool](in, "paused")
	}
	r.readToken(in, &changed)
	if err := in.finish(); err != nil {
		return err
	}
	token, err := r.server.Accounts.ChangeToken(r.Context(), keeper, id, version, changed)
	if err != nil {
		return tokenProblem(err)
	}
	r.setVersion(token.Version())
	writeJSON(r.w, http.StatusOK, newToken(token))
	return nil
}

// rollToken answers with the new value, the only time that it is shown.
func (r *apiRequest) rollToken() error {
	id, err := r.id()
	if err != nil {
		return err
	}
	object, err := r.body()
	if err != nil {
		return err
	}
	in := &reader{object: object}
	hours := in.number("overlapHours")
	if err := in.finish(); err != nil {
		return err
	}
	secret, token, err := r.server.Accounts.RollToken(r.Context(), r.keeper(model.ManageOtherTokens), id, hours)
	if err != nil {
		return tokenProblem(err)
	}
	r.sendSecret(http.StatusOK, token, secret)
	return nil
}

func (r *apiRequest) sendSecret(status int, token accounts.OwnedToken, secret string) {
	writeJSON(r.w, status, struct {
		tokenJSON
		Token string `json:"token"`
	}{newToken(token), secret})
}

// verifyToken tells a token about itself. Every valid token may ask.
func (r *apiRequest) verifyToken() error {
	token, _, err := r.server.Accounts.Token(r.Context(), accounts.Keeper{All: true}, r.token.ID)
	if err != nil {
		return err
	}
	view := newToken(token)
	writeJSON(r.w, http.StatusOK, struct {
		ID           int64                  `json:"id"`
		Kind         model.TokenKind        `json:"kind"`
		Name         string                 `json:"name"`
		Owner        string                 `json:"owner"`
		Status       accounts.Status        `json:"status"`
		Permissions  []model.Permission     `json:"permissions"` // the effective ones
		Levels       map[string]model.Level `json:"levels"`
		Restrictions restrictionsJSON       `json:"restrictions"`
		ExpiresAt    *time.Time             `json:"expiresAt"`
	}{token.ID, token.Kind, token.Name, token.Owner, token.Status, listJSON(token.Effective, same), levelsOf(token.Effective), view.Restrictions, view.ExpiresAt})
	return nil
}

type permissionJSON struct {
	Permission  model.Permission `json:"permission"`
	Resource    string           `json:"resource"`
	Group       string           `json:"group"`
	Level       model.Level      `json:"level"`
	Sensitive   bool             `json:"sensitive"`
	Description string           `json:"description"`
	Roles       []model.Role     `json:"roles"` // one of them is needed; empty: everybody
	Available   bool             `json:"available"`
}

// listPermissions describes everything that a token can get.
func (r *apiRequest) listPermissions() error {
	var list []permissionJSON
	for _, resource := range model.Resources {
		for _, action := range resource.Actions {
			description := texts.PermissionPrefix.With(resource.Label(), action.Permission.Label()).String()
			list = append(list, permissionJSON{action.Permission, resource.Key, resource.Group, action.Level, action.Permission.Sensitive(), description,
				listJSON(action.Roles, same), r.owner.May(action.Permission)})
		}
	}
	return writeList(r, listOf{"permissions", []string{"permission", "level"}, []string{"resource", "group", "level", "sensitive", "available"}}, list)
}

type templateJSON struct {
	Template       string             `json:"template"`
	Name           string             `json:"name"`
	Description    string             `json:"description"`
	Permissions    []model.Permission `json:"permissions"`
	Lanes          []model.Role       `json:"lanes"`
	HRConfirmation bool               `json:"hrConfirmation"`
}

func (r *apiRequest) listTemplates() error {
	return writeList(r, listOf{"templates", []string{"template"}, nil}, listJSON(accounts.TokenTemplates(), func(t accounts.TokenTemplate) templateJSON {
		return templateJSON{t.Key, t.Name().String(), t.Help().String(), listJSON(t.Permissions, same), listJSON(t.Lanes, same), t.HRConfirmation}
	}))
}
