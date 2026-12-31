package web

import (
	"net/http"
	"strings"

	"github.com/ItzEmoji/onboarding-surwerk/internal/admin"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

// pendingConfig is a change of the configuration file that waits for a yes.
// It stays on the server, because it can contain a password.
type pendingConfig struct {
	section string
	change  admin.ConfigChange
}

type reviewData struct {
	Path, Section string
	Diff          []diffLine
}

// diffLine is one coloured line of a difference.
type diffLine struct{ Class, Text string }

func diffLines(diff string) (lines []diffLine) {
	for _, text := range strings.Split(strings.TrimSuffix(diff, "\n"), "\n") {
		class := ""
		switch {
		case strings.HasPrefix(text, "+++ "), strings.HasPrefix(text, "--- "):
			class = "file"
		case strings.HasPrefix(text, "@@"):
			class = "place"
		case strings.HasPrefix(text, "+"):
			class = "added"
		case strings.HasPrefix(text, "-"):
			class = "removed"
		}
		lines = append(lines, diffLine{class, text})
	}
	return lines
}

// reviewConfig shows the difference. applyConfig saves it.
func (r *request) reviewConfig(section string, change admin.ConfigChange) error {
	if change.Plan.Diff == "" {
		return r.redirect("/admin/"+section, texts.ConfigUnchanged.In(r.lang()))
	}
	r.server.sessions.setPending(r.session, &pendingConfig{section, change})
	return r.renderAdmin(http.StatusOK, "review", section, "", reviewData{r.server.Admin.File.Path, section, diffLines(change.Plan.Diff)})
}

func (r *request) applyConfig() error {
	pending := r.server.sessions.takePending(r.session)
	if pending == nil {
		return r.redirect("/admin/database", texts.ConfigNothingPending.In(r.lang()))
	}
	target := "/admin/" + pending.section
	saved, err := r.server.Admin.ApplyConfig(r.Context(), r.user, pending.change)
	if problem, ok := correctable(err); ok {
		return r.redirect(target, problem.Message.In(r.lang()))
	}
	if err != nil {
		return err
	}
	message := saved.In(r.lang())
	if pending.change.Restart {
		message += " " + texts.RestartNeeded.In(r.lang())
	}
	return r.redirect(target, message)
}

func (r *request) passwordRules() error {
	fields, err := r.server.Admin.PasswordForm(r.lang())
	if err != nil {
		return err
	}
	return r.renderAdmin(http.StatusOK, "passwords", "passwords", texts.PasswordRulesHelp, form{Fields: fields})
}

func (r *request) planPasswordRules() error {
	values, err := r.values()
	if err != nil {
		return err
	}
	change, err := r.server.Admin.PlanPasswordRules(r.user, values)
	if problem, ok := correctable(err); ok {
		fields, err := r.server.Admin.PasswordForm(r.lang())
		if err != nil {
			return err
		}
		return r.renderAdmin(http.StatusUnprocessableEntity, "passwords", "passwords", texts.PasswordRulesHelp, r.fill(fields, problem))
	}
	if err != nil {
		return err
	}
	return r.reviewConfig("passwords", change)
}
