package web

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/accounts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/calendar"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/tickets"
)

// Choices of the form that are not a number of days or a type of case.
const (
	oneHour   = "hour"
	untilDate = "date"
	noEnd     = "never"
	sameEnd   = "keep"
	allCases  = "all"
)

// tokenInput is what somebody has entered about a token. The summary carries it
// on in hidden fields.
type tokenInput struct {
	Name, Description       string
	Permissions             []model.Permission
	HRConfirmation          bool
	CaseType                string
	Departments, Lanes      []string
	OnlyAssigned            bool
	AllowedFrom, DeniedFrom string // one address or network per line
	PerMinute               string
	Days, From, Until       string // a number of days or one of the choices above, and two dates
}

// inputOf is the input that leads to an existing token.
func inputOf(token accounts.OwnedToken) tokenInput {
	limits := token.Restrictions
	input := tokenInput{Name: token.Name, Description: token.Description, Permissions: token.Permissions, HRConfirmation: token.HRConfirmation,
		CaseType: allCases, Departments: token.Departments, OnlyAssigned: limits.OnlyAssigned,
		AllowedFrom: strings.Join(token.AllowedFrom, "\n"), DeniedFrom: strings.Join(limits.DeniedFrom, "\n"), Days: sameEnd}
	if limits.CaseType != "" {
		input.CaseType = string(limits.CaseType)
	}
	for _, lane := range limits.Lanes {
		input.Lanes = append(input.Lanes, string(lane))
	}
	if limits.PerMinute > 0 {
		input.PerMinute = strconv.Itoa(limits.PerMinute)
	}
	if !token.ValidFrom.IsZero() {
		input.From = dateOf(token.ValidFrom)
	}
	return input
}

func dateOf(t time.Time) string { return t.In(calendar.Zone).Format(time.DateOnly) }

// offered are the permissions that the person can choose. A service token is
// made by an administrator, who may do everything.
func (r *request) offered(area tokenArea) []model.Permission {
	if area.Admin {
		return model.Permissions
	}
	return model.PermissionsOf(r.user)
}

// readTokenInput reads the form. A level stands for its permissions. Single ones
// count if the level is "custom" or missing, and sensitive ones always.
func (r *request) readTokenInput(area tokenArea) tokenInput {
	input := tokenInput{Name: r.PostFormValue("name"), Description: r.PostFormValue("description"), HRConfirmation: area.Admin && r.PostFormValue("hrConfirmation") == "true",
		CaseType: r.PostFormValue("caseType"), Departments: r.PostForm["department"], Lanes: r.PostForm["lane"], OnlyAssigned: r.PostFormValue("onlyAssigned") == "true",
		AllowedFrom: r.PostFormValue("allowedFrom"), DeniedFrom: r.PostFormValue("deniedFrom"), PerMinute: strings.TrimSpace(r.PostFormValue("requestsPerMinute")),
		Days: r.PostFormValue("days"), From: r.PostFormValue("validFrom"), Until: r.PostFormValue("validUntil")}
	for _, resource := range model.Resources {
		level := model.Level(r.PostFormValue(levelField + resource.Key))
		byLevel := level == model.LevelNone || level == model.LevelRead || level == model.LevelWrite
		if byLevel {
			input.Permissions = append(input.Permissions, resource.Offers(level, r.offered(area))...)
		}
		for _, action := range resource.Actions {
			if (!byLevel || action.Level == model.LevelSensitive) && r.PostFormValue(permissionField+string(action.Permission)) == "true" {
				input.Permissions = append(input.Permissions, action.Permission)
			}
		}
	}
	return input
}

