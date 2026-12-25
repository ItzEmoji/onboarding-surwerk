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
	"os"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/process"
	"github.com/ItzEmoji/onboarding-surwerk/internal/settings"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/tickets"
	"github.com/ItzEmoji/onboarding-surwerk/internal/version"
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
}

// apiRoute is one endpoint of the REST API. Keeping the routes in a table lets
// a test compare them with the OpenAPI file.
type apiRoute struct {
	method, path string
	handler      func(*apiRequest) error
}

func apiRoutes() []apiRoute {
	return []apiRoute{
		{"GET", "/api/v1/health", (*apiRequest).health},
		{"POST", "/api/v1/onboardings", (*apiRequest).startOnboarding},
		{"POST", "/api/v1/offboardings", (*apiRequest).startOffboarding},
		{"GET", "/api/v1/cases", (*apiRequest).listCases},
		{"GET", "/api/v1/cases/{caseNumber}", (*apiRequest).showCase},
		{"GET", "/api/v1/tickets", (*apiRequest).listTickets},
		{"GET", "/api/v1/tickets/{ticketNumber}", (*apiRequest).showTicket},
		{"POST", "/api/v1/tickets/{ticketNumber}/complete", (*apiRequest).completeTicket},
		{"POST", "/api/v1/tickets/{ticketNumber}/comments", (*apiRequest).commentTicket},
		{"GET", "/api/v1/role-profiles", (*apiRequest).listRoleProfiles},
	}
}

// Codes of errors that concern the call and not the process.
const (
	codeDisabled    tickets.Code = "disabled"
	codeMediaType   tickets.Code = "unsupported_media_type"
	codeBadRequest  tickets.Code = "bad_request"
	codeInternal    tickets.Code = "internal"
	codeUnavailable tickets.Code = "unavailable"
)

type apiError struct {
	Code       tickets.Code `json:"code"`
	Message    string       `json:"message"`
	Field      string       `json:"field,omitempty"`
	CaseNumber string       `json:"caseNumber,omitempty"`
}

func apiProblem(code tickets.Code, message string) error {
	return &tickets.Error{Code: code, Message: message}
}

// api protects an endpoint and turns errors into JSON.
func (s *Server) api(handler func(*apiRequest) error) http.HandlerFunc {
	return func(w http.ResponseWriter, httpRequest *http.Request) {
		r := &apiRequest{httpRequest, w, s}
		err := r.guard()
		if err == nil {
			err = handler(r)
		}
		if err != nil {
			r.fail(err)
		}
	}
}

func (r *apiRequest) fail(err error) {
	known := &tickets.Error{Code: codeInternal, Message: "Es ist ein interner Fehler aufgetreten. Details stehen im Protokoll des Servers."}
	if !errors.As(err, &known) {
		slog.Error("API-Anfrage fehlgeschlagen", "pfad", r.URL.Path, "fehler", err)
	}
	writeJSON(r.w, statusOf(known.Code), map[string]apiError{"error": {known.Code, known.Message, known.Field, known.CaseNumber}})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	// The status line is already sent, so an encoding error cannot be reported.
	_ = json.NewEncoder(w).Encode(value)
}

// guard decides whether the caller may use the API at all. There is no login,
// so the address of the connection is what counts. Headers such as
// X-Forwarded-For are ignored, because every caller can invent them.
func (r *apiRequest) guard() error {
	var values settings.Values
	loadErr := r.server.Tickets.Store.View(r.Context(), func(tx *store.Tx) (err error) {
		values, err = settings.Load(tx)
		return err
	})
	if loadErr != nil {
		slog.Error("Einstellungen der API nicht lesbar", "fehler", loadErr)
		values = settings.Values{settings.APIEnabled: "true"} // only the server itself
	}
	own := ownAddresses()
	if !callerAllowed(r.RemoteAddr, own, values.AllowedNetworks()) {
		return apiProblem(tickets.Forbidden, "Von dieser Adresse sind keine API-Aufrufe erlaubt. Die Administration kann weitere Adressen freigeben.")
	}
	if !hostAllowed(r.Host, own, values.Lines(settings.APIHosts)) {
		return apiProblem(tickets.Forbidden, "Der Hostname der Anfrage ist nicht erlaubt. Die Administration kann weitere Hostnamen freigeben.")
	}
	if loadErr != nil {
		return apiProblem(codeUnavailable, "Die Datenbank ist nicht erreichbar")
	}
	if !values.Bool(settings.APIEnabled) {
		return apiProblem(codeDisabled, "Die API ist ausgeschaltet")
	}
	if r.Method != http.MethodPost {
		return nil
	}
	// A web page can send a form or plain text to another server, but not JSON.
	kind, parameters, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	charset := parameters["charset"]
	if err != nil || kind != "application/json" || charset != "" && !strings.EqualFold(charset, "utf-8") {
		return apiProblem(codeMediaType, "Bitte den Content-Type «application/json; charset=utf-8» verwenden")
	}
	return nil
}

