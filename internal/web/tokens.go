package web

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/ItzEmoji/onboarding-surwerk/internal/accounts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/tickets"
)

const (
	ownTokensPath     = "/profile/tokens"
	serviceTokensPath = "/admin/tokens"
	permissionField   = "permission_"
	levelField        = "level_"
)

// tokenArea is where somebody looks after tokens: their own ones in the profile,
// or all of them in the administration.
type tokenArea struct {
	Path  string
	Admin bool
}

var (
	ownTokens     = tokenArea{ownTokensPath, false}
	serviceTokens = tokenArea{serviceTokensPath, true}
)

// routes are the same for both areas. In the administration, looking and
// changing need different permissions.
func (a tokenArea) routes() []pageRoute {
	bind := func(permission model.Permission, handler func(*request, tokenArea) error) func(*request) error {
		bound := func(r *request) error { return handler(r, a) }
		if a.Admin {
			return allowed(permission, bound)
		}
		return bound
	}
	return []pageRoute{
		{"GET " + a.Path, bind(model.ListAllTokens, (*request).tokenList)},
		{"GET " + a.Path + "/new", bind(model.ManageOtherTokens, (*request).chooseTemplate)},
		{"GET " + a.Path + "/create", bind(model.ManageOtherTokens, (*request).newTokenForm)},
		{"POST " + a.Path + "/create", bind(model.ManageOtherTokens, (*request).backToTokenForm)},
		{"POST " + a.Path + "/review", bind(model.ManageOtherTokens, (*request).reviewToken)},
		{"POST " + a.Path, bind(model.ManageOtherTokens, (*request).saveToken)},
		{"GET " + a.Path + "/{id}", bind(model.ListAllTokens, (*request).tokenPage)},
		{"GET " + a.Path + "/{id}/edit", bind(model.ManageOtherTokens, (*request).editToken)},
		{"POST " + a.Path + "/{id}", bind(model.ManageOtherTokens, (*request).saveToken)},
		{"POST " + a.Path + "/{id}/pause", bind(model.ManageOtherTokens, pauseToken(true))},
		{"POST " + a.Path + "/{id}/resume", bind(model.ManageOtherTokens, pauseToken(false))},
		{"POST " + a.Path + "/{id}/roll", bind(model.ManageOtherTokens, (*request).rollToken)},
		{"POST " + a.Path + "/{id}/revoke", bind(model.ManageOtherTokens, (*request).revokeToken)},
	}
}

func (r *request) keeper(area tokenArea) accounts.Keeper {
	return accounts.Keeper{User: r.user, All: area.Admin}
}

// showTokenPage renders one of the pages about tokens in the frame of its area.
func (r *request) showTokenPage(area tokenArea, status int, page string, content any) error {
	if area.Admin {
		return r.renderAdmin(status, page, "tokens", texts.ServiceTokensHelp, content)
	}
	return r.renderProfilePage(status, page, "tokens", texts.PersonalTokensHelp, content)
}

type tokenListData struct {
	tokenArea
	Tokens []tokenRow
}

type tokenRow struct {
	accounts.OwnedToken
	Rights string // a short summary
	Where  string // the restrictions, short
}

func (r *request) tokenList(area tokenArea) error {
	ownerID := r.user.ID
	if area.Admin {
		ownerID = 0
	}
	tokens, err := r.server.Accounts.Tokens(r.Context(), ownerID)
	if err != nil {
		return err
	}
	data := tokenListData{tokenArea: area}
	for _, token := range tokens {
		data.Tokens = append(data.Tokens, tokenRow{token, shortRights(token.Permissions, r.lang()), strings.Join(limitSentences(token.APIToken, token.Departments, r.lang()), " ")})
	}
	return r.showTokenPage(area, http.StatusOK, "tokens", data)
}

type templateData struct {
	tokenArea
	Templates []accounts.TokenTemplate
}

// templates leaves out those with the confirmation of HR in the profile: only
// service tokens have it.
func (a tokenArea) templates() []accounts.TokenTemplate {
	return slices.DeleteFunc(accounts.TokenTemplates(), func(t accounts.TokenTemplate) bool { return t.HRConfirmation && !a.Admin })
}

func (r *request) chooseTemplate(area tokenArea) error {
	return r.showTokenPage(area, http.StatusOK, "tokentemplates", templateData{area, area.templates()})
}

