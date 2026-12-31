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

func userSection(l texts.Language) Section {
	s := describe(
		Section{Key: "users", Title: texts.UsersTitle.In(l), Singular: texts.User.In(l), Help: texts.UsersHelp.In(l),
			Columns: []string{texts.Name.In(l), texts.UserName.In(l), texts.AccountTypeLabel.In(l), texts.Roles.In(l), texts.LastSignIn.In(l), texts.Active.In(l)},
			Filters: accountTypes(l, model.AccountLocal, model.AccountDomain, model.AccountSSO)},
		func(tx *store.Tx) store.Table[model.User] { return tx.Users }, func(u model.User) Row { return userRow(u, l) },
		func(tx *store.Tx, u model.User) ([]tickets.Field, error) { return userForm(tx, u, l) }, applyUser)
	s.save = saveUser
	s.details = func(tx *store.Tx, id int64) ([]tickets.Detail, error) {
		user, err := tx.Users.Get(id)
		return userDetails(user, l), err
	}
	return s
}

func accountTypes(l texts.Language, types ...model.AccountType) (list []tickets.Option) {
	for _, accountType := range types {
		list = append(list, tickets.Option{Value: string(accountType), Label: accountType.Label().In(l)})
	}
	return list
}

// describeRoles names the roles and says which ones come from a mapping.
func describeRoles(u model.User, l texts.Language) string {
	var roles []string
	for _, role := range u.AllRoles() {
		label := role.Label().In(l)
		if !slices.Contains(u.Roles, role) {
			label = texts.ByMapping.With(label).In(l)
		}
		roles = append(roles, label)
	}
	return strings.Join(roles, ", ")
}

func lastLogin(u model.User, l texts.Language) string {
	if u.LastLoginAt.IsZero() {
		return texts.Never.In(l)
	}
	return l.Moment(u.LastLoginAt.In(calendar.Zone))
}

// activity shows why somebody cannot sign in.
func activity(u model.User, l texts.Language) string {
	if u.Active && u.DirectoryDisabled {
		if u.Type == model.AccountSSO {
			return texts.DisabledAtProvider.In(l)
		}
		return texts.DisabledInDirectory.In(l)
	}
	return yesNo(u.Active, l)
}

func userRow(u model.User, l texts.Language) Row {
	return Row{ID: u.ID, Filter: string(u.Type), Picture: u.PictureURL(),
		Cells: []string{u.Name, u.Username, u.Type.Label().In(l), describeRoles(u, l), lastLogin(u, l), activity(u, l)}}
}

func userDetails(u model.User, l texts.Language) []tickets.Detail {
	details := []tickets.Detail{{Label: texts.UserName.In(l), Value: u.Username}, {Label: texts.AccountTypeLabel.In(l), Value: u.Type.Label().In(l)}}
	if u.Type != model.AccountLocal {
		details = append(details, tickets.Detail{Label: texts.Name.In(l), Value: u.Name}, tickets.Detail{Label: texts.Email.In(l), Value: u.Email},
			tickets.Detail{Label: texts.Department.In(l), Value: u.Department})
	}
	if !u.SCIM.Meta.CreatedAt.IsZero() {
		details = append(details, tickets.Detail{Label: texts.SCIM.In(l), Value: texts.ManagedBySCIM.In(l)})
	}
	details = append(details, tickets.Detail{Label: texts.Roles.In(l), Value: describeRoles(u, l)}, tickets.Detail{Label: texts.LastSignIn.In(l), Value: lastLogin(u, l)})
	return slices.DeleteFunc(details, func(d tickets.Detail) bool { return d.Value == "" })
}

// userForm offers only what the application decides: name, email and password
// of a domain or SSO account belong to another system.
func userForm(tx *store.Tx, u model.User, l texts.Language) ([]tickets.Field, error) {
	var fields []tickets.Field
	if u.Type == model.AccountSSO {
		field, err := linkField(tx, u, l)
		if err != nil {
			return nil, err
		}
		fields = append(fields, field)
	}
	if u.ID == 0 {
		fields = append(fields, tickets.Field{Name: "type", Label: texts.AccountTypeLabel.In(l), Kind: tickets.SelectField, Required: true,
			Options: accountTypes(l, model.AccountLocal, model.AccountDomain), Help: texts.AccountTypeHelp.In(l)})
	}
	if u.ID == 0 || u.Type == model.AccountLocal {
		help := texts.PasswordHelp.In(l)
		if u.PasswordHash != "" {
			help = texts.PasswordSet.In(l)
		}
		fields = append(fields,
			with(tickets.PersonField("name", texts.Name, l), u.Name),
			tickets.Field{Name: "username", Label: texts.UserName.In(l), Kind: tickets.TextField, Required: true, MaxLength: 64, Value: u.Username,
				Pattern: userNamePattern, Rule: texts.UserNameRule.In(l)},
			tickets.Field{Name: "email", Label: texts.Email.In(l), Kind: tickets.TextField, Value: u.Email, MaxLength: 200, Help: texts.EmailHelp.In(l)},
			tickets.Field{Name: "password", Label: texts.NewPassword.In(l), Kind: tickets.NewPasswordField, Help: help})
	}
	for _, role := range model.AssignableRoles {
		field := toggle("role_"+string(role), texts.RolePrefix.With(role.Label()).In(l), slices.Contains(u.Roles, role))
		if u.Mapped(role) {
			field.Help = texts.AlsoMapped.In(l)
		}
		fields = append(fields, field)
	}
	return append(fields, active(u.ID, u.Active, l)), nil
}

