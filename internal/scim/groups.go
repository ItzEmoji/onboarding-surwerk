package scim

import (
	"cmp"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/ItzEmoji/onboarding-surwerk/internal/accounts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

const groupSchema = "urn:ietf:params:scim:schemas:core:2.0:Group"

func notFound(err error) error {
	if errors.Is(err, store.ErrNotFound) {
		return errNotFound
	}
	return err
}

func (c *call) group(g model.SCIMGroup) resource {
	r := resource{"schemas": []string{groupSchema}, "id": strconv.FormatInt(g.ID, 10), "displayName": g.Name, "meta": c.meta("Group", "/Groups/", g.ID, model.SCIMMeta{CreatedAt: g.CreatedAt, ChangedAt: g.ChangedAt})}
	if g.ExternalID != "" {
		r["externalId"] = g.ExternalID
	}
	if !strings.EqualFold(c.FormValue("excludedAttributes"), "members") {
		members := []resource{}
		for _, id := range g.Members {
			text := strconv.FormatInt(id, 10)
			members = append(members, resource{"value": text, "$ref": c.base + "/Users/" + text})
		}
		r["members"] = members
	}
	return r
}

func (c *call) listGroups() (int, any, error) {
	var all []resource
	members := map[string][]string{}
	err := c.view(func(tx *store.Tx) error {
		all = nil
		groups, err := tx.SCIMGroups.Find(nil)
		for _, g := range groups {
			r := c.group(g)
			all = append(all, r)
			ids := make([]string, len(g.Members))
			for i, id := range g.Members {
				ids[i] = strconv.FormatInt(id, 10)
			}
			members[r["id"].(string)] = ids
		}
		return err
	})
	if err != nil {
		return 0, nil, err
	}
	return c.list(all, func(r resource, attribute string) ([]string, bool) {
		text := func(name string) []string { value, _ := r[name].(string); return []string{value} }
		switch attribute {
		case "displayname":
			return text("displayName"), true
		case "externalid":
			return text("externalId"), true
		case "id":
			return text("id"), true
		case "members", "members.value":
			return members[text("id")[0]], true
		}
		return nil, false
	})
}

func (c *call) showGroup() (int, any, error) {
	var answer resource
	err := c.view(func(tx *store.Tx) error {
		id, err := c.id()
		if err != nil {
			return err
		}
		g, err := tx.SCIMGroups.Get(id)
		answer = c.group(g)
		return notFound(err)
	})
	return http.StatusOK, answer, err
}

// setGroup changes one attribute of a group, except for single members.
func (c *call) setGroup(tx *store.Tx, g *model.SCIMGroup, name string, value any) (err error) {
	switch strings.ToLower(name) {
	case "displayname":
		g.Name, err = plain(name, value)
	case "externalid":
		g.ExternalID, err = plain(name, value)
	case "members":
		g.Members, err = c.members(tx, value)
	}
	return err
}

// members reads a list such as [{"value": "12"}]. Only accounts that SCIM
// manages can be members.
func (c *call) members(tx *store.Tx, value any) (ids []int64, err error) {
	list, ok := value.([]any)
	if !ok && value != nil {
		list = []any{value}
	}
	for _, entry := range list {
		object, _ := entry.(map[string]any)
		text, _ := field(object, "value").(string)
		id, err := strconv.ParseInt(text, 10, 64)
		if err != nil {
			return nil, invalid("%q is not the id of a user", text)
		}
		u, err := tx.Users.Get(id)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return nil, err
		}
		if _, ok := c.known(u); err != nil || !ok {
			return nil, invalid("%q is not the id of a user", text)
		}
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// save checks the name, stores the group and gives its members their roles.
func (c *call) save(tx *store.Tx, g *model.SCIMGroup) error {
	if strings.TrimSpace(g.Name) == "" {
		return invalid("displayName is required")
	}
	groups, err := tx.SCIMGroups.Find(nil)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(groups, func(other model.SCIMGroup) bool { return other.ID != g.ID && strings.EqualFold(other.Name, g.Name) }) {
		return &problem{http.StatusConflict, "uniqueness", "A group with this displayName already exists"}
	}
	g.ChangedAt = c.service.Now()
	g.CreatedAt = cmp.Or(g.CreatedAt, g.ChangedAt)
	if g.ID == 0 {
		err = tx.SCIMGroups.Insert(g)
	} else {
		err = tx.SCIMGroups.Update(*g)
	}
	if err != nil {
		return err
	}
	return accounts.ApplyGroups(tx, c.values, c.service.Now())
}

func (c *call) createGroup() (int, any, error) {
	object, err := c.body()
	if err != nil {
		return 0, nil, err
	}
	var answer resource
	err = c.update(func(tx *store.Tx) error {
		var g model.SCIMGroup
		for name, value := range object {
			if err := c.setGroup(tx, &g, name, value); err != nil {
				return err
			}
		}
		if err := c.save(tx, &g); err != nil {
			return err
		}
		answer = c.group(g)
		return c.log(tx, texts.LogSCIMGroupCreated.With(g.Name).String())
	})
	return http.StatusCreated, answer, err
}

func (c *call) changeGroup(edit func(tx *store.Tx, g *model.SCIMGroup) error) (g model.SCIMGroup, err error) {
	id, err := c.id()
	if err != nil {
		return g, err
	}
	err = c.update(func(tx *store.Tx) (err error) {
		if g, err = tx.SCIMGroups.Lock(id); err != nil {
			return notFound(err)
		}
		if err := edit(tx, &g); err != nil {
			return err
		}
		return c.save(tx, &g)
	})
	return g, err
}

func (c *call) replaceGroup() (int, any, error) {
	object, err := c.body()
	if err != nil {
		return 0, nil, err
	}
	g, err := c.changeGroup(func(tx *store.Tx, g *model.SCIMGroup) error {
		g.Members = nil
		for name, value := range object {
			if err := c.setGroup(tx, g, name, value); err != nil {
				return err
			}
		}
		return nil
	})
	return http.StatusOK, c.group(g), err
}

var oneMember = regexp.MustCompile(`(?i)^members\[\s*value\s+eq\s+"(\d+)"\s*\]$`)

func (c *call) patchGroup() (int, any, error) {
	object, err := c.body()
	if err != nil {
		return 0, nil, err
	}
	list, err := operations(object)
	if err != nil {
		return 0, nil, err
	}
	_, err = c.changeGroup(func(tx *store.Tx, g *model.SCIMGroup) error {
		for _, o := range list {
			if o.kind == "remove" {
				if err := removeFrom(g, o); err != nil {
					return err
				}
				continue
			}
			err := each(o, func(name string, value any) error {
				before := g.Members
				err := c.setGroup(tx, g, name, value)
				if o.kind == "add" && strings.EqualFold(name, "members") {
					for _, id := range before {
						if !slices.Contains(g.Members, id) {
							g.Members = append(g.Members, id)
						}
					}
				}
				return err
			})
			if err != nil {
				return err
			}
		}
		return nil
	})
	return http.StatusNoContent, nil, err
}

// removeFrom understands both ways to name the members: a filter in the path as
// in the standard, and a list as value, which Entra ID sends.
func removeFrom(g *model.SCIMGroup, o operation) error {
	gone := map[string]bool{}
	switch match := oneMember.FindStringSubmatch(o.path); {
	case match != nil:
		gone[match[1]] = true
	case strings.EqualFold(o.path, "externalId"):
		g.ExternalID = ""
		return nil
	case !strings.EqualFold(o.path, "members"):
		return &problem{http.StatusBadRequest, "invalidPath", "Only members and externalId can be removed"}
	case o.value == nil:
		g.Members = nil
		return nil
	default:
		list, ok := o.value.([]any)
		if !ok {
			list = []any{o.value}
		}
		for _, entry := range list {
			object, _ := entry.(map[string]any)
			text, ok := field(object, "value").(string)
			if !ok {
				return invalid("A member needs a value")
			}
			gone[text] = true
		}
	}
	g.Members = slices.DeleteFunc(slices.Clone(g.Members), func(id int64) bool { return gone[strconv.FormatInt(id, 10)] })
	return nil
}

func (c *call) deleteGroup() (int, any, error) {
	return http.StatusNoContent, nil, c.update(func(tx *store.Tx) error {
		id, err := c.id()
		if err != nil {
			return err
		}
		g, err := tx.SCIMGroups.Lock(id)
		if err != nil {
			return notFound(err)
		}
		if err := tx.SCIMGroups.Delete(id); err != nil {
			return err
		}
		return errors.Join(accounts.ApplyGroups(tx, c.values, c.service.Now()), c.log(tx, texts.LogSCIMGroupDeleted.With(g.Name).String()))
	})
}

func (c *call) leaveGroups(tx *store.Tx, userID int64) error {
	groups, err := tx.SCIMGroups.Find(nil)
	for _, g := range groups {
		if i := slices.Index(g.Members, userID); i >= 0 {
			g.Members = slices.Delete(slices.Clone(g.Members), i, i+1)
			if err := tx.SCIMGroups.Update(g); err != nil {
				return err
			}
		}
	}
	return err
}
