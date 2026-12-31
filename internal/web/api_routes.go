package web

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/ItzEmoji/onboarding-surwerk/internal/admin"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/settings"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/tickets"
)

// apiRoute is one endpoint of the REST API. Keeping the routes in a table lets
// tests compare them with the OpenAPI file and with the pages.
type apiRoute struct {
	method, path string
	permission   model.Permission
	byGroup      func(settingsPermissions) model.Permission // instead of permission, for the settings
	handler      func(*apiRequest) error
	creates      bool // accepts an Idempotency-Key
	open         bool // every valid token may use it; only for what tells about the token itself
}

func (a apiRoute) once() apiRoute {
	a.creates = true
	return a
}

// needs returns the permission for a request. Only an unknown group of settings
// has none.
func (a apiRoute) needs(group string) model.Permission {
	if a.byGroup == nil {
		return a.permission
	}
	permissions, known := permissionsOfSettings[settings.Group(group)]
	if !known {
		return ""
	}
	return a.byGroup(permissions)
}

// settingsPermissions are the permissions for one group of settings.
type settingsPermissions struct{ view, change, preview, test model.Permission }

var (
	generalSettings = settingsPermissions{model.ViewSettings, model.UpdateSettings, model.PreviewSettings, model.PreviewSettings}
	signInSettings  = settingsPermissions{model.ViewSignInSettings, model.ChangeSignInSettings, model.TestSignInSettings, model.TestSignInSettings}
)

// permissionsOfSettings says which resource a group of settings belongs to.
var permissionsOfSettings = map[settings.Group]settingsPermissions{
	settings.API:        generalSettings,
	settings.Interface:  generalSettings,
	settings.Pictures:   generalSettings,
	admin.DatabaseGroup: {model.ViewSettings, model.ChangeDatabase, model.PreviewSettings, model.PreviewSettings},
	settings.Access:     signInSettings,
	settings.LDAP:       signInSettings,
	settings.SSO:        signInSettings,
	settings.SCIM:       signInSettings,
	admin.PasswordGroup: signInSettings,
	settings.Rules:      {model.ViewProcessSettings, model.UpdateProcessSettings, model.PreviewProcess, model.PreviewProcess},
	settings.Mail:       {model.ViewNotifications, model.UpdateNotifications, model.TestNotifications, model.TestNotifications},
}

const (
	apiBase        = "/api/v1/"
	apiPicturePath = apiBase + "profile/picture"
)

