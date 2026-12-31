package web

import (
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ItzEmoji/onboarding-surwerk/internal/accounts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/process"
	"github.com/ItzEmoji/onboarding-surwerk/internal/settings"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/tickets"
)

// openAPI is the machine-readable description of the REST API. The page
// /api/docs is built from it.
//
//go:embed openapi.json
var openAPI []byte

// apiRequest is one call of the REST API.
type apiRequest struct {
	*http.Request
	w      http.ResponseWriter
	server *Server
	token  model.APIToken
	owner  model.User // of the token
	actor  tickets.Actor
}

// Codes of errors that concern the call and not the process.
const (
	codeUnauthorized tickets.Code = "unauthorized"
	codeDisabled     tickets.Code = "disabled"
	codeMediaType    tickets.Code = "unsupported_media_type"
	codeBadRequest   tickets.Code = "bad_request"
	codeInternal     tickets.Code = "internal"
	codeUnavailable  tickets.Code = "unavailable"
	codeNeedsVersion tickets.Code = "precondition_required"
	codeTooMany      tickets.Code = "too_many_requests"
)

// apiError follows RFC 9457. The part "error" is the form of earlier versions.
type apiError struct {
	Title      string       `json:"title"`
	Status     int          `json:"status"`
	Detail     string       `json:"detail"`
	Code       tickets.Code `json:"code"`
	Field      string       `json:"field,omitempty"`
	CaseNumber string       `json:"caseNumber,omitempty"`
	Error      oldError     `json:"error"`
}

type oldError struct {
	Code       tickets.Code `json:"code"`
	Message    string       `json:"message"`
	Field      string       `json:"field,omitempty"`
	CaseNumber string       `json:"caseNumber,omitempty"`
}

func apiProblem(code tickets.Code, message texts.Phrase) error {
	return &tickets.Error{Code: code, Message: message}
}

// api protects an endpoint and turns errors into JSON.
func (s *Server) api(route apiRoute) http.HandlerFunc {
	return func(w http.ResponseWriter, httpRequest *http.Request) {
		r := &apiRequest{Request: httpRequest, w: w, server: s}
		err := r.guard(route)
		if err == nil && route.creates {
			err = r.once(route.handler)
		} else if err == nil {
			err = route.handler(r)
		}
		if err != nil {
			r.fail(err)
		}
	}
}

func (r *apiRequest) fail(err error) {
	known := &tickets.Error{Code: codeInternal, Message: texts.InternalError}
	if errors.Is(err, store.ErrNotFound) {
		known = &tickets.Error{Code: tickets.NotFound, Message: texts.EntryUnknown}
	} else if !errors.As(err, &known) {
		slog.Error("API request failed", "path", r.URL.Path, "error", err)
	}
	if known.Code == codeUnauthorized {
		r.w.Header().Set("WWW-Authenticate", "Bearer")
	}
	status, message := statusOf(known.Code), known.In(texts.Current())
	writeAs(r.w, "application/problem+json", status, apiError{http.StatusText(status), status, message, known.Code, known.Field, known.CaseNumber,
		oldError{known.Code, message, known.Field, known.CaseNumber}})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	writeAs(w, "application/json; charset=utf-8", status, value)
}

func writeAs(w http.ResponseWriter, contentType string, status int, value any) {
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(status)
	// The status line is already sent, so an encoding error cannot be reported.
	_ = json.NewEncoder(w).Encode(value)
}