// ownAddresses returns the addresses of this computer. A script on the server
// that uses the computer name arrives with one of them.
func ownAddresses() (addresses []netip.Addr) {
	found, err := net.InterfaceAddrs()
	if err != nil {
		slog.Warn("Eigene Adressen nicht lesbar", "fehler", err)
	}
	for _, address := range found {
		if prefix, err := netip.ParsePrefix(address.String()); err == nil {
			addresses = append(addresses, prefix.Addr().Unmap())
		}
	}
	return addresses
}

func callerAllowed(remote string, own []netip.Addr, networks []netip.Prefix) bool {
	parsed, err := netip.ParseAddrPort(remote)
	if err != nil {
		return false
	}
	address := parsed.Addr().Unmap().WithZone("")
	return address.IsLoopback() || slices.Contains(own, address) ||
		slices.ContainsFunc(networks, func(network netip.Prefix) bool { return network.Contains(address) })
}

// hostAllowed stops web pages that point their own name at this server (DNS
// rebinding): such a request still carries the foreign name.
func hostAllowed(host string, own []netip.Addr, names []string) bool {
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	host = strings.TrimSuffix(strings.Trim(host, "[]"), ".")
	if address, err := netip.ParseAddr(host); err == nil {
		return address.IsLoopback() || slices.Contains(own, address.Unmap())
	}
	if computer, err := os.Hostname(); err == nil {
		names = append(names, computer)
	}
	return slices.ContainsFunc(append(names, "localhost"), func(name string) bool { return strings.EqualFold(name, host) })
}

// body reads the JSON object of a POST request.
func (r *apiRequest) body() (map[string]any, error) {
	content, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, apiProblem(codeBadRequest, "Der Inhalt ist zu gross oder unvollständig")
	}
	if !utf8.Valid(content) {
		return nil, apiProblem(codeBadRequest, "Der Inhalt ist nicht UTF-8-kodiert. In PowerShell hilft -ContentType 'application/json; charset=utf-8'.")
	}
	decoder := json.NewDecoder(strings.NewReader(string(content)))
	decoder.UseNumber()
	var object map[string]any
	if err := decoder.Decode(&object); err != nil || object == nil {
		return nil, apiProblem(codeBadRequest, "Der Inhalt ist kein gültiges JSON-Objekt")
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, apiProblem(codeBadRequest, "Nach dem JSON-Objekt folgt weiterer Inhalt")
	}
	return object, nil
}

// texts converts the values to the form that web forms send.
func texts(object map[string]any) (map[string]string, error) {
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
			return nil, &tickets.Error{Code: tickets.Invalid, Field: name, Message: "Das Feld «" + name + "» muss ein Text, eine Zahl oder true/false sein"}
		}
	}
	return values, nil
}

// takeActor removes the optional name of the caller from the input.
func takeActor(object map[string]any) (tickets.Actor, error) {
	value, given := object["actor"]
	delete(object, "actor")
	name, isText := value.(string)
	name = strings.TrimSpace(name)
	if given && value != nil && !isText || utf8.RuneCountInString(name) > 80 || strings.ContainsFunc(name, unicode.IsControl) {
		return tickets.Actor{}, &tickets.Error{Code: tickets.Invalid, Field: "actor", Message: "actor: Bitte einen Namen mit höchstens 80 Zeichen angeben"}
	}
	return tickets.ViaAPI(name), nil
}