func apiRoutes() []apiRoute {
	route := func(method, path string, permission model.Permission, handler func(*apiRequest) error) apiRoute {
		return apiRoute{method: method, path: apiBase + path, permission: permission, handler: handler}
	}
	forSettings := func(method, path string, permission func(settingsPermissions) model.Permission, handler func(*apiRequest) error) apiRoute {
		return apiRoute{method: method, path: apiBase + "settings/{group}" + path, byGroup: permission, handler: handler}
	}
	routes := []apiRoute{
		route("POST", "onboardings", model.CreateCases, (*apiRequest).startOnboarding).once(),
		route("GET", "onboardings/fields", model.CreateCases, (*apiRequest).onboardingFields),
		route("POST", "offboardings", model.CreateCases, (*apiRequest).startOffboarding).once(),
		route("GET", "offboardings/fields", model.CreateCases, (*apiRequest).offboardingFields),
		route("GET", "cases", model.ListCases, (*apiRequest).listCases),
		route("GET", "cases/{caseNumber}", model.ViewCases, (*apiRequest).showCase),
		route("GET", "cases/{caseNumber}/audit", model.ViewAudits, (*apiRequest).showAudit),
		route("POST", "cases/{caseNumber}/cancel", model.CancelCases, (*apiRequest).cancelCase),
		route("GET", "cases/{caseNumber}/comments", model.ListCaseComments, (*apiRequest).listComments),
		route("POST", "cases/{caseNumber}/comments", model.CreateCaseComments, (*apiRequest).commentCase).once(),
		route("GET", "timers", model.ListTimers, (*apiRequest).listTimers),
		route("POST", "cases/{caseNumber}/timers/{id}/fire", model.FireTimers, (*apiRequest).fireTimer),

		route("GET", "tickets", model.ListTickets, (*apiRequest).listTickets),
		route("GET", "tickets/{ticketNumber}", model.ViewTickets, (*apiRequest).showTicket),
		route("POST", "tickets/{ticketNumber}/complete", model.CompleteTickets, (*apiRequest).completeTicket),
		route("POST", "tickets/{ticketNumber}/retry", model.RetrySteps, (*apiRequest).retryTicket),
		route("POST", "tickets/{ticketNumber}/take", model.TakeTickets, (*apiRequest).takeTicket),
		route("POST", "tickets/{ticketNumber}/release", model.ReleaseTickets, (*apiRequest).releaseTicket),
		route("POST", "tickets/{ticketNumber}/assign", model.AssignTickets, (*apiRequest).assignTicket),
		route("GET", "tickets/{ticketNumber}/comments", model.ListComments, (*apiRequest).listComments),
		route("POST", "tickets/{ticketNumber}/comments", model.CreateComments, (*apiRequest).commentTicket).once(),
		route("POST", "comments/add", model.CreateComments, (*apiRequest).addComment).once(),
		route("PATCH", "comments/{id}", model.UpdateComments, (*apiRequest).editComment),
		route("DELETE", "comments/{id}", model.DeleteComments, (*apiRequest).deleteComment),

		route("GET", "profile", model.ViewProfile, (*apiRequest).showProfile),
		route("PATCH", "profile", model.UpdateProfile, (*apiRequest).changeProfile),
		route("PUT", "profile/picture", model.UpdateProfile, (*apiRequest).changePicture),
		route("GET", "pictures/{id}", model.ViewPictures, (*apiRequest).showPicture),
		route("POST", "profile/password", model.ChangeOwnPassword, (*apiRequest).changePassword),
		route("GET", "profile/sessions", model.ListSessions, (*apiRequest).listSessions),
		route("DELETE", "profile/sessions", model.EndOwnSessions, (*apiRequest).endOwnSessions),
		route("GET", "profile/tokens", model.ListTokens, (*apiRequest).listOwnTokens),
		route("POST", "profile/tokens", model.CreateTokens, (*apiRequest).createOwnToken).once(),
		route("DELETE", "profile/tokens/{id}", model.RevokeTokens, (*apiRequest).revokeOwnToken),

		route("GET", "users", model.ListUsers, (*apiRequest).listUsers),
		route("POST", "users", model.CreateUsers, (*apiRequest).createUser).once(),
		route("GET", "users/{id}", model.ViewUsers, (*apiRequest).showUser),
		route("PATCH", "users/{id}", model.UpdateUsers, (*apiRequest).changeUser),
		route("DELETE", "users/{id}/sessions", model.EndSessions, (*apiRequest).endUserSessions),
		route("DELETE", "users/{id}/picture", model.RemovePictures, (*apiRequest).removeUserPicture),
		route("GET", "directory", model.SearchDirectory, (*apiRequest).searchDirectory),

		route("GET", "settings", model.ListSettings, (*apiRequest).listSettings),
		forSettings("GET", "", func(p settingsPermissions) model.Permission { return p.view }, (*apiRequest).showSettings),
		forSettings("PATCH", "", func(p settingsPermissions) model.Permission { return p.change }, (*apiRequest).changeSettings),
		forSettings("POST", "/preview", func(p settingsPermissions) model.Permission { return p.preview }, (*apiRequest).previewSettings),
		forSettings("POST", "/test", func(p settingsPermissions) model.Permission { return p.test }, (*apiRequest).testSettings),

		route("GET", "tokens", model.ListAllTokens, (*apiRequest).listTokens),
		route("POST", "tokens", model.ManageOtherTokens, (*apiRequest).createServiceToken).once(),
		{method: "GET", path: apiBase + "tokens/verify", handler: (*apiRequest).verifyToken, open: true},
		route("GET", "tokens/permissions", model.ListTokens, (*apiRequest).listPermissions),
		route("GET", "tokens/templates", model.ListTokens, (*apiRequest).listTemplates),
		route("GET", "tokens/{id}", model.ViewTokens, (*apiRequest).showToken),
		route("PATCH", "tokens/{id}", model.UpdateTokens, (*apiRequest).changeToken),
		route("POST", "tokens/{id}/roll", model.RollTokens, (*apiRequest).rollToken),
		route("DELETE", "tokens/{id}", model.ManageOtherTokens, (*apiRequest).revokeToken),
		route("POST", "tokens/scim", model.CreateSCIMTokens, (*apiRequest).createSCIMToken).once(),

		route("GET", "log", model.ListLog, (*apiRequest).showLog),
		route("GET", "outbox", model.ListOutbox, (*apiRequest).listOutbox),
		route("POST", "outbox/{id}/send", model.SendMessages, (*apiRequest).resendMessage),
		route("POST", "demo/load", model.LoadSamples, (*apiRequest).loadDemo),
		route("GET", "status", model.ViewStatus, (*apiRequest).showStatus),
	}
	for _, c := range collections {
		routes = append(routes, route("GET", c.key, model.On(c.key, "list"), c.list), route("POST", c.key, model.On(c.key, "create"), c.create).once(),
			route("GET", c.key+"/{id}", model.On(c.key, "view"), c.show), route("PATCH", c.key+"/{id}", model.On(c.key, "update"), c.change))
		if c.deletes {
			routes = append(routes, route("DELETE", c.key+"/{id}", model.On(c.key, "delete"), c.remove))
		}
	}
	return routes
}