// tokenFrom makes a token from the input. The service checks the values.
func (r *request) tokenFrom(area tokenArea, hand tokenInHand, input tokenInput) (token model.APIToken, err error) {
	token = hand.Token.APIToken
	if token.ID == 0 {
		token.Kind = model.PersonalToken
		if area.Admin {
			token.Kind = model.ServiceToken
		}
	}
	token.Name, token.Description, token.Permissions, token.HRConfirmation = input.Name, input.Description, input.Permissions, input.HRConfirmation
	token.AllowedFrom = strings.Fields(input.AllowedFrom)
	limits := model.Restrictions{OnlyAssigned: input.OnlyAssigned, DeniedFrom: strings.Fields(input.DeniedFrom)}
	if input.CaseType != allCases {
		limits.CaseType = model.CaseType(input.CaseType)
	}
	for _, lane := range input.Lanes {
		limits.Lanes = append(limits.Lanes, model.Role(lane))
	}
	if input.PerMinute != "" {
		if limits.PerMinute, err = strconv.Atoi(input.PerMinute); err != nil || limits.PerMinute < 1 {
			return token, &accounts.TokenError{Field: model.LimitRequests, Message: texts.TokenRequestsRule}
		}
	}
	if limits.Departments, err = r.server.Accounts.DepartmentIDs(r.Context(), input.Departments); err != nil {
		return token, err
	}
	token.Restrictions = limits
	return token, r.setTimes(&token, input)
}

// setTimes counts whole days in Swiss time. A token without a chosen start works at once.
func (r *request) setTimes(token *model.APIToken, input tokenInput) error {
	now := r.server.Tickets.Now()
	start := now
	switch {
	case input.From == "":
		token.ValidFrom = time.Time{}
	case !token.ValidFrom.IsZero() && dateOf(token.ValidFrom) == input.From: // unchanged, also with a time of day
	default:
		day, err := time.ParseInLocation(time.DateOnly, input.From, calendar.Zone)
		if err != nil {
			return &accounts.TokenError{Field: "validFrom", Message: texts.TokenDateRule}
		}
		token.ValidFrom = day.UTC()
	}
	if token.ValidFrom.After(now) {
		start = token.ValidFrom
	}
	switch input.Days {
	case sameEnd:
	case noEnd:
		token.ExpiresAt = time.Time{}
	case oneHour:
		token.ExpiresAt = start.Add(time.Hour)
	case untilDate:
		day, err := time.ParseInLocation(time.DateOnly, input.Until, calendar.Zone)
		if err != nil {
			return &accounts.TokenError{Field: "validUntil", Message: texts.TokenDateRule}
		}
		token.ExpiresAt = day.AddDate(0, 0, 1).Add(-time.Second).UTC() // the whole day
	default:
		days, _ := strconv.Atoi(input.Days) // 0 is refused
		if _, err := r.server.Accounts.EndAfter(days); err != nil {
			return err
		}
		token.ExpiresAt = start.AddDate(0, 0, days)
	}
	return nil
}

type tokenFormData struct {
	tokenArea
	tokenInHand
	About, Requests, Times form
	Groups                 []permissionGroup
	Sensitive              []permissionChoice
	CaseTypes              form
	Lanes, Departments     []choice
	OnlyAssigned           bool
}

type choice struct {
	Value, Label string
	Chosen       bool
}

type permissionGroup struct {
	Label texts.Text
	Rows  []permissionRow
}

// permissionRow is one resource with its levels and its single actions.
type permissionRow struct {
	Key     string
	Label   texts.Text
	Level   model.Level
	Levels  []levelChoice
	Actions []permissionChoice
	Reason  string // why nothing can be chosen
}

type levelChoice struct {
	Level   model.Level
	Exists  bool
	Enabled bool
}

type permissionChoice struct {
	Permission model.Permission
	Label      texts.Phrase
	Level      model.Level
	Chosen     bool
	Reason     string // why it cannot be chosen
}

func permissionName(permission model.Permission) texts.Phrase {
	return texts.PermissionPrefix.With(resourceLabel(permission), permission.Label())
}

func resourceLabel(permission model.Permission) texts.Text {
	resource, _ := model.FindResource(permission.Resource())
	return resource.Label()
}

