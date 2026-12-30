// Package scim lets an identity system such as Microsoft Entra ID create, update
// and deactivate SSO accounts and their groups (RFC 7643 and 7644). It never
// touches local accounts, domain accounts, Active Directory or cases.
package scim

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/accounts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/settings"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

// Path is the start of all addresses.
const Path = "/scim/v2"

const (
	errorSchema = "urn:ietf:params:scim:api:messages:2.0:Error"
	listSchema  = "urn:ietf:params:scim:api:messages:2.0:ListResponse"
	pageSize    = 100
	maxPageSize = 200
)

// Service answers the requests of the identity system.
type Service struct {
	Store    store.Store
	Accounts *accounts.Service
	Now      func() time.Time
}

// problem is an error that the identity system shows in its log.
type problem struct {
	status int
	kind   string // scimType of RFC 7644, can be empty
	detail string
}

func (p *problem) Error() string { return p.detail }

func invalid(format string, values ...any) error {
	return &problem{http.StatusBadRequest, "invalidValue", fmt.Sprintf(format, values...)}
}

var errNotFound = &problem{http.StatusNotFound, "", "Resource not found"}

// resource is a user or a group as JSON.
type resource = map[string]any

// call is one request.
type call struct {
	*http.Request
	service *Service
	values  settings.Values
	base    string // address of this server up to Path
}

// Handler returns the endpoints. Every one of them needs the SCIM token.
func (s *Service) Handler() http.Handler {
	mux := http.NewServeMux()
	for pattern, handler := range map[string]func(*call) (int, any, error){
		"GET /Users":                 (*call).listUsers,
		"POST /Users":                (*call).createUser,
		"GET /Users/{id}":            (*call).showUser,
		"PUT /Users/{id}":            (*call).replaceUser,
		"PATCH /Users/{id}":          (*call).patchUser,
		"DELETE /Users/{id}":         (*call).deleteUser,
		"GET /Groups":                (*call).listGroups,
		"POST /Groups":               (*call).createGroup,
		"GET /Groups/{id}":           (*call).showGroup,
		"PUT /Groups/{id}":           (*call).replaceGroup,
		"PATCH /Groups/{id}":         (*call).patchGroup,
		"DELETE /Groups/{id}":        (*call).deleteGroup,
		"GET /ServiceProviderConfig": (*call).providerConfig,
		"GET /ResourceTypes":         (*call).resourceTypes,
		"GET /ResourceTypes/{id}":    (*call).resourceType,
		"GET /Schemas":               (*call).schemas,
		"GET /Schemas/{id}":          (*call).schema,
		"/":                          func(*call) (int, any, error) { return 0, nil, errNotFound },
	} {
		mux.HandleFunc(pattern, s.endpoint(handler))
	}
	return http.StripPrefix(Path, mux)
}

func (s *Service) endpoint(handler func(*call) (int, any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c := &call{Request: r, service: s, base: "http://" + r.Host + Path}
		if r.TLS != nil {
			c.base = "https://" + r.Host + Path
		}
		err := c.guard()
		var status int
		var answer any
		if err == nil {
			status, answer, err = handler(c)
		}
		if err != nil {
			status, answer = describe(r, err)
		}
		if status == http.StatusUnauthorized {
			w.Header().Set("WWW-Authenticate", "Bearer")
		}
		w.Header().Set("Content-Type", "application/scim+json; charset=utf-8")
		if created, ok := answer.(resource); ok && status == http.StatusCreated {
			w.Header().Set("Location", created["meta"].(resource)["location"].(string))
		}
		w.WriteHeader(status)
		if answer != nil {
			_ = json.NewEncoder(w).Encode(answer) // the status line is already sent
		}
	}
}

func describe(r *http.Request, err error) (int, any) {
	known := &problem{http.StatusInternalServerError, "", texts.InternalError.String()}
	if !errors.As(err, &known) {
		slog.Error("SCIM request failed", "path", r.URL.Path, "error", err)
	}
	answer := resource{"schemas": []string{errorSchema}, "status": strconv.Itoa(known.status), "detail": known.detail}
	if known.kind != "" {
		answer["scimType"] = known.kind
	}
	return known.status, answer
}