// newTokenForm starts empty, with a template or with a copy of another token.
func (r *request) newTokenForm(area tokenArea) error {
	input := tokenInput{Days: strconv.Itoa(accounts.DefaultTokenDays), CaseType: allCases}
	if copied := r.FormValue("copy"); copied != "" {
		id, err := strconv.ParseInt(copied, 10, 64)
		if err != nil {
			return errNoToken()
		}
		token, _, err := r.server.Accounts.Token(r.Context(), r.keeper(area), id)
		if err != nil {
			return err
		}
		input = inputOf(token)
		input.Days, input.Until, input.From = strconv.Itoa(accounts.DefaultTokenDays), "", ""
	}
	for _, template := range area.templates() {
		if template.Key == r.FormValue("template") {
			input.Permissions, input.HRConfirmation = template.Permissions, template.HRConfirmation
			input.Name = template.Name().In(r.lang())
			for _, lane := range template.Lanes {
				input.Lanes = append(input.Lanes, string(lane))
			}
		}
	}
	return r.showTokenForm(area, http.StatusOK, tokenInHand{}, input, nil)
}

// backToTokenForm shows the form again with what the summary was made from.
func (r *request) backToTokenForm(area tokenArea) error {
	hand, err := r.tokenInHand(area)
	if err != nil {
		return err
	}
	return r.showTokenForm(area, http.StatusOK, hand, r.readTokenInput(area), nil)
}

func (r *request) editToken(area tokenArea) error {
	token, _, err := r.oneToken(area)
	if err != nil {
		return err
	}
	return r.showTokenForm(area, http.StatusOK, tokenInHand{token, token.Version()}, inputOf(token), nil)
}

func errNoToken() error { return &tickets.Error{Code: tickets.NotFound, Message: texts.EntryUnknown} }

func (r *request) tokenID() (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return 0, errNoToken()
	}
	return id, nil
}

func (r *request) oneToken(area tokenArea) (token accounts.OwnedToken, history []model.LogEntry, err error) {
	id, err := r.tokenID()
	if err != nil {
		return token, nil, err
	}
	return r.server.Accounts.Token(r.Context(), r.keeper(area), id)
}

// tokenInHand is the token that a form changes. A new one has no ID.
type tokenInHand struct {
	Token   accounts.OwnedToken
	Version string // that the person has seen
}

func (r *request) tokenInHand(area tokenArea) (hand tokenInHand, err error) {
	text := r.PathValue("id")
	if text == "" {
		text = r.PostFormValue("id")
	}
	if text == "" {
		return hand, nil
	}
	id, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return hand, errNoToken()
	}
	hand.Version = r.PostFormValue("version")
	hand.Token, _, err = r.server.Accounts.Token(r.Context(), r.keeper(area), id)
	return hand, err
}

// checkTokenForm reads the form. If something is wrong, it shows the form again
// and returns no token.
func (r *request) checkTokenForm(area tokenArea) (hand tokenInHand, input tokenInput, token *model.APIToken, err error) {
	if hand, err = r.tokenInHand(area); err != nil {
		return hand, input, nil, err
	}
	input = r.readTokenInput(area)
	wanted, err := r.tokenFrom(area, hand, input)
	if err == nil {
		err = r.server.Accounts.CheckToken(r.Context(), r.keeper(area), hand.Token.APIToken, wanted)
	}
	var problem *accounts.TokenError
	if errors.As(err, &problem) {
		return hand, input, nil, r.showTokenForm(area, http.StatusUnprocessableEntity, hand, input, problem)
	}
	if err != nil {
		return hand, input, nil, tokenProblem(err)
	}
	return hand, input, &wanted, nil
}

type tokenReviewData struct {
	tokenArea
	tokenInHand
	Input     tokenInput
	Summary   tokenSummary
	Endpoints []endpointDoc
}

// reviewToken shows what the token will be able to do before it exists.
func (r *request) reviewToken(area tokenArea) error {
	hand, input, token, err := r.checkTokenForm(area)
	if err != nil || token == nil {
		return err
	}
	owner := r.user
	summary := r.summary(*token, input.Departments, model.Grant{Token: *token, Owner: owner}.Permissions())
	return r.showTokenPage(area, http.StatusOK, "tokenreview", tokenReviewData{area, hand, input, summary, r.server.endpointsFor(summary.Effective)})
}

type secretData struct {
	tokenArea
	Token    model.APIToken
	Rolled   bool
	Secret   string
	Commands []command // to try it out
}

type command struct{ Program, Text string }