// guard decides whether the caller may use the endpoint. Without a valid token
// the answer is always 401, also for requests from the server itself. Headers
// such as X-Forwarded-For are ignored, because every caller can invent them.
func (r *apiRequest) guard(route apiRoute) error {
	address := remoteAddress(r.RemoteAddr)
	scheme, secret, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	if !strings.EqualFold(scheme, "Bearer") {
		secret = ""
	}
	token, owner, err := r.server.Accounts.Authenticate(r.Context(), strings.TrimSpace(secret), address)
	switch {
	case errors.Is(err, accounts.ErrToken), err == nil && token.Kind == model.SCIMToken:
		return apiProblem(codeUnauthorized, texts.TokenInvalid)
	case err != nil:
		slog.Error("API token cannot be checked", "error", err)
		return apiProblem(codeUnavailable, texts.DatabaseOffline)
	}
	r.token, r.owner, r.actor = token, owner, tickets.ViaToken(token, owner)
	var values settings.Values
	err = r.server.Tickets.Store.View(r.Context(), func(tx *store.Tx) (err error) {
		values, err = settings.Load(tx)
		return err
	})
	if err != nil {
		return err
	}
	if !values.Bool(settings.APIEnabled) {
		return apiProblem(codeDisabled, texts.APIOff)
	}
	if values.Bool(settings.APIRestricted) && !callerAllowed(address, ownAddresses(), values.AllowedNetworks()) {
		return apiProblem(tickets.Forbidden, texts.APIAddressRefused)
	}
	if err := r.checkLimit(values); err != nil {
		return err
	}
	if err := r.guardRoute(route); err != nil {
		return err
	}
	if r.Method == http.MethodGet || r.Method == http.MethodDelete {
		return nil
	}
	kind, parameters, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	charset := parameters["charset"]
	if err != nil || kind != "application/json" || charset != "" && !strings.EqualFold(charset, "utf-8") {
		return apiProblem(codeMediaType, texts.APIContentType)
	}
	return nil
}

// remoteAddress is the other end of the connection, or an invalid address.
func remoteAddress(remote string) netip.Addr {
	parsed, _ := netip.ParseAddrPort(remote)
	return parsed.Addr().Unmap().WithZone("")
}

// ownAddresses returns the addresses of this computer. A script on the server
// that uses the computer name arrives with one of them.
func ownAddresses() (addresses []netip.Addr) {
	found, err := net.InterfaceAddrs()
	if err != nil {
		slog.Warn("Own addresses not readable", "error", err)
	}
	for _, address := range found {
		if prefix, err := netip.ParsePrefix(address.String()); err == nil {
			addresses = append(addresses, prefix.Addr().Unmap())
		}
	}
	return addresses
}

func callerAllowed(address netip.Addr, own []netip.Addr, networks []netip.Prefix) bool {
	return address.IsLoopback() || slices.Contains(own, address) ||
		slices.ContainsFunc(networks, func(network netip.Prefix) bool { return network.Contains(address) })
}

// body reads the JSON object of a request.
func (r *apiRequest) body() (map[string]any, error) {
	content, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, apiProblem(codeBadRequest, texts.APITooLarge)
	}
	if !utf8.Valid(content) {
		return nil, apiProblem(codeBadRequest, texts.APINotUTF8)
	}
	decoder := json.NewDecoder(strings.NewReader(string(content)))
	decoder.UseNumber()
	var object map[string]any
	if err := decoder.Decode(&object); err != nil || object == nil {
		return nil, apiProblem(codeBadRequest, texts.APINotJSON)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, apiProblem(codeBadRequest, texts.APIMoreContent)
	}
	return object, nil
}

// values reads an object that has no other than the named fields.
func (r *apiRequest) values(names ...string) (map[string]string, error) {
	object, err := r.body()
	if err != nil {
		return nil, err
	}
	for name := range object {
		if !slices.Contains(names, name) {
			return nil, &tickets.Error{Code: tickets.Invalid, Field: name, Message: texts.FieldUnknown.With(name)}
		}
	}
	return plainValues(object)
}

// onlyText reads an object with a single field.
func (r *apiRequest) onlyText(name string) (string, error) {
	values, err := r.values(name)
	return values[name], err
}

// plainValues converts the values to the form that web forms send.
func plainValues(object map[string]any) (map[string]string, error) {
	values := map[string]string{}
	for name, value := range object {
		switch value := value.(type) {
		case nil:
			values[name] = ""
		case string:
			values[name] = value
		case json.Number:
			values[name] = value.String()
		case bool:
			values[name] = "false"
			if value {
				values[name] = "true"
			}
		default:
			return nil, &tickets.Error{Code: tickets.Invalid, Field: name, Message: texts.APIValueKind.With(name)}
		}
	}
	return values, nil
}

