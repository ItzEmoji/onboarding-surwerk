package scim

import (
	"cmp"
	"net/http"
	"net/mail"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ItzEmoji/onboarding-surwerk/internal/accounts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/settings"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

const (
	userSchema       = "urn:ietf:params:scim:schemas:core:2.0:User"
	enterpriseSchema = "urn:ietf:params:scim:schemas:extension:enterprise:2.0:User"
	maxText          = 200
	maxUserName      = 100
)

// userInput contains the attributes that this application uses. All others are
// accepted and ignored.
type userInput struct {
	userName, externalID string
	display, formatted   string
	given, family        string
	email, department    string
	active               bool
}

func inputOf(u model.User, externalID string) userInput {
	return userInput{userName: userName(u), externalID: externalID, display: u.SCIM.DisplayName, formatted: u.SCIM.Formatted, given: u.SCIM.GivenName, family: u.SCIM.FamilyName,
		email: u.Email, department: u.Department, active: !u.DirectoryDisabled}
}

func userName(u model.User) string { return cmp.Or(u.SCIM.UserName, u.Username) }

// set changes one attribute. The value nil removes it.
func (in *userInput) set(path string, value any) error {
	name := strings.ToLower(path)
	name = strings.TrimPrefix(name, strings.ToLower(userSchema)+":")
	if object, ok := value.(map[string]any); ok && (name == "name" || name == strings.ToLower(enterpriseSchema)) {
		separator := "."
		if name != "name" {
			separator = ":"
		}
		for key, inner := range object {
			if err := in.set(path+separator+key, inner); err != nil {
				return err
			}
		}
		return nil
	}
	if strings.HasPrefix(name, "emails") {
		return in.setEmail(name, value)
	}
	if name == "active" {
		switch text := value.(type) {
		case bool:
			in.active = text
			return nil
		case string: // Entra ID sends "False" unless a flag is set
			if active, err := strconv.ParseBool(text); err == nil {
				in.active = active
				return nil
			}
		}
		return invalid("active must be true or false")
	}
	target := map[string]*string{"username": &in.userName, "externalid": &in.externalID, "displayname": &in.display, "name.formatted": &in.formatted,
		"name.givenname": &in.given, "name.familyname": &in.family, strings.ToLower(enterpriseSchema) + ":department": &in.department}[name]
	if target == nil {
		return nil
	}
	text, err := plain(path, value)
	*target = text
	return err
}

func plain(name string, value any) (string, error) {
	if value == nil {
		return "", nil
	}
	text, ok := value.(string)
	if !ok || utf8.RuneCountInString(text) > maxText || strings.ContainsFunc(text, unicode.IsControl) {
		return "", invalid("%s must be text of at most %d characters", name, maxText)
	}
	return text, nil
}

// setEmail keeps the work address: emails, emails[type eq "work"].value.
func (in *userInput) setEmail(name string, value any) error {
	if strings.Contains(name, "[") && !strings.Contains(name, `"work"`) && !strings.Contains(name, "primary") ||
		strings.Contains(name, "].") && !strings.HasSuffix(name, "].value") {
		return nil
	}
	if list, ok := value.([]any); ok {
		value = nil
		for _, entry := range list {
			object, _ := entry.(map[string]any)
			if value == nil || field(object, "type") == "work" {
				value = field(object, "value")
			}
		}
	} else if object, ok := value.(map[string]any); ok {
		value = field(object, "value")
	}
	text, err := plain("emails", value)
	if err != nil {
		return err
	}
	if address, err := mail.ParseAddress(text); text != "" && (err != nil || address.Address != text) {
		return invalid("%q is not an email address", text)
	}
	in.email = text
	return nil
}

func readUser(object map[string]any) (in userInput, err error) {
	in.active = true
	for name, value := range object {
		if err := in.set(name, value); err != nil {
			return in, err
		}
	}
	return in, nil
}

// known reports whether SCIM manages the account, and its external ID. An
// account of another provider or type does not exist for SCIM.
func (c *call) known(u model.User) (externalID string, ok bool) {
	if u.Type != model.AccountSSO || u.SCIM.Deleted {
		return "", false
	}
	return accounts.ExternalID(c.values[settings.SSOIssuer], u.Key)
}

func (c *call) user(u model.User, externalID string) resource {
	in := inputOf(u, externalID)
	r := resource{"schemas": []string{userSchema, enterpriseSchema}, "id": strconv.FormatInt(u.ID, 10), "externalId": externalID, "userName": in.userName,
		"active": in.active, "displayName": cmp.Or(in.display, u.Name), "meta": c.meta("User", "/Users/", u.ID, u.SCIM.Meta)}
	name := resource{}
	for key, value := range map[string]string{"formatted": in.formatted, "givenName": in.given, "familyName": in.family} {
		if value != "" {
			name[key] = value
		}
	}
	if len(name) > 0 {
		r["name"] = name
	}
	if in.email != "" {
		r["emails"] = []resource{{"value": in.email, "type": "work", "primary": true}}
	}
	if in.department != "" {
		r[enterpriseSchema] = resource{"department": in.department}
	}
	return r
}

func (c *call) meta(kind, path string, id int64, meta model.SCIMMeta) resource {
	r := resource{"resourceType": kind, "location": c.base + path + strconv.FormatInt(id, 10)}
	if !meta.CreatedAt.IsZero() {
		r["created"], r["lastModified"] = meta.CreatedAt, meta.ChangedAt
	}
	return r
}

func (c *call) listUsers() (int, any, error) {
	var all []resource
	err := c.view(func(tx *store.Tx) error {
		all = nil
		users, err := tx.Users.Find(store.Eq{"type": model.AccountSSO})
		for _, u := range users {
			if externalID, ok := c.known(u); ok {
				all = append(all, c.user(u, externalID))
			}
		}
		return err
	})
	if err != nil {
		return 0, nil, err
	}
	return c.list(all, func(r resource, attribute string) ([]string, bool) {
		text := func(name string) []string { value, _ := r[name].(string); return []string{value} }
		switch attribute {
		case "username":
			return text("userName"), true
		case "externalid":
			return text("externalId"), true
		case "id":
			return text("id"), true
		case "displayname":
			return text("displayName"), true
		case "active":
			active, _ := r["active"].(bool)
			return []string{strconv.FormatBool(active)}, true
		case "emails.value", `emails[type eq "work"].value`:
			if emails, ok := r["emails"].([]resource); ok {
				return []string{emails[0]["value"].(string)}, true
			}
			return nil, true
		}
		return nil, false
	})
}

func (c *call) find(tx *store.Tx, lock bool) (u model.User, externalID string, err error) {
	id, err := c.id()
	if err != nil {
		return u, "", err
	}
	if lock {
		u, err = tx.Users.Lock(id)
	} else {
		u, err = tx.Users.Get(id)
	}
	if err != nil {
		return u, "", notFound(err)
	}
	externalID, ok := c.known(u)
	if !ok {
		return u, "", errNotFound
	}
	return u, externalID, nil
}

func (c *call) showUser() (int, any, error) {
	var answer resource
	err := c.view(func(tx *store.Tx) error {
		u, externalID, err := c.find(tx, false)
		answer = c.user(u, externalID)
		return err
	})
	return http.StatusOK, answer, err
}

func (c *call) createUser() (int, any, error) {
	object, err := c.body()
	if err != nil {
		return 0, nil, err
	}
	in, err := readUser(object)
	if err != nil {
		return 0, nil, err
	}
	key, err := accounts.ExternalKey(c.values[settings.SSOIssuer], in.externalID)
	if err != nil {
		return 0, nil, invalid("%s", err.Error())
	}
	var answer resource
	err = c.update(func(tx *store.Tx) error {
		u, err := store.One(tx.Users, store.Eq{"account_key": key})
		switch {
		case err == nil && !u.SCIM.Deleted:
			return &problem{http.StatusConflict, "uniqueness", "A user with this externalId already exists"}
		case err == nil: // somebody comes back: the old account continues
			if u, err = tx.Users.Lock(u.ID); err != nil {
				return err
			}
			u.SCIM.Deleted = false
		case notFound(err) == error(errNotFound):
			u = model.User{Type: model.AccountSSO, Key: key, Active: true, AutoCreated: true}
		default:
			return err
		}
		u.SCIM.Meta.CreatedAt = cmp.Or(u.SCIM.Meta.CreatedAt, c.service.Now())
		if err := c.apply(tx, &u, in); err != nil {
			return err
		}
		if err := c.log(tx, texts.LogSCIMCreated.With(u.Username).String()); err != nil {
			return err
		}
		if u.ID == 0 {
			err = tx.Users.Insert(&u)
		} else {
			err = tx.Users.Update(u)
		}
		externalID, _ := c.known(u)
		answer = c.user(u, externalID)
		return err
	})
	return http.StatusCreated, answer, err
}

// apply checks the attributes and copies them to the account. The state of the
// identity system has its own field: it can close an account, but never open
// one that an administrator or an offboarding has closed.
func (c *call) apply(tx *store.Tx, u *model.User, in userInput) error {
	if strings.TrimSpace(in.userName) == "" || utf8.RuneCountInString(in.userName) > maxUserName {
		return invalid("userName is required and has at most %d characters", maxUserName)
	}
	others, err := tx.Users.Find(store.Eq{"type": model.AccountSSO})
	if err != nil {
		return err
	}
	for _, other := range others {
		if _, ok := c.known(other); ok && other.ID != u.ID && strings.EqualFold(userName(other), in.userName) {
			return &problem{http.StatusConflict, "uniqueness", "A user with this userName already exists"}
		}
	}
	u.Username = accounts.Name(in.userName)
	u.Name = cmp.Or(in.display, in.formatted, strings.TrimSpace(in.given+" "+in.family), in.userName)
	u.Email, u.Department = in.email, in.department
	u.SCIM.UserName, u.SCIM.DisplayName, u.SCIM.Formatted, u.SCIM.GivenName, u.SCIM.FamilyName = in.userName, in.display, in.formatted, in.given, in.family
	u.SCIM.Meta.ChangedAt = c.service.Now()
	switch {
	case !in.active && !u.DirectoryDisabled:
		if err := accounts.DisableAtSource(tx, u); err != nil {
			return err
		}
		return c.log(tx, texts.LogSCIMDisabled.With(u.Username).String())
	case in.active && u.DirectoryDisabled:
		u.DirectoryDisabled = false
		return c.log(tx, texts.LogSCIMEnabled.With(u.Username).String())
	}
	return nil
}

// changeUser runs edit on the attributes of an account and saves the result.
func (c *call) changeUser(edit func(in *userInput) error) (int, any, error) {
	var answer resource
	err := c.update(func(tx *store.Tx) error {
		u, externalID, err := c.find(tx, true)
		if err != nil {
			return err
		}
		in := inputOf(u, externalID)
		if err := edit(&in); err != nil {
			return err
		}
		// Another ID means another person, maybe with a user name that was used before.
		if key, err := accounts.ExternalKey(c.values[settings.SSOIssuer], in.externalID); err != nil || key != u.Key {
			return &problem{http.StatusBadRequest, "mutability", texts.SCIMIdentityFixed.String()}
		}
		u.SCIM.Meta.CreatedAt = cmp.Or(u.SCIM.Meta.CreatedAt, c.service.Now())
		if err := c.apply(tx, &u, in); err != nil {
			return err
		}
		answer = c.user(u, externalID)
		return tx.Users.Update(u)
	})
	return http.StatusOK, answer, err
}

func (c *call) replaceUser() (int, any, error) {
	object, err := c.body()
	if err != nil {
		return 0, nil, err
	}
	replacement, err := readUser(object)
	if err != nil {
		return 0, nil, err
	}
	return c.changeUser(func(in *userInput) error {
		replacement.externalID = cmp.Or(replacement.externalID, in.externalID)
		*in = replacement
		return nil
	})
}

func (c *call) patchUser() (int, any, error) {
	object, err := c.body()
	if err != nil {
		return 0, nil, err
	}
	list, err := operations(object)
	if err != nil {
		return 0, nil, err
	}
	return c.changeUser(func(in *userInput) error {
		for _, o := range list {
			if o.kind == "remove" {
				o.value = nil
			}
			if err := each(o, in.set); err != nil {
				return err
			}
		}
		return nil
	})
}

// deleteUser closes the account. The record stays, because old tickets refer to it.
func (c *call) deleteUser() (int, any, error) {
	return http.StatusNoContent, nil, c.update(func(tx *store.Tx) error {
		u, _, err := c.find(tx, true)
		if err != nil {
			return err
		}
		u.SCIM.Deleted, u.GroupRoles = true, nil
		if err := accounts.DisableAtSource(tx, &u); err != nil {
			return err
		}
		if err := tx.Users.Update(u); err != nil {
			return err
		}
		if err := c.leaveGroups(tx, u.ID); err != nil {
			return err
		}
		return c.log(tx, texts.LogSCIMDeleted.With(u.Username).String())
	})
}
