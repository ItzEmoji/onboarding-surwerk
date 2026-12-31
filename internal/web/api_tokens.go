package web

import (
	"net/http"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/accounts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
)

type tokenJSON struct {
	ID             int64              `json:"id"`
	Kind           model.TokenKind    `json:"kind"`
	Name           string             `json:"name"`
	Owner          string             `json:"owner"`
	Permissions    []model.Permission `json:"permissions"`
	Restrictions   restrictionsJSON   `json:"restrictions"`
	AllowedFrom    []string           `json:"allowedFrom"` // the same as restrictions.addresses.allow, from version 0.5
	HRConfirmation bool               `json:"hrConfirmation"`
	CreatedAt      *time.Time         `json:"createdAt"`
	ExpiresAt      *time.Time         `json:"expiresAt"`
	LastUsedAt     *time.Time         `json:"lastUsedAt"`
	Revoked        bool               `json:"revoked"`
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
	return tokenJSON{t.ID, t.Kind, t.Name, t.Owner, listJSON(t.Permissions, same), restrictions, listJSON(t.AllowedFrom, same), t.HRConfirmation,
		moment(t.CreatedAt), moment(t.ExpiresAt), moment(t.LastUsedAt), t.Revoked}
}

func (r *apiRequest) tokens(ownerID int64) error {
	tokens, err := r.server.Accounts.Tokens(r.Context(), ownerID)
	if err != nil {
		return err
	}
	return writeList(r, listOf{"tokens", []string{"createdAt", "expiresAt", "lastUsedAt", "name"}, []string{"kind", "revoked"}}, listJSON(tokens, newToken))
}

func (r *apiRequest) listTokens() error { return r.tokens(0) }

// readRestrictions fills the restrictions of a token from the object with this name.
func (r *apiRequest) readRestrictions(token *model.APIToken) func(*reader) {
	return func(in *reader) {
		limits := &token.Restrictions
		if name := read[string](in, "caseType"); name != "" {
			known := false
			if limits.CaseType, known = caseTypes[name]; !known {
				limits.CaseType = model.CaseType(name) // is refused with this name
			}
		}
		if names := in.list("departments"); len(names) > 0 {
			ids, err := r.server.Accounts.DepartmentIDs(r.Context(), names)
			if err != nil && in.err == nil {
				in.err = tokenProblem(err)
			}
			limits.Departments = ids
		}
		for _, lane := range in.list("lanes") {
			limits.Lanes = append(limits.Lanes, model.Role(lane))
		}
		limits.OnlyAssigned = read[bool](in, "onlyAssigned")
		limits.PerMinute = in.number("requestsPerMinute")
		in.nested("addresses", func(in *reader) {
			token.AllowedFrom = append(token.AllowedFrom, in.list("allow")...)
			limits.DeniedFrom = in.list("deny")
		})
		token.ValidFrom, token.ExpiresAt = in.time("validFrom"), in.time("validUntil")
	}
}

// createToken makes a token that can never do more than the present one.
func (r *apiRequest) createToken(kind model.TokenKind) error {
	object, err := r.body()
	if err != nil {
		return err
	}
	in, token := &reader{object: object}, model.APIToken{Kind: kind}
	token.Name = read[string](in, "name")
	for _, permission := range in.list("permissions") {
		token.Permissions = append(token.Permissions, model.Permission(permission))
	}
	token.AllowedFrom = in.list("allowedFrom")
	if kind == model.ServiceToken {
		token.HRConfirmation = read[bool](in, "hrConfirmation")
	}
	endless := false
	if limits, given := object["restrictions"].(map[string]any); given {
		until, set := limits["validUntil"]
		endless = set && until == nil
	}
	in.nested("restrictions", r.readRestrictions(&token))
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
	created.Owner = r.owner.Name
	writeJSON(r.w, http.StatusCreated, struct {
		tokenJSON
		Token string `json:"token"`
	}{newToken(created), secret})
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
