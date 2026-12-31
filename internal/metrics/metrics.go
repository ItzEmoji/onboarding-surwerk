// Package metrics counts what the program does, for Prometheus. No metric
// contains names, numbers of cases or other personal data, and every label has
// only a few fixed values.
package metrics

import (
	"context"
	"errors"
	"net/http"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/ItzEmoji/onboarding-surwerk/internal/directory"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/version"
)

const day = 24 * 60 * 60

// longTimes are the limits for the duration of cases and tickets, in seconds.
var longTimes = []float64{day / 24, day / 4, day, 2 * day, 5 * day, 10 * day, 20 * day, 40 * day, 80 * day}

// Metrics belongs to one running program. The zero value does not work.
type Metrics struct {
	store    store.Store
	now      func() time.Time
	registry *prometheus.Registry
	synced   atomic.Int64 // Unix time, 0 if there was no synchronisation yet

	requests        *prometheus.HistogramVec
	answers         *prometheus.CounterVec
	directoryErrors *prometheus.CounterVec
	databaseErrors  prometheus.Counter
	signIns         *prometheus.CounterVec
}

// New returns the metrics of a program with this storage.
func New(data store.Store, now func() time.Time) *Metrics {
	m := &Metrics{now: now, registry: prometheus.NewRegistry(),
		requests: prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: "surrwerk_http_request_duration_seconds",
			Help: "Duration of HTTP requests.", Buckets: []float64{.005, .025, .1, .5, 1, 5, 20}}, []string{"area", "method"}),
		answers: prometheus.NewCounterVec(prometheus.CounterOpts{Name: "surrwerk_http_requests_total",
			Help: "HTTP requests by status."}, []string{"area", "method", "status"}),
		directoryErrors: prometheus.NewCounterVec(prometheus.CounterOpts{Name: "surrwerk_ldap_errors_total",
			Help: "Failed calls of Active Directory. A wrong password is not an error."}, []string{"operation"}),
		databaseErrors: prometheus.NewCounter(prometheus.CounterOpts{Name: "surrwerk_database_errors_total",
			Help: "Transactions that the database could not carry out."}),
		signIns: prometheus.NewCounterVec(prometheus.CounterOpts{Name: "surrwerk_sign_ins_total",
			Help: "Attempts to sign in."}, []string{"type", "result"}),
	}
	m.store = m.Store(data)
	// Series that exist from the start make it possible to notice the first error.
	for _, operation := range operations {
		m.directoryErrors.WithLabelValues(operation)
	}
	for _, accountType := range accountTypes {
		m.signIns.WithLabelValues(string(accountType), "success")
		m.signIns.WithLabelValues(string(accountType), "failure")
	}
	build := prometheus.NewGauge(prometheus.GaugeOpts{Name: "surrwerk_build_info", Help: "Always 1. The labels describe the program.",
		ConstLabels: prometheus.Labels{"version": version.Version, "goversion": runtime.Version()}})
	build.Set(1)
	m.registry.MustRegister(m.requests, m.answers, m.directoryErrors, m.databaseErrors, m.signIns, build, collector{m},
		collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	return m
}

// Handler answers with all metrics. It does not check who asks.
func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{})
}

// HTTP

var methods = []string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD"}

// Requests counts the requests that the handler answers.
func (m *Metrics) Requests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start, answer := time.Now(), &recorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(answer, r)
		// Anybody can send any method and address, so neither may become a label.
		method := "other"
		if slices.Contains(methods, r.Method) {
			method = r.Method
		}
		m.requests.WithLabelValues(area(r.URL.Path), method).Observe(time.Since(start).Seconds())
		m.answers.WithLabelValues(area(r.URL.Path), method, strconv.Itoa(answer.status)).Inc()
	})
}

func area(path string) string {
	for prefix, name := range map[string]string{"/api/": "api", "/scim/": "scim", "/static/": "static", "/metrics": "metrics", "/healthz": "health"} {
		if strings.HasPrefix(path, prefix) {
			return name
		}
	}
	return "page"
}

type recorder struct {
	http.ResponseWriter
	status int
}

