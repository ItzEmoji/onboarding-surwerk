package admin

import (
	"cmp"
	"context"
	"errors"
	"net/mail"
	"slices"
	"strconv"
	"strings"

	"github.com/ItzEmoji/onboarding-surwerk/internal/accounts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/calendar"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/tickets"
)

func userSection() Section {
	s := describe(
		Section{Key: "users", Title: texts.UsersTitle.String(), Singular: texts.User.String(), Help: texts.UsersHelp.String(),
			Columns: []string{"Name", texts.UserName.String(), texts.AccountTypeLabel.String(), texts.Roles.String(), texts.LastSignIn.String(), texts.Active.String()},
			Filters: accountTypes(model.AccountLocal, model.AccountDomain, model.AccountSSO)},
		func(tx *store.Tx) store.Table[model.User] { return tx.Users }, userRow, userForm, applyUser)
	s.save = saveUser
	s.details = func(tx *store.Tx, id int64) ([]tickets.Detail, error) {
		user, err := tx.Users.Get(id)
		return userDetails(user), err
	}
	return s
}

func accountTypes(types ...model.AccountType) (list []tickets.Option) {
	for _, accountType := range types {
		list = append(list, tickets.Option{Value: string(accountType), Label: accountType.Label()})
	}
	return list
}

// describeRoles names the roles and says which ones come from a mapping.
func describeRoles(u model.User) string {
	var roles []string
	for _, role := range u.AllRoles() {
		label := role.Label()
		if !slices.Contains(u.Roles, role) {
			label += texts.ByMapping.String()
		}
		roles = append(roles, label)
	}
	return strings.Join(roles, ", ")
}

func lastLogin(u model.User) string {
	if u.LastLoginAt.IsZero() {
		return texts.Never.String()
	}
	return texts.Moment(u.LastLoginAt.In(calendar.Zone))
}

// activity shows why somebody cannot sign in.
func activity(u model.User) string {
	if u.Active && u.DirectoryDisabled {
		if u.Type == model.AccountSSO {
			return texts.DisabledAtProvider.String()
		}
		return texts.DisabledInDirectory.String()
	}
	return yesNo(u.Active)
}

func userRow(u model.User) Row {
	return Row{ID: u.ID, Filter: string(u.Type), Picture: u.PictureURL(),
		Cells: []string{u.Name, u.Username, u.Type.Label(), describeRoles(u), lastLogin(u), activity(u)}}
}

func userDetails(u model.User) []tickets.Detail {
	details := []tickets.Detail{{Label: texts.UserName.String(), Value: u.Username}, {Label: texts.AccountTypeLabel.String(), Value: u.Type.Label()}}
	if u.Type != model.AccountLocal {
		details = append(details, tickets.Detail{Label: "Name", Value: u.Name}, tickets.Detail{Label: texts.Email.String(), Value: u.Email},
			tickets.Detail{Label: texts.Department.String(), Value: u.Department})
	}
	if !u.SCIM.Meta.CreatedAt.IsZero() {
		details = append(details, tickets.Detail{Label: "SCIM", Value: texts.ManagedBySCIM.String()})
	}
	details = append(details, tickets.Detail{Label: texts.Roles.String(), Value: describeRoles(u)}, tickets.Detail{Label: texts.LastSignIn.String(), Value: lastLogin(u)})
	return slices.DeleteFunc(details, func(d tickets.Detail) bool { return d.Value == "" })
}

// userForm offers only what the application decides: name, email and password
// of a domain or SSO account belong to another system.
func userForm(tx *store.Tx, u model.User) ([]tickets.Field, error) {
	var fields []tickets.Field
	if u.Type == model.AccountSSO {
		field, err := linkField(tx, u)
		if err != nil {
			return nil, err
		}
		fields = append(fields, field)
	}
	if u.ID == 0 {
		fields = append(fields, tickets.Field{Name: "type", Label: texts.AccountTypeLabel.String(), Kind: tickets.SelectField, Required: true,
			Options: accountTypes(model.AccountLocal, model.AccountDomain), Help: texts.AccountTypeHelp.String()})
	}
	if u.ID == 0 || u.Type == model.AccountLocal {
		help := texts.PasswordHelp.String()
		if u.PasswordHash != "" {
			help = texts.PasswordSet.String()
		}
		fields = append(fields,
			with(tickets.PersonField("name", "Name"), u.Name),
			tickets.Field{Name: "username", Label: texts.UserName.String(), Kind: tickets.TextField, Required: true, MaxLength: 64, Value: u.Username,
				Pattern: `[a-z0-9][a-z0-9._\-]*`, Rule: texts.UserNameRule.String()},
			tickets.Field{Name: "email", Label: texts.Email.String(), Kind: tickets.TextField, Value: u.Email, MaxLength: 200, Help: texts.EmailHelp.String()},
			tickets.Field{Name: "password", Label: texts.NewPassword.String(), Kind: tickets.PasswordField, Help: help})
	}
	for _, role := range model.AssignableRoles {
		field := toggle("role_"+string(role), texts.RolePrefix.String()+role.Label(), slices.Contains(u.Roles, role))
		if u.Mapped(role) {
			field.Help = texts.AlsoMapped.String()
		}
		fields = append(fields, field)
	}
	return append(fields, active(u.ID, u.Active)), nil
}