// checkRoutes makes the program refuse to start if an endpoint has no permission
// from the central table. Forgetting one must not open an endpoint.
func checkRoutes(routes []apiRoute) error {
	for _, route := range routes {
		groups := []settings.Group{""}
		if route.byGroup != nil {
			groups = admin.Groups()
		}
		for _, group := range groups {
			if permission := route.needs(string(group)); !route.open && !permission.Known() || route.open && permission != "" {
				return fmt.Errorf("the endpoint %s %s has no valid permission: %q", route.method, strings.Replace(route.path, "{group}", string(group), 1), permission)
			}
		}
	}
	return nil
}

// may reports whether this request has a permission.
func (r *apiRequest) may(permission model.Permission) bool {
	return model.Grant{Token: r.token, Owner: r.owner}.Allows(permission)
}

// require returns an error that names the missing permission.
func (r *apiRequest) require(permission model.Permission) error {
	if r.may(permission) {
		return nil
	}
	if roles := permission.Roles(); len(roles) > 0 && (model.Grant{Token: model.APIToken{Kind: model.ServiceToken, Permissions: r.token.Permissions}}).Allows(permission) {
		if len(roles) == 1 && roles[0] == model.RoleAdmin {
			return apiProblem(tickets.Forbidden, texts.OnlyAdministratorsMay.With(string(permission)))
		}
		var names []string
		for _, role := range roles {
			names = append(names, role.Label().String())
		}
		return apiProblem(tickets.Forbidden, texts.OwnerLacksRight.With(string(permission), strings.Join(names, ", ")))
	}
	return apiProblem(tickets.Forbidden, texts.TokenPermission.With(string(permission)))
}

// guardRoute checks the permission of the endpoint.
func (r *apiRequest) guardRoute(route apiRoute) error {
	if route.open {
		return nil
	}
	permission := route.needs(r.PathValue("group"))
	if permission == "" {
		return apiProblem(tickets.NotFound, texts.SectionUnknown)
	}
	err := r.require(permission)
	var problem *tickets.Error
	if errors.As(err, &problem) {
		r.server.Accounts.LogRefusal(r.Context(), r.token, problem.Message, remoteAddress(r.RemoteAddr))
	}
	return err
}

// metricsRoute is not below /api/v1/, because Prometheus expects this address.
func (s *Server) metricsRoute() apiRoute {
	return apiRoute{method: http.MethodGet, path: "/metrics", permission: model.ViewMetrics, handler: func(r *apiRequest) error {
		s.Metrics.ServeHTTP(r.w, r.Request)
		return nil
	}}
}

// permissions lists the permission of the endpoint, or for the settings those of
// all groups. An open endpoint has none.
func (a apiRoute) permissions() (list []model.Permission) {
	if a.open {
		return nil
	}
	if a.byGroup == nil {
		return []model.Permission{a.permission}
	}
	for _, group := range admin.Groups() {
		list = append(list, a.needs(string(group)))
	}
	return model.Sorted(list)
}