func (r *recorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

// Unwrap lets http.ResponseController find the original writer.
func (r *recorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

// Sign-ins

var accountTypes = []model.AccountType{model.AccountLocal, model.AccountDomain, model.AccountSSO}

// SignIn counts an attempt to sign in.
func (m *Metrics) SignIn(accountType model.AccountType, success bool) {
	if !slices.Contains(accountTypes, accountType) { // the form of the browser decides, so it can be anything
		return
	}
	result := "failure"
	if success {
		result = "success"
	}
	m.signIns.WithLabelValues(string(accountType), result).Inc()
}

// Synced notes a complete synchronisation with Active Directory.
func (m *Metrics) Synced() { m.synced.Store(m.now().Unix()) }

// Database

type countedStore struct {
	store.Store
	errors prometheus.Counter
}

// Store counts the errors of the database.
func (m *Metrics) Store(data store.Store) store.Store { return countedStore{data, m.databaseErrors} }

func (s countedStore) count(err error) error {
	if store.IsFailure(err) {
		s.errors.Inc()
	}
	return err
}

func (s countedStore) Update(ctx context.Context, fn func(*store.Tx) error) error {
	return s.count(s.Store.Update(ctx, fn))
}

func (s countedStore) View(ctx context.Context, fn func(*store.Tx) error) error {
	return s.count(s.Store.View(ctx, fn))
}

// Directory

var operations = []string{"connect", "check", "create_account", "add_to_groups", "read_account", "disable_account", "search", "sign_in", "read_identity"}

// Directory counts the errors of Active Directory.
func (m *Metrics) Directory(open func(context.Context) (directory.Directory, error)) func(context.Context) (directory.Directory, error) {
	return func(ctx context.Context) (directory.Directory, error) {
		d, err := open(ctx)
		if err != nil {
			return nil, m.directoryError("connect", err)
		}
		return countedDirectory{d, m}, nil
	}
}

func (m *Metrics) directoryError(operation string, err error) error {
	if err != nil && !errors.Is(err, directory.ErrNotFound) && !errors.Is(err, directory.ErrWrongPassword) {
		m.directoryErrors.WithLabelValues(operation).Inc()
	}
	return err
}

type countedDirectory struct {
	directory.Directory
	metrics *Metrics
}

func (d countedDirectory) Check(ctx context.Context) error {
	return d.metrics.directoryError("check", d.Directory.Check(ctx))
}

func (d countedDirectory) CreateAccount(ctx context.Context, person directory.Person) (directory.Account, error) {
	account, err := d.Directory.CreateAccount(ctx, person)
	return account, d.metrics.directoryError("create_account", err)
}

func (d countedDirectory) AddToGroups(ctx context.Context, guid string, groups []string) error {
	return d.metrics.directoryError("add_to_groups", d.Directory.AddToGroups(ctx, guid, groups))
}

func (d countedDirectory) State(ctx context.Context, guid string) (directory.State, error) {
	state, err := d.Directory.State(ctx, guid)
	return state, d.metrics.directoryError("read_account", err)
}

func (d countedDirectory) Revoke(ctx context.Context, guid string) error {
	return d.metrics.directoryError("disable_account", d.Directory.Revoke(ctx, guid))
}

func (d countedDirectory) FindUsers(ctx context.Context, text string) ([]directory.Entry, error) {
	entries, err := d.Directory.FindUsers(ctx, text)
	return entries, d.metrics.directoryError("search", err)
}

func (d countedDirectory) FindGroups(ctx context.Context, text string) ([]directory.Entry, error) {
	entries, err := d.Directory.FindGroups(ctx, text)
	return entries, d.metrics.directoryError("search", err)
}

func (d countedDirectory) Login(ctx context.Context, login, password string) (directory.Identity, error) {
	identity, err := d.Directory.Login(ctx, login, password)
	return identity, d.metrics.directoryError("sign_in", err)
}

func (d countedDirectory) Identity(ctx context.Context, guid string) (directory.Identity, error) {
	identity, err := d.Directory.Identity(ctx, guid)
	return identity, d.metrics.directoryError("read_identity", err)
}
