package web

import (
	"net/http"
	"slices"
	"strings"

	"github.com/ItzEmoji/onboarding-surwerk/internal/accounts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/calendar"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

// tokenSummary says in plain sentences what a token can do.
type tokenSummary struct {
	Can       []string
	Where     []string
	Risks     []texts.Text
	Effective []model.Permission
}

func (r *request) summary(token model.APIToken, departments []string, effective []model.Permission) tokenSummary {
	return tokenSummary{rightSentences(token.Kind, effective, r.lang()), restrictionSentences(token, departments, r.lang()), accounts.Risks(token), effective}
}

func rightSentences(kind model.TokenKind, permissions []model.Permission, l texts.Language) (sentences []string) {
	if kind == model.SCIMToken {
		return []string{texts.TokenCanSCIM.In(l)}
	}
	var read, write, custom, sensitive []string
	for _, resource := range model.Resources {
		label := resource.Label().In(l)
		var single []string
		for _, action := range resource.Actions {
			switch {
			case !slices.Contains(permissions, action.Permission):
			case action.Level == model.LevelSensitive:
				sensitive = append(sensitive, permissionName(action.Permission).In(l))
			default:
				single = append(single, action.Permission.Label().In(l))
			}
		}
		switch resource.LevelOf(permissions, model.Permissions) {
		case model.LevelRead:
			read = append(read, label)
		case model.LevelWrite:
			write = append(write, label)
		case model.LevelCustom:
			custom = append(custom, texts.TokenCanOnly.With(label, strings.Join(single, ", ")).In(l))
		}
	}
	if len(read) > 0 {
		sentences = append(sentences, texts.TokenCanRead.With(strings.Join(read, ", ")).In(l))
	}
	if len(write) > 0 {
		sentences = append(sentences, texts.TokenCanWrite.With(strings.Join(write, ", ")).In(l))
	}
	sentences = append(sentences, custom...)
	if len(sensitive) > 0 {
		sentences = append(sentences, texts.TokenCanSensitive.With(strings.Join(sensitive, "; ")).In(l))
	}
	if len(sentences) == 0 {
		return []string{texts.TokenCanNothing.In(l)}
	}
	return sentences
}

func restrictionSentences(token model.APIToken, departments []string, l texts.Language) []string {
	end := texts.Phrase(texts.TokenWorksForEver)
	if !token.ExpiresAt.IsZero() {
		end = texts.TokenWorksUntil.With(l.Moment(token.ExpiresAt.In(calendar.Zone)))
	}
	return append(limitSentences(token, departments, l), end.In(l))
}

// limitSentences are the restrictions without the end.
func limitSentences(token model.APIToken, departments []string, l texts.Language) (sentences []string) {
	add := func(phrase texts.Phrase) { sentences = append(sentences, phrase.In(l)) }
	limits := token.Restrictions
	if limits.CaseType != "" {
		add(texts.TokenOnlyType.With(limits.CaseType.Label()))
	}
	if len(departments) > 0 {
		add(texts.TokenOnlyDepartments.With(strings.Join(departments, ", ")))
	}
	if len(limits.Lanes) > 0 {
		names := make([]string, len(limits.Lanes))
		for i, lane := range limits.Lanes {
			names[i] = lane.Label().In(l)
		}
		add(texts.TokenOnlyLanes.With(strings.Join(names, ", ")))
	}
	if limits.OnlyAssigned {
		add(texts.TokenOnlyAssigned)
	}
	if len(token.AllowedFrom) > 0 {
		add(texts.TokenOnlyFrom.With(strings.Join(token.AllowedFrom, ", ")))
	}
	if len(limits.DeniedFrom) > 0 {
		add(texts.TokenNotFrom.With(strings.Join(limits.DeniedFrom, ", ")))
	}
	if limits.PerMinute > 0 {
		add(texts.TokenOnlyRequests.With(limits.PerMinute))
	}
	if token.HRConfirmation {
		add(texts.TokenWaitsForHR)
	}
	if !token.ValidFrom.IsZero() {
		add(texts.TokenWorksFrom.With(l.Moment(token.ValidFrom.In(calendar.Zone))))
	}
	return sentences
}

// shortRights fits into a cell of the list.
func shortRights(permissions []model.Permission, l texts.Language) string {
	var parts []string
	sensitive := 0
	for _, permission := range permissions {
		if permission.Sensitive() {
			sensitive++
		}
	}
	for _, resource := range model.Resources {
		if level := resource.LevelOf(permissions, model.Permissions); level != model.LevelNone {
			parts = append(parts, texts.TokenResourceLevel.With(resource.Label(), level.Label()).In(l))
		}
	}
	if len(parts) > 3 {
		parts = append(parts[:3:3], texts.TokenMoreAreas.With(len(parts)-3).In(l))
	}
	if sensitive > 0 {
		parts = append(parts, texts.TokenSensitiveCount.With(sensitive).In(l))
	}
	return strings.Join(parts, ", ")
}

// endpointsFor lists what can be called with these permissions.
func (s *Server) endpointsFor(permissions []model.Permission) (list []endpointDoc) {
	for _, doc := range s.endpoints {
		if len(doc.Permissions) == 0 || slices.ContainsFunc(doc.Permissions, func(p model.Permission) bool { return slices.Contains(permissions, p) }) {
			list = append(list, doc)
		}
	}
	return list
}

// docsFor returns the endpoints with examples for the address of this server.
func (s *Server) docsFor(httpRequest *http.Request) []endpointDoc {
	base := (&apiRequest{Request: httpRequest}).base()
	docs := make([]endpointDoc, len(s.endpoints))
	for i, doc := range s.endpoints {
		doc.Example = strings.ReplaceAll(doc.Example, "http://localhost:8080", base)
		doc.Curl = strings.ReplaceAll(doc.Curl, "http://localhost:8080", base)
		if httpRequest.TLS != nil {
			doc.Example = strings.ReplaceAll(doc.Example, " -AllowUnencryptedAuthentication", "")
		}
		docs[i] = doc
	}
	return docs
}
