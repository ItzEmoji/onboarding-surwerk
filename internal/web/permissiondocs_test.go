package web

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/ItzEmoji/onboarding-surwerk/internal/admin"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

// docWords are the words of the tables that the program itself does not need.
var docWords = map[texts.Language]map[string]string{
	texts.English: {"head": "| Permission | Level | Allows | Who | Endpoints |", "read": "Read", "write": "Write", "sensitive": "**Sensitive**", "all": "Everybody",
		"old": "## Tokens from version 0.5 and earlier", "oldText": "The program converts them once at its first start. They keep exactly the rights that they had. The audit log names every converted token.",
		"oldHead": "| Before | Now |", "always": "| every token | `status:view` |", "both": "| `tokens:write` together with `users:write` | also `tokens:create-scim` |"},
	"de": {"head": "| Berechtigung | Stufe | Erlaubt | Wer | Endpunkte |", "read": "Lesen", "write": "Schreiben", "sensitive": "**Heikel**", "all": "Alle",
		"old": "## Tokens aus Version 0.5 und früher", "oldText": "Das Programm stellt sie beim ersten Start einmal um. Sie behalten genau die Rechte, die sie hatten. Das Protokoll nennt jedes umgestellte Token.",
		"oldHead": "| Vorher | Jetzt |", "always": "| jedes Token | `status:view` |", "both": "| `tokens:write` zusammen mit `users:write` | zusätzlich `tokens:create-scim` |"},
}

// permissionTables writes the reference from the table in the code.
func permissionTables(l texts.Language) string {
	words := docWords[l]
	endpoints := map[model.Permission][]string{}
	add := func(permission model.Permission, method, path string) {
		endpoints[permission] = append(endpoints[permission], "`"+method+" "+strings.TrimPrefix(path, apiBase)+"`")
	}
	for _, route := range append(apiRoutes(), (&Server{}).metricsRoute()) {
		if route.byGroup == nil {
			add(route.permission, route.method, route.path)
			continue
		}
		for _, group := range admin.Groups() {
			add(route.needs(string(group)), route.method, strings.Replace(route.path, "{group}", string(group), 1))
		}
	}
	var text strings.Builder
	group := ""
	for _, resource := range model.Resources {
		if resource.Group != group {
			group = resource.Group
			fmt.Fprintf(&text, "\n## %s\n", resource.GroupLabel().In(l))
		}
		fmt.Fprintf(&text, "\n### %s\n\n%s\n|---|---|---|---|---|\n", resource.Label().In(l), words["head"])
		for _, action := range resource.Actions {
			who := words["all"]
			if len(action.Roles) > 0 {
				var roles []string
				for _, role := range action.Roles {
					roles = append(roles, role.Label().In(l))
				}
				who = strings.Join(roles, ", ")
			}
			fmt.Fprintf(&text, "| `%s` | %s | %s | %s | %s |\n", action.Permission, words[string(action.Level)], action.Permission.Label().In(l), who,
				strings.Join(endpoints[action.Permission], ", "))
		}
	}
	fmt.Fprintf(&text, "\n%s\n\n%s\n\n%s\n|---|---|\n%s\n", words["old"], words["oldText"], words["oldHead"], words["always"])
	for _, old := range []model.Permission{"cases:create", "cases:read", "cases:manage", "tickets:read", "tickets:complete", "comments:write", "iban:read",
		"role-profiles:read", "profile:read", "profile:write", "tokens:write", "master-data:read", "master-data:write", "users:read", "users:write",
		"settings:read", "settings:write", "operations:read", "operations:write", "metrics:read"} {
		var now []string
		for _, permission := range model.ConvertPermissions([]model.Permission{old}) {
			if permission != model.ViewStatus {
				now = append(now, "`"+string(permission)+"`")
			}
		}
		fmt.Fprintf(&text, "| `%s` | %s |\n", old, strings.Join(now, ", "))
	}
	return text.String() + words["both"] + "\n"
}

func TestDocs_PermissionsComeFromTheCentralTable(t *testing.T) {
	const mark = "<!-- generated -->\n"
	for l, name := range map[texts.Language]string{texts.English: "../../docs/api-permissions.md", "de": "../../docs/de/api-berechtigungen.md"} {
		content, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		written := strings.ReplaceAll(string(content), "\r\n", "\n")
		introduction, _, found := strings.Cut(written, mark)
		if !found || !slices.Contains(texts.Languages(), l) {
			t.Fatalf("%s has no mark for the tables", name)
		}
		want := introduction + mark + permissionTables(l)
		if *update {
			if err := os.WriteFile(name, []byte(want), 0o600); err != nil {
				t.Fatal(err)
			}
		} else if want != written {
			t.Errorf("%s is old, run: go test ./internal/web -run TestDocs_Permissions -update", name)
		}
	}
}