func (r *apiRequest) base() string {
	if r.TLS != nil {
		return "https://" + r.Host
	}
	return "http://" + r.Host
}

// The prefixes EIN and AUS belong to the case numbers. The API uses full words.
var caseTypes = map[string]model.CaseType{"onboarding": model.Onboarding, "offboarding": model.Offboarding}

var ticketStatuses = []model.TicketStatus{model.TicketOpen, model.TicketInProgress, model.TicketDone, model.TicketFailed, model.TicketCancelled}

func nameOf[T comparable](names map[string]T, value T) string {
	for name, candidate := range names {
		if candidate == value {
			return name
		}
	}
	return ""
}

func names[T any](values map[string]T) string {
	var list []string
	for name := range values {
		list = append(list, name)
	}
	slices.Sort(list)
	return strings.Join(list, ", ")
}

// moment is a point in time, or null.
func moment(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	t = t.UTC()
	return &t
}

// listJSON makes sure that an empty list is [] and not null.
func listJSON[From, To any](items []From, convert func(From) To) []To {
	result := make([]To, 0, len(items))
	for _, item := range items {
		result = append(result, convert(item))
	}
	return result
}

func same[T any](item T) T { return item }

// Starting

type startedJSON struct {
	CaseNumber      string           `json:"caseNumber"`
	PersonnelNumber string           `json:"personnelNumber"`
	Status          model.CaseStatus `json:"status"`
	URL             string           `json:"url"`
	Warnings        []string         `json:"warnings"`
}

func (r *apiRequest) start(service func(map[string]string) (tickets.Started, error)) error {
	object, err := r.body()
	if err != nil {
		return err
	}
	values, err := plainValues(object)
	if err != nil {
		return err
	}
	started, err := service(values)
	if err != nil {
		return err
	}
	writeJSON(r.w, http.StatusCreated, startedJSON{started.CaseNumber, started.PersonnelNo, started.Status,
		r.base() + "/cases/" + started.CaseNumber, listJSON(started.Warnings, same)})
	return nil
}

func (r *apiRequest) startOnboarding() error {
	return r.start(func(values map[string]string) (tickets.Started, error) {
		return r.server.Tickets.StartOnboarding(r.Context(), r.actor, values)
	})
}

func (r *apiRequest) startOffboarding() error {
	return r.start(func(values map[string]string) (tickets.Started, error) {
		return r.server.Tickets.StartOffboarding(r.Context(), r.actor, values)
	})
}

// Cases

type caseJSON struct {
	CaseNumber  string           `json:"caseNumber"`
	Type        string           `json:"type"`
	Status      model.CaseStatus `json:"status"`
	Employee    string           `json:"employee"`
	CreatedAt   *time.Time       `json:"createdAt"`
	IBANInvalid bool             `json:"ibanInvalid"`
	URL         string           `json:"url"`
}

type stepJSON struct {
	Element string        `json:"element"`
	Name    string        `json:"name"`
	State   process.State `json:"state"`
}

type timerJSON struct {
	ID         int64      `json:"id"`
	CaseNumber string     `json:"caseNumber"`
	Element    string     `json:"element"`
	Name       string     `json:"name"`
	DueAt      *time.Time `json:"dueAt"`
}

type historyJSON struct {
	At      *time.Time `json:"at"`
	Actor   string     `json:"actor"`
	Element string     `json:"element,omitempty"`
	Text    string     `json:"text"`
}

type auditJSON struct {
	Login         string     `json:"login"`
	Simulated     bool       `json:"simulated"`
	DisabledAt    *time.Time `json:"disabledAt"`
	ReadBackAt    *time.Time `json:"readBackAt"`
	Enabled       bool       `json:"enabled"`
	RemovedGroups []string   `json:"removedGroups"`
	GroupsAfter   []string   `json:"groupsAfter"`
	CompletedAt   *time.Time `json:"completedAt"`
}

func newAudit(a model.AuditRecord) auditJSON {
	return auditJSON{a.Login, a.Simulated, moment(a.DisabledAt), moment(a.ReadBackAt), a.Enabled,
		listJSON(a.RemovedGroups, same), listJSON(a.GroupsAfter, same), moment(a.CompletedAt)}
}