// linkField lets an administrator say which domain account belongs to the same
// person. The program never does this by itself.
func linkField(tx *store.Tx, u model.User, l texts.Language) (tickets.Field, error) {
	field := tickets.Field{Name: "linked_to", Label: texts.LinkedAccount.In(l), Kind: tickets.SelectField, Help: texts.LinkedAccountHelp.In(l),
		Value: strconv.FormatInt(u.LinkedTo, 10), Options: []tickets.Option{{Value: "0", Label: texts.NotLinked.In(l)}}}
	domain, err := accounts.Links(tx)
	for _, other := range domain {
		field.Options = append(field.Options, tickets.Option{Value: strconv.FormatInt(other.ID, 10), Label: other.Name + " (" + other.Username + ")"})
	}
	return field, err
}

const userNamePattern = `[a-z0-9][a-z0-9._\-]*`

func checkEmail(email string) error {
	if email == "" {
		return nil
	}
	if address, err := mail.ParseAddress(email); err != nil || address.Address != email {
		return invalid("email", texts.EmailInvalid)
	}
	return nil
}

func applyUser(tx *store.Tx, u *model.User, values map[string]string) error {
	if u.ID == 0 {
		u.Type = model.AccountType(values["type"])
	}
	if u.ID == 0 || u.Type == model.AccountLocal {
		if err := checkEmail(values["email"]); err != nil {
			return err
		}
		u.Name, u.Username, u.Email = values["name"], values["username"], values["email"]
		if err := applyPassword(u, values["password"]); err != nil {
			return invalid("password", texts.Quote(err))
		}
	}
	if u.Type == model.AccountSSO {
		id, err := strconv.ParseInt(cmp.Or(values["linked_to"], "0"), 10, 64)
		if err != nil {
			return invalid("linked_to", texts.LinkUnknown)
		}
		if other, err := tx.Users.Get(id); id != 0 && (err != nil || other.Type != model.AccountDomain) {
			return invalid("linked_to", texts.LinkUnknown)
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
		return texts.NewError(texts.NoPasswordForDomain)
	case u.Type == model.AccountLocal && password == "" && u.PasswordHash == "":
		return texts.NewError(texts.PasswordForLocal)
	case password == "":
		return nil
	}
	hash, err := accounts.HashPassword(u.Username, password)
	if err == nil {
		accounts.SetPassword(u, hash, true)
	}
	return err
}

func saveUser(tx *store.Tx, id int64, values map[string]string) (_ int64, err error) {
	var user model.User
	if id != 0 {
		if user, err = tx.Users.Lock(id); err != nil {
			return id, err
		}
	}
	if err := applyUser(tx, &user, values); err != nil {
		return id, err
	}
	if id == 0 {
		err = accounts.Insert(tx, &user)
		return user.ID, err
	}
	if user.Type == model.AccountLocal {
		if err := accounts.CheckName(tx, user); err != nil {
			return id, err
		}
	}
	if err := accounts.KeepsAdministrator(tx, user); errors.Is(err, accounts.ErrLastAdministrator) {
		return id, invalid("active", texts.Quote(err))
	} else if err != nil {
		return id, err
	}
	return id, tx.Users.Update(user)
}

// EndSessions signs a person out everywhere.
func (s *Service) EndSessions(ctx context.Context, actor model.User, id int64) error {
	return s.change(ctx, actor, func(tx *store.Tx) (string, error) {
		user, err := tx.Users.Lock(id)
		if err != nil {
			return "", err
		}
		accounts.EndSessions(&user)
		return texts.LogSessionsEnded.With(user.Username).String(), tx.Users.Update(user)
	})
}