func (r *apiRequest) base() string {
	if r.TLS != nil {
		return "https://" + r.Host
	}
	return "http://" + r.Host
}

// The API has its own names for states, so that German texts in the interface
// can change without breaking scripts.
var (
	caseTypes = map[string]model.CaseType{"onboarding": model.Onboarding, "offboarding": model.Offboarding}
	states    = map[string]model.TicketStatus{"open": model.TicketOpen, "in_progress": model.TicketInProgress,
		"done": model.TicketDone, "failed": model.TicketFailed, "cancelled": model.TicketCancelled}
	stepStates = map[string]process.State{"done": process.StateDone, "active": process.StateActive,
		"planned": process.StatePlanned, "skipped": process.StateSkipped}
)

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

// list makes sure that an empty list is [] and not null.
func list[From, To any](items []From, convert func(From) To) []To {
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

func (r *apiRequest) start(service func(tickets.Actor, map[string]string) (tickets.Started, error)) error {
	object, err := r.body()
	if err != nil {
		return err
	}
	actor, err := takeActor(object)
	if err != nil {
		return err
	}
	values, err := texts(object)
	if err != nil {
		return err
	}
	started, err := service(actor, values)
	if err != nil {
		return err
	}
	writeJSON(r.w, http.StatusCreated, startedJSON{started.CaseNumber, started.PersonnelNo, started.Status,
		r.base() + "/vorgaenge/" + started.CaseNumber, list(started.Warnings, same)})
	return nil
}

func (r *apiRequest) startOnboarding() error {
	return r.start(func(actor tickets.Actor, values map[string]string) (tickets.Started, error) {
		return r.server.Tickets.StartOnboarding(r.Context(), actor, values)
	})
}

func (r *apiRequest) startOffboarding() error {
	return r.start(func(actor tickets.Actor, values map[string]string) (tickets.Started, error) {
		return r.server.Tickets.StartOffboarding(r.Context(), actor, values)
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
	Element string `json:"element"`
	Name    string `json:"name"`
	State   string `json:"state"`
}

type timerJSON struct {
	Element string     `json:"element"`
	Name    string     `json:"name"`
	DueAt   *time.Time `json:"dueAt"`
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

type caseDetailJSON struct {
	caseJSON
	Details []tickets.Detail `json:"details"`
	Tickets []ticketJSON     `json:"tickets"`
	Steps   []stepJSON       `json:"steps"`
	Timers  []timerJSON      `json:"timers"`
	History []historyJSON    `json:"history"`
	Audit   *auditJSON       `json:"audit"`
}

func (r *apiRequest) caseRow(row tickets.CaseRow) caseJSON {
	return caseJSON{row.Number, nameOf(caseTypes, row.Type), row.Status, row.Employee, moment(row.CreatedAt), row.IBANFlag,
		r.base() + "/vorgaenge/" + row.Number}
}

func (r *apiRequest) listCases() error {
	query := r.URL.Query()
	caseType, known := caseTypes[query.Get("type")]
	if query.Get("type") != "" && !known {
		return &tickets.Error{Code: tickets.Invalid, Field: "type", Message: "type: Möglich sind " + names(caseTypes)}
	}
	status := model.CaseStatus(query.Get("status"))
	if !slices.Contains([]model.CaseStatus{"", model.CaseRunning, model.CaseDone, model.CaseCancelled}, status) {
		return &tickets.Error{Code: tickets.Invalid, Field: "status", Message: "status: Möglich sind running, done und cancelled"}
	}
	rows, err := r.server.Tickets.Cases(r.Context(), tickets.ViaAPI(""), "", string(caseType), string(status))
	if err != nil {
		return err
	}
	writeJSON(r.w, http.StatusOK, map[string]any{"cases": list(rows, r.caseRow)})
	return nil
}

func (r *apiRequest) showCase() error {
	view, err := r.server.Tickets.Case(r.Context(), tickets.ViaAPI(""), r.PathValue("caseNumber"))
	if err != nil {
		return err
	}
	result := caseDetailJSON{caseJSON: r.caseRow(view.CaseRow), Details: list(view.Details, same), Tickets: list(view.Tickets, r.ticketRow),
		Steps: list(view.Steps, func(s process.Step) stepJSON { return stepJSON{s.ID, s.Name, nameOf(stepStates, s.State)} }),
		Timers: list(view.Timers, func(t tickets.TimerRow) timerJSON {
			return timerJSON{t.Element, t.Name, moment(t.DueAt)}
		}),
		History: list(view.History, func(e model.LogEntry) historyJSON {
			return historyJSON{moment(e.At), e.Actor, e.Element, e.Text}
		})}
	if a := view.Audit; a != nil {
		result.Audit = &auditJSON{a.Login, a.Simulated, moment(a.DisabledAt), moment(a.ReadBackAt), a.Enabled,
			list(a.RemovedGroups, same), list(a.GroupsAfter, same), moment(a.CompletedAt)}
	}
	writeJSON(r.w, http.StatusOK, result)
	return nil
}

// Tickets

type ticketJSON struct {
	TicketNumber string     `json:"ticketNumber"`
	CaseNumber   string     `json:"caseNumber"`
	Employee     string     `json:"employee"`
	Element      string     `json:"element"`
	Title        string     `json:"title"`
	Lane         model.Role `json:"lane"`
	Status       string     `json:"status"`
	Assignee     string     `json:"assignee,omitempty"`
	CreatedAt    *time.Time `json:"createdAt"`
	DueAt        *time.Time `json:"dueAt"`
	Overdue      bool       `json:"overdue"`
	CompletedAt  *time.Time `json:"completedAt"`
	CompletedBy  string     `json:"completedBy,omitempty"`
	Error        string     `json:"error,omitempty"`
	URL          string     `json:"url"`
}

type commentJSON struct {
	Author    string     `json:"author"`
	Text      string     `json:"text"`
	CreatedAt *time.Time `json:"createdAt"`
}

type ticketDetailJSON struct {
	ticketJSON
	Instruction string           `json:"instruction"`
	Details     []tickets.Detail `json:"details"`
	Fields      []tickets.Field  `json:"fields"`
	Comments    []commentJSON    `json:"comments"`
	CanComplete bool             `json:"canComplete"`
	// The password itself is only shown in the web interface.
	InitialPasswordWaiting bool `json:"initialPasswordWaiting"`
}

func (r *apiRequest) ticketRow(row tickets.TicketRow) ticketJSON {
	return ticketJSON{TicketNumber: row.Number, CaseNumber: row.CaseNumber, Employee: row.Employee, Element: row.Element, Title: row.Title,
		Lane: row.Role, Status: nameOf(states, row.Status), Assignee: row.Assignee, CreatedAt: moment(row.CreatedAt), DueAt: moment(row.DueAt),
		Overdue: row.Overdue, CompletedAt: moment(row.CompletedAt), CompletedBy: row.CompletedBy, Error: row.Error,
		URL: r.base() + "/tickets/" + row.Number}
}

func (r *apiRequest) listTickets() error {
	query := r.URL.Query()
	filter := tickets.TicketFilter{Case: query.Get("case"), Lane: query.Get("lane")}
	switch name := query.Get("status"); name {
	case "": // all work that is not finished
	case "all":
		filter.Status = tickets.AllStatuses
	default:
		status, known := states[name]
		if !known {
			return &tickets.Error{Code: tickets.Invalid, Field: "status", Message: "status: Möglich sind all, " + names(states)}
		}
		filter.Status = string(status)
	}
	rows, err := r.server.Tickets.Tickets(r.Context(), tickets.ViaAPI(""), filter)
	if err != nil {
		return err
	}
	writeJSON(r.w, http.StatusOK, map[string]any{"tickets": list(rows, r.ticketRow)})
	return nil
}

func (r *apiRequest) showTicket() error {
	view, err := r.server.Tickets.Ticket(r.Context(), tickets.ViaAPI(""), r.PathValue("ticketNumber"))
	if err != nil {
		return err
	}
	row := view.TicketRow
	writeJSON(r.w, http.StatusOK, ticketDetailJSON{ticketJSON: r.ticketRow(row), Instruction: view.Instruction,
		Details: list(view.Details, same), Fields: list(view.Fields, same),
		Comments: list(view.Comments, func(c model.Comment) commentJSON {
			return commentJSON{c.Author, c.Text, moment(c.CreatedAt)}
		}),
		CanComplete: view.CanComplete || view.CanRetry, InitialPasswordWaiting: view.HasPassword})
	return nil
}

// completeTicket expects {"actor": "…", "fields": {…}}.
func (r *apiRequest) completeTicket() error {
	object, err := r.body()
	if err != nil {
		return err
	}
	actor, err := takeActor(object)
	if err != nil {
		return err
	}
	fields, isObject := object["fields"].(map[string]any)
	if object["fields"] != nil && !isObject {
		return &tickets.Error{Code: tickets.Invalid, Field: "fields", Message: "fields: Bitte ein Objekt mit den Feldern des Tickets angeben"}
	}
	delete(object, "fields")
	for name := range object {
		return &tickets.Error{Code: tickets.Invalid, Field: name, Message: "«" + name + "» ist hier nicht bekannt. Die Felder des Tickets gehören in «fields»."}
	}
	values, err := texts(fields)
	if err != nil {
		return err
	}
	number := r.PathValue("ticketNumber")
	if err := r.server.Tickets.Complete(r.Context(), actor, number, values); err != nil {
		return err
	}
	return r.showTicket()
}

func (r *apiRequest) commentTicket() error {
	object, err := r.body()
	if err != nil {
		return err
	}
	actor, err := takeActor(object)
	if err != nil {
		return err
	}
	text, _ := object["text"].(string)
	if err := r.server.Tickets.Comment(r.Context(), actor, r.PathValue("ticketNumber"), text); err != nil {
		return err
	}
	return r.showTicket()
}

// Other

type roleProfileJSON struct {
	Name             string   `json:"name"`
	Groups           []string `json:"groups"`
	Software         []string `json:"software"`
	Floors           []string `json:"floors"`
	Workshop         bool     `json:"workshop"`
	ChargingStation  bool     `json:"chargingStation"`
	HighVoltage      bool     `json:"highVoltage"`
	RequiresTraining bool     `json:"requiresTraining"`
}

func (r *apiRequest) listRoleProfiles() error {
	profiles, err := r.server.Tickets.RoleProfiles(r.Context())
	if err != nil {
		return err
	}
	writeJSON(r.w, http.StatusOK, map[string]any{"roleProfiles": list(profiles, func(p model.RoleProfile) roleProfileJSON {
		return roleProfileJSON{p.Name, list(p.Groups, same), list(p.Software, same), list(p.Floors, same),
			p.Workshop, p.ChargingStation, p.HighVoltage, p.NeedsTraining()}
	})})
	return nil
}

// directoryState remembers the last check, so that a monitoring tool cannot
// lock the service account by calling health every second.
type directoryState struct {
	mu      sync.Mutex
	checked time.Time
	state   string
}

const directoryCheckInterval = time.Minute

func (r *apiRequest) health() error {
	writeJSON(r.w, http.StatusOK, map[string]string{"status": "ok", "version": version.Version, "storage": "ok",
		"directory": r.server.directory.check(r)})
	return nil
}

func (d *directoryState) check(r *apiRequest) string {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := r.server.Tickets.Now()
	directory, err := r.server.Tickets.Directory(r.Context())
	if err == nil && directory.Simulated() {
		return "simulated"
	}
	if err == nil && d.state != "" && now.Sub(d.checked) < directoryCheckInterval {
		return d.state
	}
	if err == nil {
		err = directory.Check(r.Context())
	}
	d.checked, d.state = now, "ok"
	if err != nil {
		slog.Warn("Active Directory nicht verfügbar", "fehler", err)
		d.state = "error"
	}
	return d.state
}
