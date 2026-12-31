package metrics

import (
	"context"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
)

func describe(name, help string, labels ...string) *prometheus.Desc {
	return prometheus.NewDesc("surrwerk_"+name, help, labels, nil)
}

var (
	openTickets    = describe("tickets_open", "Tickets that are not closed.", "lane", "status")
	overdueTickets = describe("tickets_overdue", "Tickets that are not closed and past their due date.", "lane")
	failedSteps    = describe("failed_steps", "Automatic steps that failed and wait for IT.")
	caseCount      = describe("cases", "Cases.", "type", "status")
	waitingTimers  = describe("timers_waiting", "Steps that wait for a point in time.")
	caseDuration   = describe("case_duration_seconds", "Time from the start to the end of completed cases.", "type")
	ticketDuration = describe("ticket_duration_seconds", "Time from the creation to the completion of tickets.", "lane")
	lastSync       = describe("ad_last_sync_timestamp_seconds", "Time of the last complete synchronisation with Active Directory. Missing until the first one.")
	databaseUp     = describe("database_up", "1 if the database answered this request.")
)

var (
	caseTypes = map[model.CaseType]string{model.Onboarding: "onboarding", model.Offboarding: "offboarding"}
	lanes     = []model.Role{model.RoleHR, model.RoleSupervisor, model.RoleIT, model.RoleFacility, model.RoleFinance, model.RoleDevelopment, model.RoleIntroducer}
	unclosed  = []model.TicketStatus{model.TicketOpen, model.TicketInProgress, model.TicketFailed}
)

// collector reads the state of the process whenever Prometheus asks, so it is
// also right after a restart.
type collector struct{ *Metrics }

// Describe implements prometheus.Collector.
func (c collector) Describe(ch chan<- *prometheus.Desc) {
	for _, desc := range []*prometheus.Desc{openTickets, overdueTickets, failedSteps, caseCount, waitingTimers, caseDuration, ticketDuration, lastSync, databaseUp} {
		ch <- desc
	}
}

// durations collects the values of one histogram.
type durations struct {
	count   uint64
	sum     float64
	buckets map[float64]uint64
}

func newDurations() *durations {
	d := &durations{buckets: map[float64]uint64{}}
	for _, limit := range longTimes {
		d.buckets[limit] = 0
	}
	return d
}

func (d *durations) add(from, to time.Time) {
	seconds := to.Sub(from).Seconds()
	d.count++
	d.sum += seconds
	for _, limit := range longTimes {
		if seconds <= limit {
			d.buckets[limit]++
		}
	}
}

// Collect implements prometheus.Collector.
func (c collector) Collect(ch chan<- prometheus.Metric) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	gauge := func(desc *prometheus.Desc, value float64, labels ...string) {
		ch <- prometheus.MustNewConstMetric(desc, prometheus.GaugeValue, value, labels...)
	}
	if at := c.synced.Load(); at != 0 {
		gauge(lastSync, float64(at))
	}
	var cases []model.Case
	var tickets []model.Ticket
	var timers []model.Timer
	err := c.store.View(ctx, func(tx *store.Tx) (err error) {
		if cases, err = tx.Cases.Find(nil); err != nil {
			return err
		}
		if tickets, err = tx.Tickets.Find(nil); err != nil {
			return err
		}
		timers, err = tx.Timers.Find(store.Eq{"status": model.TimerWaiting})
		return err
	})
	if err != nil { // the other metrics are still useful, and this one says why these are missing
		gauge(databaseUp, 0)
		return
	}
	gauge(databaseUp, 1)
	gauge(waitingTimers, float64(len(timers)))

	for caseType, name := range caseTypes {
		count, times := map[model.CaseStatus]int{}, newDurations()
		for _, row := range cases {
			if row.Type != caseType {
				continue
			}
			count[row.Status]++
			if row.Status == model.CaseDone {
				times.add(row.CreatedAt, row.ClosedAt)
			}
		}
		for _, status := range []model.CaseStatus{model.CaseRunning, model.CaseDone, model.CaseCancelled} {
			gauge(caseCount, float64(count[status]), name, string(status))
		}
		ch <- prometheus.MustNewConstHistogram(caseDuration, times.count, times.sum, times.buckets, name)
	}

	now, failed := c.now(), 0
	for _, lane := range lanes {
		count, overdue, times := map[model.TicketStatus]int{}, 0, newDurations()
		for _, ticket := range tickets {
			if ticket.Role != lane {
				continue
			}
			count[ticket.Status]++
			if !ticket.Status.Closed() && !ticket.DueAt.IsZero() && ticket.DueAt.Before(now) {
				overdue++
			}
			if ticket.Status == model.TicketDone {
				times.add(ticket.CreatedAt, ticket.CompletedAt)
			}
		}
		for _, status := range unclosed {
			gauge(openTickets, float64(count[status]), string(lane), string(status))
		}
		failed += count[model.TicketFailed]
		gauge(overdueTickets, float64(overdue), string(lane))
		ch <- prometheus.MustNewConstHistogram(ticketDuration, times.count, times.sum, times.buckets, string(lane))
	}
	gauge(failedSteps, float64(failed))
}