type caseDetailJSON struct {
	caseJSON
	Details []tickets.Detail `json:"details"`
	Tickets []ticketJSON     `json:"tickets"`
	Steps   []stepJSON       `json:"steps"`
	Timers  []timerJSON      `json:"timers"`
	History []historyJSON    `json:"history"`
	Audit   *auditJSON       `json:"audit"`

	Comments []commentJSON `json:"comments"`
	// Withheld names the parts that are empty because the token may not read them.
	Withheld []string `json:"withheld"`
}

func (r *apiRequest) caseRow(row tickets.CaseRow) caseJSON {
	return caseJSON{row.Number, nameOf(caseTypes, row.Type), row.Status, row.Employee, moment(row.CreatedAt), row.IBANFlag,
		r.base() + "/cases/" + row.Number}
}

func (r *apiRequest) listCases() error {
	query := r.URL.Query()
	caseType, known := caseTypes[query.Get("type")]
	if query.Get("type") != "" && !known {
		return &tickets.Error{Code: tickets.Invalid, Field: "type", Message: texts.APITypes.With(names(caseTypes))}
	}
	status := model.CaseStatus(query.Get("status"))
	if !slices.Contains([]model.CaseStatus{"", model.CaseRunning, model.CaseDone, model.CaseCancelled}, status) {
		return &tickets.Error{Code: tickets.Invalid, Field: "status", Message: texts.APICaseStatuses}
	}
	rows, err := r.server.Tickets.Cases(r.Context(), r.actor, "", string(caseType), string(status))
	if err != nil {
		return err
	}
	return writeList(r, listOf{"cases", []string{"createdAt", "caseNumber", "employee", "status", "type"}, nil}, listJSON(rows, r.caseRow))
}

func (r *apiRequest) showCase() error {
	view, err := r.server.Tickets.Case(r.Context(), r.actor, r.PathValue("caseNumber"))
	if err != nil {
		return err
	}
	result := caseDetailJSON{caseJSON: r.caseRow(view.CaseRow), Details: listJSON(view.Details, same), Tickets: listJSON(view.Tickets, r.ticketRow),
		Steps:  listJSON(view.Steps, func(s process.Step) stepJSON { return stepJSON{s.ID, s.Title().String(), s.State} }),
		Timers: listJSON(view.Timers, newTimer), Comments: listJSON(view.Comments, r.comment), Withheld: []string{},
		History: listJSON(view.History, func(e model.LogEntry) historyJSON {
			return historyJSON{moment(e.At), e.Actor, e.Element, e.Text}
		})}
	if view.Audit != nil {
		audit := newAudit(*view.Audit)
		result.Audit = &audit
	}
	if r.token.Restrictions.LimitsTickets() {
		result.Withheld = append(result.Withheld, "timers")
	}
	if !r.may(model.ViewCaseHistory) {
		result.Steps, result.History = []stepJSON{}, []historyJSON{}
		result.Withheld = append(result.Withheld, "steps", "history")
	}
	if !r.may(model.ListCaseComments) || r.token.Restrictions.LimitsTickets() {
		result.Comments, result.Withheld = []commentJSON{}, append(result.Withheld, "comments")
	}
	if !r.may(model.ViewAudits) || r.token.Restrictions.LimitsTickets() {
		result.Audit, result.Withheld = nil, append(result.Withheld, "audit")
	}
	writeJSON(r.w, http.StatusOK, result)
	return nil
}

// Tickets

type ticketJSON struct {
	TicketNumber string             `json:"ticketNumber"`
	CaseNumber   string             `json:"caseNumber"`
	Employee     string             `json:"employee"`
	Element      string             `json:"element"`
	Title        string             `json:"title"`
	Lane         model.Role         `json:"lane"`
	Status       model.TicketStatus `json:"status"`
	Assignee     string             `json:"assignee,omitempty"`
	CreatedAt    *time.Time         `json:"createdAt"`
	DueAt        *time.Time         `json:"dueAt"`
	Overdue      bool               `json:"overdue"`
	CompletedAt  *time.Time         `json:"completedAt"`
	CompletedBy  string             `json:"completedBy,omitempty"`
	Error        string             `json:"error,omitempty"`
	URL          string             `json:"url"`
}

