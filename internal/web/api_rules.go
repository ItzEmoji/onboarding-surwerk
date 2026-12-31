package web

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/admin"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/settings"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/tickets"
)

// Lists

// maxPage is the size of a page if the caller does not ask for fewer entries.
const maxPage = 500

// listOf says what a caller can do with a list besides reading its pages.
type listOf struct {
	name    string   // of the array in the answer
	sort    []string // fields; the first one in the documentation is the usual order
	filters []string // fields that must have exactly the given value
}

// writeList answers with one page. Every list has the same parameters: page,
// pageSize, sort and search. The search looks only at what the answer shows,
// so it cannot reveal anything hidden.
func writeList[T any](r *apiRequest, list listOf, items []T) error {
	type row struct {
		text   json.RawMessage
		fields map[string]any
	}
	query := r.URL.Query()
	number := func(name string, otherwise, most int) (int, error) {
		text := query.Get(name)
		if text == "" {
			return otherwise, nil
		}
		value, err := strconv.Atoi(text)
		if err != nil || value < 1 || value > most {
			return 0, &tickets.Error{Code: tickets.Invalid, Field: name, Message: texts.NumberRange.With(name, most)}
		}
		return value, nil
	}
	page, err := number("page", 1, 1_000_000)
	if err != nil {
		return err
	}
	size, err := number("pageSize", maxPage, maxPage)
	if err != nil {
		return err
	}
	field, descending := strings.CutPrefix(query.Get("sort"), "-")
	if field != "" && !slices.Contains(list.sort, field) {
		return &tickets.Error{Code: tickets.Invalid, Field: "sort", Message: texts.APISortFields.With(strings.Join(list.sort, ", "))}
	}
	search := strings.ToLower(strings.TrimSpace(query.Get("search")))
	rows := []row{}
	for _, item := range items {
		text, err := json.Marshal(item)
		if err != nil {
			return err
		}
		found := row{text: text}
		if err := json.Unmarshal(text, &found.fields); err != nil {
			return err
		}
		fits := search == "" || contains(found.fields, search)
		for _, filter := range list.filters {
			if want := query.Get(filter); want != "" && !hasValue(found.fields[filter], want) {
				fits = false
			}
		}
		if fits {
			rows = append(rows, found)
		}
	}
	if field != "" {
		slices.SortStableFunc(rows, func(a, b row) int {
			order := compareValues(a.fields[field], b.fields[field])
			if descending {
				return -order
			}
			return order
		})
	}
	total := len(rows)
	rows = rows[min(total, (page-1)*size):min(total, page*size)]
	writeJSON(r.w, http.StatusOK, map[string]any{"page": page, "pageSize": size, "total": total,
		list.name: listJSON(rows, func(found row) json.RawMessage { return found.text })})
	return nil
}

func hasValue(value any, want string) bool {
	switch value := value.(type) {
	case string:
		return strings.EqualFold(value, want)
	case bool:
		return strconv.FormatBool(value) == want
	case float64:
		return strconv.FormatFloat(value, 'f', -1, 64) == want
	case []any:
		return slices.ContainsFunc(value, func(entry any) bool { return hasValue(entry, want) })
	}
	return false
}

func contains(value any, search string) bool {
	switch value := value.(type) {
	case string:
		return strings.Contains(strings.ToLower(value), search)
	case []any:
		return slices.ContainsFunc(value, func(entry any) bool { return contains(entry, search) })
	case map[string]any:
		return slices.ContainsFunc(slices.Collect(maps.Values(value)), func(entry any) bool { return contains(entry, search) })
	}
	return false
}

// compareValues sorts missing values first.
func compareValues(a, b any) int {
	switch a := a.(type) {
	case string:
		if b, ok := b.(string); ok {
			return cmp.Compare(strings.ToLower(a), strings.ToLower(b))
		}
	case float64:
		if b, ok := b.(float64); ok {
			return cmp.Compare(a, b)
		}
	case bool:
		if b, ok := b.(bool); ok {
			return cmp.Compare(strconv.FormatBool(a), strconv.FormatBool(b))
		}
	}
	switch {
	case a == nil && b != nil:
		return -1
	case a != nil && b == nil:
		return 1
	}
	return 0
}

// Simultaneous changes

func (r *apiRequest) setVersion(version string) { r.w.Header().Set("ETag", `"`+version+`"`) }

// version is what the caller has seen before the change. Without it, nobody
// would notice that the change of somebody else gets lost.
func (r *apiRequest) version() (string, error) {
	text := strings.TrimSpace(r.Header.Get("If-Match"))
	if text == "" {
		return "", apiProblem(codeNeedsVersion, texts.APIIfMatch)
	}
	if text == admin.AnyVersion {
		return text, nil
	}
	return strings.Trim(strings.TrimPrefix(text, "W/"), `"`), nil
}

// Limits

// limiter counts the requests of every token in the current minute.
type limiter struct {
	mu     sync.Mutex
	now    func() time.Time
	minute time.Time
	counts map[int64]int
}