func (r *request) rolesNeeded(roles []model.Role) string {
	names := make([]string, len(roles))
	for i, role := range roles {
		names[i] = role.Label().In(r.lang())
	}
	return texts.TokenRolesNeeded.With(strings.Join(names, ", ")).In(r.lang())
}

// permissionTable lays out all permissions. What the person may not do stays
// visible, with the reason.
func (r *request) permissionTable(area tokenArea, chosen []model.Permission) (groups []permissionGroup, sensitive []permissionChoice) {
	offered := r.offered(area)
	for _, resource := range model.Resources {
		row := permissionRow{Key: resource.Key, Label: resource.Label(), Level: resource.LevelOf(chosen, offered)}
		for _, action := range resource.Actions {
			entry := permissionChoice{action.Permission, action.Permission.Label(), action.Level, slices.Contains(chosen, action.Permission), ""}
			if !slices.Contains(offered, action.Permission) {
				entry.Reason = r.rolesNeeded(action.Roles)
			}
			if action.Level == model.LevelSensitive {
				entry.Label = permissionName(action.Permission)
				sensitive = append(sensitive, entry)
			} else {
				row.Actions = append(row.Actions, entry)
			}
		}
		if len(row.Actions) == 0 {
			continue
		}
		exist, enabled := resource.Levels(model.Permissions), resource.Levels(offered)
		for _, level := range []model.Level{model.LevelNone, model.LevelRead, model.LevelWrite, model.LevelCustom} {
			always := level == model.LevelNone || level == model.LevelCustom
			row.Levels = append(row.Levels, levelChoice{level, always || slices.Contains(exist, level), level == model.LevelNone || len(enabled) > 0 && (always || slices.Contains(enabled, level))})
		}
		if len(enabled) == 0 {
			row.Reason = row.Actions[0].Reason
		}
		if len(groups) == 0 || groups[len(groups)-1].Label != resource.GroupLabel() {
			groups = append(groups, permissionGroup{Label: resource.GroupLabel()})
		}
		last := &groups[len(groups)-1]
		last.Rows = append(last.Rows, row)
	}
	return groups, sensitive
}