// saveToken creates or changes a token. A new one is shown in the answer itself.
// It is stored nowhere, so a reload cannot show it again.
func (r *request) saveToken(area tokenArea) error {
	hand, input, token, err := r.checkTokenForm(area)
	if err != nil || token == nil {
		return err
	}
	var problem *accounts.TokenError
	if hand.Token.ID != 0 {
		_, err := r.server.Accounts.ChangeToken(r.Context(), r.keeper(area), hand.Token.ID, hand.Version, *token)
		if errors.As(err, &problem) {
			return r.showTokenForm(area, http.StatusUnprocessableEntity, hand, input, problem)
		} else if err != nil {
			return tokenProblem(err)
		}
		return r.redirect(area.Path+"/"+strconv.FormatInt(hand.Token.ID, 10), texts.TokenChanged.In(r.lang()))
	}
	secret, err := r.server.Accounts.CreateToken(r.Context(), r.user, *token)
	if errors.As(err, &problem) {
		return r.showTokenForm(area, http.StatusUnprocessableEntity, hand, input, problem)
	} else if err != nil {
		return err
	}
	return r.showSecret(area, *token, secret, false)
}

func (r *request) showSecret(area tokenArea, token model.APIToken, secret string, rolled bool) error {
	data := secretData{tokenArea: area, Token: token, Rolled: rolled, Secret: secret}
	for _, doc := range r.server.docsFor(r.Request) {
		if doc.Path == apiBase+"tokens/verify" {
			// The commands ask for the token, so it does not stay in the history of the shell.
			data.Commands = []command{
				{"PowerShell", "$token = Read-Host 'API token' -AsSecureString\n" + doc.Example},
				{"curl", "read -rs TOKEN\n" + strings.Replace(doc.Curl, "'Authorization: Bearer <TOKEN>'", `"Authorization: Bearer $TOKEN"`, 1)},
			}
		}
	}
	return r.showTokenPage(area, http.StatusOK, "tokensecret", data)
}

type tokenPageData struct {
	tokenArea
	Token     accounts.OwnedToken
	History   []model.LogEntry
	MayChange bool
	Ended     bool
	Summary   tokenSummary
	Missing   []texts.Phrase // chosen, but the owner may not do it right now
	Endpoints []endpointDoc
	Hours     []int
}

func (r *request) tokenPage(area tokenArea) error {
	token, history, err := r.oneToken(area)
	if err != nil {
		return err
	}
	data := tokenPageData{tokenArea: area, Token: token, History: history, MayChange: r.keeper(area).Owns(token.APIToken),
		Ended: token.Status == accounts.TokenRevoked || token.Status == accounts.TokenExpired, Hours: []int{1, 4, accounts.MaxOverlap},
		Summary: r.summary(token.APIToken, token.Departments, token.Effective), Endpoints: r.server.endpointsFor(token.Effective)}
	for _, permission := range token.Permissions {
		if !slices.Contains(token.Effective, permission) {
			data.Missing = append(data.Missing, permissionName(permission))
		}
	}
	return r.showTokenPage(area, http.StatusOK, "token", data)
}

func (r *request) rollToken(area tokenArea) error {
	id, err := r.tokenID()
	if err != nil {
		return err
	}
	hours, _ := strconv.Atoi(r.PostFormValue("overlap")) // 0 stops the old value at once
	secret, token, err := r.server.Accounts.RollToken(r.Context(), r.keeper(area), id, hours)
	if err != nil {
		return tokenProblem(err)
	}
	return r.showSecret(area, token.APIToken, secret, true)
}

func pauseToken(paused bool) func(*request, tokenArea) error {
	return func(r *request, area tokenArea) error {
		token, _, err := r.oneToken(area)
		if err != nil {
			return err
		}
		changed := token.APIToken
		changed.Paused = paused
		if _, err := r.server.Accounts.ChangeToken(r.Context(), r.keeper(area), token.ID, token.Version(), changed); err != nil {
			return tokenProblem(err)
		}
		notice := texts.TokenResumedNotice
		if paused {
			notice = texts.TokenPausedNotice
		}
		return r.redirect(area.Path+"/"+strconv.FormatInt(token.ID, 10), notice.In(r.lang()))
	}
}

func (r *request) revokeToken(area tokenArea) error {
	id, err := r.tokenID()
	if err != nil {
		return err
	}
	if err := r.server.Accounts.RevokeToken(r.Context(), r.user, id); err != nil {
		return err
	}
	return r.redirect(area.Path, texts.TokenRevoked.In(r.lang()))
}