type ticketDetailJSON struct {
	ticketJSON
	Instruction string           `json:"instruction"`
	Details     []tickets.Detail `json:"details"`
	Fields      []tickets.Field  `json:"fields"`
	Comments    []commentJSON    `json:"comments"`
	CanComplete bool             `json:"canComplete"`
	// The password itself is only shown in the web interface.
	InitialPasswordWaiting bool     `json:"initialPasswordWaiting"`
	Withheld               []string `json:"withheld"` // as for a case
}

func (r *apiRequest) ticketRow(row tickets.TicketRow) ticketJSON {
	return ticketJSON{TicketNumber: row.Number, CaseNumber: row.CaseNumber, Employee: row.Employee, Element: row.Element, Title: row.Title,
		Lane: row.Role, Status: row.Status, Assignee: row.Assignee, CreatedAt: moment(row.CreatedAt), DueAt: moment(row.DueAt),
		Overdue: row.Overdue, CompletedAt: moment(row.CompletedAt), CompletedBy: row.CompletedBy, Error: row.Error,
		URL: r.base() + "/tickets/" + row.Number}
}

func (r *apiRequest) listTickets() error {
	query := r.URL.Query()
	filter := tickets.TicketFilter{Case: query.Get("case"), Lane: query.Get("lane"), Status: query.Get("status")}
	if filter.Status != "" && filter.Status != tickets.AllStatuses && !slices.Contains(ticketStatuses, model.TicketStatus(filter.Status)) {
		return &tickets.Error{Code: tickets.Invalid, Field: "status",
			Message: texts.APITicketStatuses}
	}
	rows, err := r.server.Tickets.Tickets(r.Context(), r.actor, filter)
	if err != nil {
		return err
	}
	return writeList(r, listOf{"tickets", []string{"dueAt", "createdAt", "ticketNumber", "employee", "lane", "status"}, []string{"assignee", "overdue"}}, listJSON(rows, r.ticketRow))
}

func (r *apiRequest) showTicket() error {
	view, err := r.server.Tickets.Ticket(r.Context(), r.actor, r.PathValue("ticketNumber"))
	if err != nil {
		return err
	}
	row, withheld := view.TicketRow, []string{}
	if !r.may(model.ListComments) {
		view.Comments, withheld = nil, []string{"comments"}
	}
	writeJSON(r.w, http.StatusOK, ticketDetailJSON{ticketJSON: r.ticketRow(row), Instruction: view.Instruction,
		Details: listJSON(view.Details, same), Fields: listJSON(view.Fields, same),
		Comments:    listJSON(view.Comments, r.comment),
		CanComplete: view.CanComplete || view.CanRetry, InitialPasswordWaiting: view.HasPassword, Withheld: withheld})
	return nil
}

// completeTicket expects {"fields": {…}}.
func (r *apiRequest) completeTicket() error {
	object, err := r.body()
	if err != nil {
		return err
	}
	fields, isObject := object["fields"].(map[string]any)
	if object["fields"] != nil && !isObject {
		return &tickets.Error{Code: tickets.Invalid, Field: "fields", Message: texts.APIFieldsObject}
	}
	delete(object, "fields")
	for name := range object {
		return &tickets.Error{Code: tickets.Invalid, Field: name, Message: texts.APIFieldMisplaced.With(name)}
	}
	values, err := plainValues(fields)
	if err != nil {
		return err
	}
	number := r.PathValue("ticketNumber")
	if err := r.server.Tickets.Complete(r.Context(), r.actor, number, values); err != nil {
		return err
	}
	return r.showChanged()
}

// showChanged answers with the changed ticket, but only if the token may read it.
func (r *apiRequest) showChanged() error {
	if !r.may(model.ViewTickets) {
		r.w.WriteHeader(http.StatusNoContent)
		return nil
	}
	err := r.showTicket()
	var problem *tickets.Error
	if errors.As(err, &problem) && problem.Code == tickets.NotFound {
		return r.nothing() // the change has moved the ticket out of the restrictions of the token
	}
	return err
}