// linkField lets an administrator say which domain account belongs to the same
// person. The program never does this by itself.
func linkField(tx *store.Tx, u model.User) (tickets.Field, error) {
	field := tickets.Field{Name: "linked_to", Label: texts.LinkedAccount.String(), Kind: tickets.SelectField, Help: texts.LinkedAccountHelp.String(),
		Value: strconv.FormatInt(u.LinkedTo, 10), Options: []tickets.Option{{Value: "0", Label: texts.NotLinked.String()}}}
	domain, err := accounts.Links(tx)
	for _, other := range domain {
		field.Options = append(field.Options, tickets.Option{Value: strconv.FormatInt(other.ID, 10), Label: other.Name + " (" + other.Username + ")"})
	}
	return field, err
}

func applyUser(tx *store.Tx, u *model.User, values map[string]string) error {
	if u.ID == 0 {
		u.Type = model.AccountType(values["type"])
	}
	if u.ID == 0 || u.Type == model.AccountLocal {
		if email := values["email"]; email != "" {
			if address, err := mail.ParseAddress(email); err != nil || address.Address != email {
				return invalid("email", texts.EmailInvalid.String())
			}
		}
		u.Name, u.Username, u.Email = values["name"], values["username"], values["email"]
		if err := applyPassword(u, values["password"]); err != nil {
			return invalid("password", err.Error())
		}
	}
	if u.Type == model.AccountSSO {
		id, err := strconv.ParseInt(cmp.Or(values["linked_to"], "0"), 10, 64)
		if err != nil {
			return invalid("linked_to", texts.LinkUnknown.String())
		}
		if other, err := tx.Users.Get(id); id != 0 && (err != nil || other.Type != model.AccountDomain) {
			return invalid("linked_to", texts.LinkUnknown.String())
		}
		u.LinkedTo = id
	}
	if u.Active && values["active"] != "true" {
		if err := accounts.Deactivate(tx, u); err != nil {
			return err
		}
	}
	u.Active, u.Roles = values["active"] == "true", nil
	for _, role := range model.AssignableRoles {
		if values["role_"+string(role)] == "true" {
			u.Roles = append(u.Roles, role)
		}
	}
	return nil
}

func applyPassword(u *model.User, password string) error {
	switch {
	case u.Type == model.AccountDomain && password != "":
		return errors.New(texts.NoPasswordForDomain.String())
	case u.Type == model.AccountLocal && password == "" && u.PasswordHash == "":
		return errors.New(texts.PasswordForLocal.String())
	case password == "":
		return nil
	}
	hash, err := accounts.HashPassword(u.Username, password)
	if err == nil {
		accounts.SetPassword(u, hash, true)
	}
	return err
}

func saveUser(tx *store.Tx, id int64, values map[string]string) (err error) {
	var user model.User
	if id != 0 {
		if user, err = tx.Users.Lock(id); err != nil {
			return err
		}
	}
	if err := applyUser(tx, &user, values); err != nil {
		return err
	}
	if id == 0 {
		return accounts.Insert(tx, &user)
	}
	if user.Type == model.AccountLocal {
		if err := accounts.CheckName(tx, user); err != nil {
			return err
		}
	}
	if err := accounts.KeepsAdministrator(tx, user); errors.Is(err, accounts.ErrLastAdministrator) {
		return invalid("active", err.Error())
	} else if err != nil {
		return err
	}
	return tx.Users.Update(user)
}

// EndSessions signs a person out everywhere.
func (s *Service) EndSessions(ctx context.Context, actor model.User, id int64) error {
	return s.change(ctx, actor, func(tx *store.Tx) (string, error) {
		user, err := tx.Users.Lock(id)
		if err != nil {
			return "", err
		}
		accounts.EndSessions(&user)
		return texts.LogSessionsEnded.String() + user.Username, tx.Users.Update(user)
	})
}