// allow counts a request. If it is one too many, it returns the time to wait.
func (l *limiter) allow(token int64, limit int) (wait time.Duration, ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if minute := now.Truncate(time.Minute); !minute.Equal(l.minute) {
		l.minute, l.counts = minute, map[int64]int{}
	}
	l.counts[token]++
	return l.minute.Add(time.Minute).Sub(now), l.counts[token] <= limit
}

func (r *apiRequest) checkLimit(values settings.Values) error {
	limit := values.Int(settings.APILimit)
	if own := r.token.Restrictions.PerMinute; own > 0 {
		limit = min(limit, own)
	}
	wait, ok := r.server.limiter.allow(r.token.ID, limit)
	if ok {
		return nil
	}
	r.w.Header().Set("Retry-After", strconv.Itoa(int(wait/time.Second)+1))
	return apiProblem(codeTooMany, texts.APITooMany.With(limit))
}

// Repeated requests

// keepAnswers is how long a repeated request gets the first answer again.
const keepAnswers = 24 * time.Hour

// answerWriter keeps an answer, so that it can be stored before it is sent.
type answerWriter struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (w *answerWriter) Header() http.Header { return w.header }

func (w *answerWriter) WriteHeader(status int) { w.status = cmp.Or(w.status, status) }

func (w *answerWriter) Write(content []byte) (int, error) {
	w.WriteHeader(http.StatusOK)
	return w.body.Write(content)
}

func digest(parts ...string) string {
	hash := sha256.New()
	for _, part := range parts {
		_, _ = io.WriteString(hash, strconv.Itoa(len(part))+":"+part) // a hash accepts everything
	}
	return hex.EncodeToString(hash.Sum(nil))
}

// once runs the handler for the first request with an Idempotency-Key. The same
// request with the same key gets the stored answer. A failed request does not
// count, so the caller can correct it and use the key again.
func (r *apiRequest) once(handler func(*apiRequest) error) error {
	key := r.Header.Get("Idempotency-Key")
	if key == "" {
		return handler(r)
	}
	if len(key) > 200 {
		return apiProblem(codeBadRequest, texts.APIKeyTooLong)
	}
	content, err := io.ReadAll(r.Body)
	if err != nil {
		return apiProblem(codeBadRequest, texts.APITooLarge)
	}
	r.Body = io.NopCloser(bytes.NewReader(content))
	row := model.StoredAnswer{Name: digest(strconv.FormatInt(r.token.ID, 10), key),
		Request: digest(r.Method, r.URL.RequestURI(), string(content)), CreatedAt: r.server.Tickets.Now()}
	data := r.server.Tickets.Store
	err = data.Update(r.Context(), func(tx *store.Tx) error {
		row.ID = 0
		old, err := tx.Answers.Find(nil)
		if err != nil {
			return err
		}
		for _, answer := range old {
			if row.CreatedAt.Sub(answer.CreatedAt) >= keepAnswers {
				if err := tx.Answers.Delete(answer.ID); err != nil {
					return err
				}
			}
		}
		return tx.Answers.Insert(&row)
	})
	if errors.Is(err, store.ErrConflict) {
		return r.repeat(row)
	}
	if err != nil {
		return err
	}
	// Whatever happens, the key must not stay reserved: a lost connection ends
	// the context of the request, but not the clean-up.
	background := context.WithoutCancel(r.Context())
	stored := false
	defer func() {
		if !stored {
			_ = data.Update(background, func(tx *store.Tx) error { return tx.Answers.Delete(row.ID) })
		}
	}()
	target := r.w
	kept := &answerWriter{header: target.Header()}
	r.w = kept
	err = handler(r)
	r.w = target
	if err != nil {
		return err
	}
	row.Status, row.Answer = cmp.Or(kept.status, http.StatusOK), r.server.Admin.Secrets.Encrypt(kept.body.String())
	if err := data.Update(background, func(tx *store.Tx) error { return tx.Answers.Update(row) }); err != nil {
		return err
	}
	stored = true
	target.WriteHeader(row.Status)
	_, _ = target.Write(kept.body.Bytes()) // the caller may have closed the connection
	return nil
}

func (r *apiRequest) repeat(asked model.StoredAnswer) error {
	var first model.StoredAnswer
	err := r.server.Tickets.Store.View(r.Context(), func(tx *store.Tx) (err error) {
		first, err = store.One(tx.Answers, store.Eq{"name": asked.Name})
		return err
	})
	switch {
	case errors.Is(err, store.ErrNotFound): // the first request has just failed
		return apiProblem(tickets.Conflict, texts.APIStillRunning)
	case err != nil:
		return err
	case first.Request != asked.Request:
		return apiProblem(tickets.Invalid, texts.APIKeyReused)
	case first.Status == 0:
		return apiProblem(tickets.Conflict, texts.APIStillRunning)
	}
	answer, err := r.server.Admin.Secrets.Decrypt(first.Answer)
	if err != nil {
		return err
	}
	r.w.Header().Set("Content-Type", "application/json; charset=utf-8")
	r.w.Header().Set("Idempotency-Replayed", "true")
	r.w.WriteHeader(first.Status)
	_, _ = io.WriteString(r.w, answer) // the caller may have closed the connection
	return nil
}