// guard accepts only a SCIM token. Tokens of the REST API get the same answer
// as unknown ones.
func (c *call) guard() error {
	scheme, secret, _ := strings.Cut(c.Header.Get("Authorization"), " ")
	if !strings.EqualFold(scheme, "Bearer") {
		secret = ""
	}
	address, _ := netip.ParseAddrPort(c.RemoteAddr)
	token, _, err := c.service.Accounts.Authenticate(c.Context(), strings.TrimSpace(secret), address.Addr().Unmap().WithZone(""))
	switch {
	case errors.Is(err, accounts.ErrToken), err == nil && token.Kind != model.SCIMToken:
		return &problem{http.StatusUnauthorized, "", texts.TokenInvalid.String()}
	case err != nil:
		return err
	}
	err = c.service.Store.View(c.Context(), func(tx *store.Tx) (err error) {
		c.values, err = settings.Load(tx)
		return err
	})
	if err != nil {
		return err
	}
	if !c.values.Bool(settings.SCIMEnabled) {
		return &problem{http.StatusForbidden, "", texts.SCIMOff.String()}
	}
	return nil
}

func (c *call) view(fn func(*store.Tx) error) error { return c.service.Store.View(c.Context(), fn) }

// update runs one change at a time, also compared with sign-ins, so that names
// stay unique and roles always fit the groups.
func (c *call) update(fn func(*store.Tx) error) error {
	return c.service.Store.Update(c.Context(), func(tx *store.Tx) error {
		if _, err := tx.Next("lock:admin"); err != nil {
			return err
		}
		return fn(tx)
	})
}

func (c *call) log(tx *store.Tx, text string) error {
	return tx.Log.Insert(&model.LogEntry{At: c.service.Now(), Actor: "SCIM", Text: text})
}

func (c *call) id() (int64, error) {
	id, err := strconv.ParseInt(c.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		return 0, errNotFound
	}
	return id, nil
}

func (c *call) body() (object map[string]any, err error) {
	kind, _, err := mime.ParseMediaType(c.Header.Get("Content-Type"))
	if err != nil || kind != "application/scim+json" && kind != "application/json" {
		return nil, &problem{http.StatusUnsupportedMediaType, "", "Please send application/scim+json"}
	}
	if err := json.NewDecoder(c.Body).Decode(&object); err != nil || object == nil {
		return nil, &problem{http.StatusBadRequest, "invalidSyntax", "The body is not a JSON object"}
	}
	return object, nil
}

// list returns the page of the resources that match the filter. The function
// get returns the values of an attribute, or false if nobody can filter by it.
func (c *call) list(all []resource, get func(r resource, attribute string) ([]string, bool)) (int, any, error) {
	conditions, err := parseFilter(c.FormValue("filter"))
	if err != nil {
		return 0, nil, err
	}
	found := []resource{}
	for _, r := range all {
		matches := true
		for _, condition := range conditions {
			values, known := get(r, condition.attribute)
			if !known {
				return 0, nil, unknownFilter(condition.attribute)
			}
			matches = matches && containsFold(values, condition.value)
		}
		if matches {
			found = append(found, r)
		}
	}
	// Without any resource, nobody has noticed a wrong attribute yet.
	for _, condition := range conditions {
		if _, known := get(resource{}, condition.attribute); !known {
			return 0, nil, unknownFilter(condition.attribute)
		}
	}
	start, count := number(c.FormValue("startIndex"), 1), number(c.FormValue("count"), pageSize)
	start, count = max(start, 1), min(max(count, 0), maxPageSize)
	from := min(start-1, len(found))
	page := found[from:min(from+count, len(found))]
	return http.StatusOK, resource{"schemas": []string{listSchema}, "totalResults": len(found), "startIndex": start, "itemsPerPage": len(page), "Resources": page}, nil
}

func number(text string, otherwise int) int {
	if value, err := strconv.Atoi(text); err == nil {
		return value
	}
	return otherwise
}

func containsFold(values []string, text string) bool {
	for _, value := range values {
		if strings.EqualFold(value, text) {
			return true
		}
	}
	return false
}
