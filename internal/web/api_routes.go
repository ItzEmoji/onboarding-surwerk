package web

import (
	"slices"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

// apiRoute is one endpoint of the REST API. Keeping the routes in a table lets
// tests compare them with the OpenAPI file and with the pages.
type apiRoute struct {
	method, path string
	permission   model.Permission
	handler      func(*apiRequest) error
	instead      model.Permission // also enough, for tokens from earlier versions
	creates      bool             // accepts an Idempotency-Key
}

func (a apiRoute) or(permission model.Permission) apiRoute {
	a.instead = permission
	return a
}

func (a apiRoute) once() apiRoute {
	a.creates = true
	return a
}

func (a apiRoute) allows(token model.APIToken) bool {
	return a.permission == "" || token.Allows(a.permission) || a.instead != "" && token.Allows(a.instead)
}

const apiPicturePath = "/api/v1/profile/picture"

func apiRoutes() []apiRoute {
	route := func(method, path string, permission model.Permission, handler func(*apiRequest) error) apiRoute {
		return apiRoute{method: method, path: "/api/v1/" + path, permission: permission, handler: handler}
	}
	routes := []apiRoute{
		route("POST", "onboardings", model.CreateCases, (*apiRequest).startOnboarding).once(),
		route("GET", "onboardings/fields", model.CreateCases, (*apiRequest).onboardingFields),
		route("POST", "offboardings", model.CreateCases, (*apiRequest).startOffboarding).once(),
		route("GET", "offboardings/fields", model.CreateCases, (*apiRequest).offboardingFields),
		route("GET", "cases", model.ReadCases, (*apiRequest).listCases),
		route("GET", "cases/{caseNumber}", model.ReadCases, (*apiRequest).showCase),
		route("GET", "cases/{caseNumber}/audit", model.ReadCases, (*apiRequest).showAudit),
		route("POST", "cases/{caseNumber}/cancel", model.ManageCases, (*apiRequest).cancelCase),
		route("GET", "cases/{caseNumber}/comments", model.ReadCases, (*apiRequest).listComments),
		route("POST", "cases/{caseNumber}/comments", model.WriteComments, (*apiRequest).commentCase).once(),
		route("GET", "timers", model.ManageCases, (*apiRequest).listTimers),
		route("POST", "cases/{caseNumber}/timers/{id}/fire", model.ManageCases, (*apiRequest).fireTimer),

		route("GET", "tickets", model.ReadTickets, (*apiRequest).listTickets),
		route("GET", "tickets/{ticketNumber}", model.ReadTickets, (*apiRequest).showTicket),
		route("POST", "tickets/{ticketNumber}/complete", model.CompleteTickets, (*apiRequest).completeTicket),
		route("POST", "tickets/{ticketNumber}/retry", model.CompleteTickets, (*apiRequest).retryTicket),
		route("POST", "tickets/{ticketNumber}/take", model.CompleteTickets, (*apiRequest).takeTicket),
		route("POST", "tickets/{ticketNumber}/release", model.CompleteTickets, (*apiRequest).releaseTicket),
		route("POST", "tickets/{ticketNumber}/assign", model.CompleteTickets, (*apiRequest).assignTicket),
		route("GET", "tickets/{ticketNumber}/comments", model.ReadTickets, (*apiRequest).listComments),
		route("POST", "tickets/{ticketNumber}/comments", model.WriteComments, (*apiRequest).commentTicket).or(model.CompleteTickets).once(),
		route("POST", "comments/add", model.WriteComments, (*apiRequest).addComment).once(),
		route("PATCH", "comments/{id}", model.WriteComments, (*apiRequest).editComment),
		route("DELETE", "comments/{id}", model.WriteComments, (*apiRequest).deleteComment),

		route("GET", "profile", model.ReadProfile, (*apiRequest).showProfile),
		route("PATCH", "profile", model.WriteProfile, (*apiRequest).changeProfile),
		route("PUT", "profile/picture", model.WriteProfile, (*apiRequest).changePicture),
		route("GET", "pictures/{id}", model.ReadProfile, (*apiRequest).showPicture),
		route("POST", "profile/password", model.WriteProfile, (*apiRequest).changePassword),
		route("GET", "profile/sessions", model.ReadProfile, (*apiRequest).listSessions),
		route("DELETE", "profile/sessions", model.WriteProfile, (*apiRequest).endOwnSessions),
		route("GET", "profile/tokens", model.ReadProfile, (*apiRequest).listOwnTokens),
		route("POST", "profile/tokens", model.WriteTokens, (*apiRequest).createOwnToken).once(),
		route("DELETE", "profile/tokens/{id}", model.WriteTokens, (*apiRequest).revokeOwnToken),

		route("GET", "users", model.ReadUsers, (*apiRequest).listUsers),
		route("POST", "users", model.WriteUsers, (*apiRequest).createUser).once(),
		route("GET", "users/{id}", model.ReadUsers, (*apiRequest).showUser),
		route("PATCH", "users/{id}", model.WriteUsers, (*apiRequest).changeUser),
		route("DELETE", "users/{id}/sessions", model.WriteUsers, (*apiRequest).endUserSessions),
		route("DELETE", "users/{id}/picture", model.WriteUsers, (*apiRequest).removeUserPicture),
		route("GET", "directory", model.ReadUsers, (*apiRequest).searchDirectory),

		route("GET", "settings", model.ReadSettings, (*apiRequest).listSettings),
		route("GET", "settings/{group}", model.ReadSettings, (*apiRequest).showSettings),
		route("PATCH", "settings/{group}", model.WriteSettings, (*apiRequest).changeSettings),
		route("POST", "settings/{group}/preview", model.WriteSettings, (*apiRequest).previewSettings),
		route("POST", "settings/{group}/test", model.WriteSettings, (*apiRequest).testSettings),

		route("GET", "tokens", model.ReadUsers, (*apiRequest).listTokens),
		route("POST", "tokens", model.WriteTokens, (*apiRequest).createServiceToken).once(),
		route("DELETE", "tokens/{id}", model.WriteTokens, (*apiRequest).revokeToken),
		route("POST", "tokens/scim", model.WriteTokens, (*apiRequest).createSCIMToken).once(),

		route("GET", "log", model.ReadOperations, (*apiRequest).showLog),
		route("GET", "outbox", model.ReadOperations, (*apiRequest).listOutbox),
		route("POST", "outbox/{id}/send", model.WriteOperations, (*apiRequest).resendMessage),
		route("POST", "demo/load", model.WriteOperations, (*apiRequest).loadDemo),
		route("GET", "status", "", (*apiRequest).showStatus),
	}
	for _, c := range collections {
		read, write := model.ReadMasterData, model.WriteMasterData
		listing := route("GET", c.key, read, c.list)
		if c.key == profilesKey { // everybody may read them, as before
			listing.permission, listing.instead = model.ReadRoleProfiles, model.ReadMasterData
		}
		routes = append(routes, listing, route("POST", c.key, write, c.create).once(), route("GET", c.key+"/{id}", read, c.show),
			route("PATCH", c.key+"/{id}", write, c.change))
		if c.deletes {
			routes = append(routes, route("DELETE", c.key+"/{id}", write, c.remove))
		}
	}
	return routes
}

// guardRole refuses endpoints of administrators to everybody else. A service
// token was made by an administrator, its permissions are the only limit.
func (r *apiRequest) guardRole(permission model.Permission) error {
	if slices.Contains(permission.OnlyFor(), model.RoleAdmin) && len(permission.OnlyFor()) == 1 && !r.actor.Has(model.RoleAdmin) {
		return forbidden(texts.AdminOnly)
	}
	return nil
}