func (r *request) showTokenForm(area tokenArea, status int, hand tokenInHand, input tokenInput, problem *accounts.TokenError) error {
	l := r.lang()
	options, err := r.server.Accounts.TokenOptions(r.Context())
	if err != nil {
		return err
	}
	data := tokenFormData{tokenArea: area, tokenInHand: hand, OnlyAssigned: input.OnlyAssigned}
	data.Groups, data.Sensitive = r.permissionTable(area, input.Permissions)
	for _, lane := range model.LimitedLanes {
		data.Lanes = append(data.Lanes, choice{string(lane), lane.Label().In(l), slices.Contains(input.Lanes, string(lane))})
	}
	for _, name := range options.Departments {
		data.Departments = append(data.Departments, choice{name, name, slices.Contains(input.Departments, name)})
	}
	data.About.Fields = []tickets.Field{
		{Name: "name", Label: texts.TokenNameLabel.In(l), Kind: tickets.TextField, Required: true, MaxLength: 60, Help: texts.TokenNameHelp.In(l), Value: input.Name},
		{Name: "description", Label: texts.TokenDescriptionLabel.In(l), Kind: tickets.TextField, MaxLength: 200, Value: input.Description},
	}
	data.CaseTypes.Fields = []tickets.Field{{Name: "caseType", Label: texts.TokenCaseTypeLabel.In(l), Kind: tickets.SelectField, Required: true, Value: input.CaseType, Options: []tickets.Option{
		{Value: allCases, Label: texts.TokenAllCases.In(l)}, {Value: string(model.Onboarding), Label: model.Onboarding.Label().In(l)}, {Value: string(model.Offboarding), Label: model.Offboarding.Label().In(l)}}}}
	data.Requests.Fields = []tickets.Field{
		{Name: "allowedFrom", Label: texts.TokenFromLabel.In(l), Kind: tickets.LongField, Help: texts.TokenFromHelp.In(l), Value: input.AllowedFrom},
		{Name: "deniedFrom", Label: texts.TokenDeniedLabel.In(l), Kind: tickets.LongField, Help: texts.TokenDeniedHelp.In(l), Value: input.DeniedFrom},
		{Name: model.LimitRequests, Label: texts.TokenRequestsLabel.In(l), Kind: tickets.NumberField, Max: options.PerMinute, Help: texts.TokenRequestsHelp.With(options.PerMinute).In(l), Value: input.PerMinute},
	}
	if area.Admin {
		data.Requests.Fields = append(data.Requests.Fields, tickets.Field{Name: "hrConfirmation", Label: texts.TokenConfirmLabel.In(l), Kind: tickets.SwitchField, Help: texts.TokenConfirmHelp.In(l), Value: strconv.FormatBool(input.HRConfirmation)})
	}
	data.Times.Fields = []tickets.Field{
		{Name: "days", Label: texts.TokenDaysLabel.In(l), Kind: tickets.SelectField, Required: true, Value: input.Days, Help: texts.TokenDaysHelp.In(l), Options: r.validities(hand, options.Endless)},
		{Name: "validUntil", Label: texts.TokenUntilLabel.In(l), Kind: tickets.DateField, Value: input.Until, Help: texts.TokenUntilHelp.In(l)},
		{Name: "validFrom", Label: texts.TokenStartLabel.In(l), Kind: tickets.DateField, Value: input.From, Help: texts.TokenStartHelp.In(l)},
	}
	if problem != nil {
		data.About.Error = problem.In(l)
		field := problem.Field
		switch field {
		case model.LimitAddresses:
			field = "allowedFrom"
		case model.LimitUntil:
			if field = "days"; input.Days == untilDate {
				field = "validUntil"
			}
		}
		for _, part := range []*form{&data.About, &data.CaseTypes, &data.Requests, &data.Times} {
			part.ErrorField = field
		}
	}
	return r.showTokenPage(area, status, "tokenform", data)
}

func (r *request) validities(hand tokenInHand, endless bool) (options []tickets.Option) {
	l := r.lang()
	add := func(value string, label texts.Phrase) {
		options = append(options, tickets.Option{Value: value, Label: label.In(l)})
	}
	if token := hand.Token; token.ID != 0 && token.ExpiresAt.IsZero() {
		add(sameEnd, texts.TokenKeepEndless)
	} else if token.ID != 0 {
		add(sameEnd, texts.TokenKeepEnd.With(l.Moment(token.ExpiresAt.In(calendar.Zone))))
	}
	add(oneHour, texts.TokenOneHour)
	for _, days := range []int{7, 30, 90, 365} {
		add(strconv.Itoa(days), texts.TokenDays.With(days))
	}
	add(untilDate, texts.TokenOwnDate)
	if endless {
		add(noEnd, texts.TokenWithoutEnd)
	}
	return options
}

// Hidden lists the input as fields of a form that nobody sees.
func (i tokenInput) Hidden() (fields []choice) {
	add := func(name, value string) {
		if value != "" {
			fields = append(fields, choice{Value: name, Label: value})
		}
	}
	yes := func(name string, chosen bool) {
		if chosen {
			add(name, "true")
		}
	}
	add("name", i.Name)
	add("description", i.Description)
	for _, permission := range i.Permissions {
		add(permissionField+string(permission), "true")
	}
	yes("hrConfirmation", i.HRConfirmation)
	add("caseType", i.CaseType)
	for _, name := range i.Departments {
		add("department", name)
	}
	for _, lane := range i.Lanes {
		add("lane", lane)
	}
	yes("onlyAssigned", i.OnlyAssigned)
	add("allowedFrom", i.AllowedFrom)
	add("deniedFrom", i.DeniedFrom)
	add(model.LimitRequests, i.PerMinute)
	add("days", i.Days)
	add("validFrom", i.From)
	add("validUntil", i.Until)
	return fields
}
