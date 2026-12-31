package tickets

import (
	"slices"
	"strconv"
	"strings"

	"github.com/ItzEmoji/onboarding-surwerk/internal/iban"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

// Detail is a read-only line on a ticket.
type Detail struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// task says what people do in one step: the text, the inputs, the additional
// information and what completing the ticket changes.
type task struct {
	role        model.Role
	instruction string
	fields      func(*work) ([]Field, error)
	details     func(*work) ([]Detail, error)
	apply       func(*work, map[string]string) error
}

// only returns the same fields for every ticket. Each caller gets a copy,
// because it fills in the values of its own ticket.
func only(fields ...Field) func(*work) ([]Field, error) {
	return func(*work) ([]Field, error) { return slices.Clone(fields), nil }
}

// tasks contains every step that people do, with the BPMN ID as key.
//
// It is a function, as all definitions with texts, because every person can use
// another language.
func tasks(l texts.Language) map[string]task {
	return map[string]task{
		"T_Stamm": {role: model.RoleHR,
			instruction: texts.DoMasterData.In(l),
			fields:      func(w *work) ([]Field, error) { return masterFields(w.Tx, w.today(), l) }, apply: (*work).applyMaster},
		"T_Rolle": {role: model.RoleSupervisor,
			instruction: texts.DoRoleProfile.In(l),
			fields: func(w *work) ([]Field, error) {
				profiles, err := w.Tx.RoleProfiles.Find(store.Eq{"active": true})
				return []Field{{Name: "roleProfile", Label: texts.RoleProfile.In(l), Kind: SelectField, Required: true,
					Options: options(profiles, func(p model.RoleProfile) (string, string, bool) {
						label := p.Name
						if p.NeedsTraining() {
							label = texts.ProfileOnlyDevelopment.With(p.Name).In(l)
						}
						return p.Name, label, true
					})}}, err
			}, apply: (*work).applyProfile},
		"T_Einf": {role: model.RoleSupervisor,
			instruction: texts.DoBuddy.In(l),
			fields: func(w *work) ([]Field, error) {
				users, err := userOptions(w.Tx, "", l)
				return []Field{{Name: "introducer", Label: texts.OnboardingBuddy.In(l), Kind: SelectField, Required: true, Options: users}}, err
			},
			apply: func(w *work, values map[string]string) error {
				user, err := findUser(w.Tx, values["introducer"])
				w.employee.IntroducerID = user.ID
				return err
			}},
		"T_NDA": {role: model.RoleDevelopment,
			instruction: texts.DoNDA.In(l),
			fields: func(w *work) ([]Field, error) {
				return []Field{pastField("ndaDate", texts.SignedOn.In(l), w.today())}, nil
			},
			apply: func(w *work, values map[string]string) error {
				w.employee.NDADate = model.Date(values["ndaDate"])
				return nil
			}},
		"T_HV": {role: model.RoleDevelopment,
			instruction: texts.DoTraining.In(l),
			fields: func(w *work) ([]Field, error) {
				return []Field{pastField("trainingDate", texts.TrainedOn.In(l), w.today()),
					PersonField("trainingBy", texts.TrainedBy, l)}, nil
			},
			apply: func(w *work, values map[string]string) error {
				w.employee.TrainingDate = model.Date(values["trainingDate"])
				w.employee.TrainingBy = values["trainingBy"]
				return nil
			}},
		"T_Badge": {role: model.RoleFacility,
			instruction: texts.DoBadge.In(l),
			fields:      only(confirm(texts.BadgeDone.In(l))), details: (*work).badgeDetails},
		"T_Kaffee": {role: model.RoleFacility,
			instruction: texts.DoCoffee.In(l),
			fields: only(ShortField("workplace", texts.Workplace, texts.WorkplaceHelp, l),
				confirm(texts.CoffeeDone.In(l))),
			apply: func(w *work, values map[string]string) error {
				w.employee.Workplace = values["workplace"]
				return nil
			}},
		"T_Budget": {role: model.RoleFinance,
			instruction: texts.DoBudget.In(l),
			fields:      only(Field{Name: "amount", Label: texts.AmountCHF.In(l), Kind: NumberField, Required: true, Max: 100000}),
			details: func(w *work) ([]Detail, error) {
				missing, err := w.missingDevices()
				return []Detail{{texts.ToOrder.In(l), joinKinds(missing, l)}}, err
			}},
		"I_Lieferung": {role: model.RoleIT,
			instruction: texts.DoDelivery.In(l),
			fields:      (*work).deliveryFields, apply: (*work).applyDelivery},
		"T_Aufsetzen": {role: model.RoleIT,
			instruction: texts.DoSetUp.In(l),
			fields:      only(confirm(texts.SetUpDone.In(l))), details: (*work).setupDetails},
		"T_KST": {role: model.RoleFinance,
			instruction: texts.DoCostCentre.In(l),
			fields: func(w *work) ([]Field, error) {
				centers, err := w.Tx.CostCenters.Find(store.Eq{"active": true})
				return []Field{{Name: "costCenter", Label: texts.CostCentre.In(l), Kind: SelectField, Required: true,
					Options: options(centers, func(c model.CostCenter) (string, string, bool) { return c.Number, c.Number + " " + c.Name, true })}}, err
			},
			apply: func(w *work, values map[string]string) error {
				center, err := store.One(w.Tx.CostCenters, store.Eq{"number": values["costCenter"]})
				w.employee.CostCenterID = center.ID
				return err
			}},
		"I_IBAN": {role: model.RoleFinance,
			instruction: texts.DoIBAN.In(l),
			fields:      only(Field{Name: "iban", Label: texts.SalaryIBAN.In(l), Kind: TextField, Required: true}),
			apply: func(w *work, values map[string]string) error {
				w.employee.IBAN = iban.Normalize(values["iban"])
				return w.Log("I_IBAN", texts.LogIBANEntered, iban.Mask(w.employee.IBAN))
			}},
		"T_Konten": {role: model.RoleFinance,
			instruction: texts.DoAccounts.In(l),
			fields:      only(confirm(texts.AccountsDone.In(l))),
			details: func(w *work) ([]Detail, error) {
				return w.costCenterDetail()
			}},
		"T_Personal": {role: model.RoleIT,
			instruction: texts.DoPersonalise.In(l),
			fields:      only(confirm(texts.PersonaliseDone.In(l))),
			details:     (*work).handoverDetails, apply: (*work).applyHandover},
		"T_Begr": {role: model.RoleIntroducer,
			instruction: texts.DoWelcome.In(l),
			fields:      only(confirm(texts.WelcomeDone.In(l))),
			details: func(w *work) ([]Detail, error) {
				return []Detail{{texts.Workplace.In(l), w.employee.Workplace}}, nil
			}},

		"T2_Datum": {role: model.RoleHR,
			instruction: texts.DoExitDates.In(l),
			fields:      func(w *work) ([]Field, error) { return dateFields(w.today(), l), nil }, apply: (*work).applyDates},
		"T2_Fin": {role: model.RoleFinance,
			instruction: texts.DoSettlement.In(l),
			fields:      only(confirm(texts.SettlementDone.In(l))),
			details: func(w *work) ([]Detail, error) {
				return w.costCenterDetail()
			}},
		"T2_Ablauf": {role: model.RoleFacility,
			instruction: texts.DoBadgeExpiry.In(l),
			fields:      only(confirm(texts.BadgeExpiryDone.In(l)))},
		"T2_Einzug": {role: model.RoleFacility,
			instruction: texts.DoCollect.In(l),
			fields:      only(confirm(texts.CollectDone.In(l))),
			details: func(w *work) ([]Detail, error) {
				return []Detail{{texts.Workplace.In(l), w.employee.Workplace}}, nil
			},
			apply: func(w *work, _ map[string]string) error {
				w.employee.Workplace = ""
				return nil
			}},
		"T2_Geraete": {role: model.RoleIT,
			instruction: texts.DoTakeBack.In(l),
			fields:      only(confirm(texts.TakeBackDone.In(l))),
			details:     (*work).deviceDetails,
			apply: func(w *work, _ map[string]string) error {
				return w.moveDevices(model.DeviceIssued, model.DeviceInStock)
			}},
	}
}

func (w *work) applyMaster(values map[string]string) error {
	if err := w.fillMaster(values); err != nil {
		return err
	}
	return w.Log("T_Stamm", texts.LogMasterData)
}

// fillMaster copies the values into the employee. Starting a case also calls it
// with incomplete values, so unknown names are skipped.
func (w *work) fillMaster(values map[string]string) error {
	e := &w.employee
	e.FirstName, e.LastName = values["firstName"], values["lastName"]
	e.Function, e.EntryDate = values["function"], model.Date(values["entryDate"])
	e.Workload, _ = strconv.Atoi(values["workload"])
	if department, err := store.One(w.Tx.Departments, store.Eq{"name": values["department"]}); err == nil {
		e.DepartmentID = department.ID
	}
	if location, err := store.One(w.Tx.Locations, store.Eq{"name": values["location"]}); err == nil {
		e.LocationID = location.ID
	}
	if supervisor, err := findUser(w.Tx, values["supervisor"]); err == nil && supervisor.Has(model.RoleSupervisor) {
		e.SupervisorID = supervisor.ID
	}
	number := iban.Normalize(values["iban"])
	if number == "" || number == e.IBAN {
		return nil
	}
	e.IBAN = number
	return w.checkIBAN("T_Stamm")
}

// checkIBAN sets or clears the flag and writes the result into the history.
func (w *work) checkIBAN(element string) error {
	err := iban.Check(w.employee.IBAN)
	w.employee.IBANInvalid = err != nil
	if err != nil {
		return w.Log(element, texts.LogIBANFailed, iban.Mask(w.employee.IBAN), err)
	}
	return w.Log(element, texts.LogIBANPassed, iban.Mask(w.employee.IBAN))
}

// applyProfile rejects a profile whose access needs the training that only
// people in Development receive.
func (w *work) applyProfile(values map[string]string) error {
	profile, err := store.One(w.Tx.RoleProfiles, store.Eq{"name": values["roleProfile"]})
	if err != nil {
		return err
	}
	department, err := w.Tx.Departments.Get(w.employee.DepartmentID)
	if err != nil {
		return err
	}
	if profile.NeedsTraining() && !department.IsDevelopment {
		return invalidField("roleProfile", texts.ProfileNotAllowed, profile.Name)
	}
	w.employee.RoleProfileID = profile.ID
	return w.Log("T_Rolle", texts.LogProfile, profile.Name)
}

func (w *work) applyDates(values map[string]string) error {
	exit, last := model.Date(values["exitDate"]), model.Date(values["lastWorkDay"])
	if last > exit {
		return invalidField("lastWorkDay", texts.LastDayAfterExit)
	}
	if last < w.employee.EntryDate {
		return invalidField("lastWorkDay", texts.LastDayBeforeStart, w.employee.EntryDate)
	}
	w.Case.ExitDate, w.Case.LastWorkDay = exit, last
	return w.Log("T2_Datum", texts.LogExit, exit, last)
}

// profile returns the chosen role profile; ok is false before T_Rolle.
func (w *work) profile() (profile model.RoleProfile, ok bool, err error) {
	if w.employee.RoleProfileID == 0 {
		return profile, false, nil
	}
	profile, err = w.Tx.RoleProfiles.Get(w.employee.RoleProfileID)
	return profile, err == nil, err
}

func (w *work) badgeDetails() ([]Detail, error) {
	profile, _, err := w.profile()
	if err != nil {
		return nil, err
	}
	location, err := w.Tx.Locations.Get(w.employee.LocationID)
	if err != nil {
		return nil, err
	}
	// The rule is checked again here: without training the access does not get
	// on the badge, whatever way the case took.
	restricted := func(granted bool) string {
		switch {
		case !granted:
			return texts.No.In(w.lang)
		case !w.employee.Trained():
			return texts.AccessLocked.In(w.lang)
		}
		return texts.Yes.In(w.lang)
	}
	charging := texts.No.In(w.lang)
	if profile.ChargingStation {
		charging = texts.Yes.In(w.lang)
	}
	return []Detail{
		{texts.LocationAccess.In(w.lang), location.Name},
		{texts.Floors.In(w.lang), orNone(profile.Floors, w.lang)},
		{texts.Workshop.In(w.lang), restricted(profile.Workshop)},
		{texts.HighVoltageArea.In(w.lang), restricted(profile.HighVoltage)},
		{texts.ChargingStation.In(w.lang), charging},
	}, nil
}

func (w *work) setupDetails() ([]Detail, error) {
	details, err := w.deviceDetails()
	if err != nil {
		return nil, err
	}
	profile, chosen, err := w.profile()
	software := texts.ProfileOpen.In(w.lang)
	if chosen {
		software = orNone(profile.Software, w.lang)
	}
	return append(details, Detail{texts.Software.In(w.lang), software}), err
}

func (w *work) handoverDetails() ([]Detail, error) {
	details, err := w.setupDetails()
	return append(details, Detail{texts.LoginName.In(w.lang), w.employee.Login}, Detail{texts.SimulatedMailbox.In(w.lang), w.employee.Mail}), err
}

func (w *work) applyHandover(map[string]string) error {
	w.employee.InitialPassword = ""
	return w.moveDevices(model.DeviceReserved, model.DeviceIssued)
}

func (w *work) costCenterDetail() ([]Detail, error) {
	if w.employee.CostCenterID == 0 {
		return nil, nil
	}
	center, err := w.Tx.CostCenters.Get(w.employee.CostCenterID)
	return []Detail{{texts.CostCentre.In(w.lang), center.Number + " " + center.Name}}, err
}

func orNone(items []string, l texts.Language) string {
	if len(items) == 0 {
		return texts.None.In(l)
	}
	return strings.Join(items, ", ")
}

// Devices

// lockInventory makes cases that need devices wait for each other, so that two
// of them cannot reserve the same one.
func (w *work) lockInventory() error {
	_, err := w.Tx.Next("lock:inventory")
	return err
}

func (w *work) devices() ([]model.Device, error) {
	return w.Tx.Devices.Find(store.Eq{"employee_id": w.employee.ID})
}

func (w *work) deviceDetails() ([]Detail, error) {
	devices, err := w.devices()
	var details []Detail
	for _, device := range devices {
		details = append(details, Detail{device.Kind.Label().In(w.lang), texts.DeviceWithSerial.With(device.Model, device.Serial).In(w.lang)})
	}
	if len(details) == 0 {
		details = []Detail{{texts.Devices.In(w.lang), texts.NoDevices.In(w.lang)}}
	}
	return details, err
}

func (w *work) missingDevices() ([]model.DeviceKind, error) {
	devices, err := w.devices()
	present := map[model.DeviceKind]bool{}
	for _, device := range devices {
		present[device.Kind] = true
	}
	var missing []model.DeviceKind
	for _, kind := range model.DeviceKinds {
		if !present[kind] {
			missing = append(missing, kind)
		}
	}
	return missing, err
}

func joinKinds(kinds []model.DeviceKind, l texts.Language) string {
	var names []string
	for _, kind := range kinds {
		names = append(names, "1 × "+kind.Label().In(l))
	}
	return orNone(names, l)
}

// reserveFromStock takes one device of every missing kind, if there is one.
func (w *work) reserveFromStock() error {
	if err := w.lockInventory(); err != nil {
		return err
	}
	missing, err := w.missingDevices()
	if err != nil {
		return err
	}
	for _, kind := range missing {
		stock, err := w.Tx.Devices.Find(store.Eq{"kind": kind, "status": model.DeviceInStock})
		if err != nil {
			return err
		}
		if len(stock) == 0 {
			if err := w.Log("T_Lager", texts.LogNoStock, kind.Label()); err != nil {
				return err
			}
			continue
		}
		device := stock[0]
		device.Status, device.EmployeeID = model.DeviceReserved, w.employee.ID
		if err := w.Tx.Devices.Update(device); err != nil {
			return err
		}
		if err := w.Log("T_Lager", texts.LogReserved, kind.Label(), device.Model, device.Serial); err != nil {
			return err
		}
	}
	return nil
}

func (w *work) moveDevices(from, to model.DeviceStatus) error {
	if err := w.lockInventory(); err != nil {
		return err
	}
	devices, err := w.devices()
	if err != nil {
		return err
	}
	for _, device := range devices {
		if device.Status != from {
			continue
		}
		device.Status = to
		if to == model.DeviceInStock {
			device.EmployeeID = 0
		}
		if err := w.Tx.Devices.Update(device); err != nil {
			return err
		}
		if err := w.Log("", texts.LogDeviceState, device.Kind.Label(), device.Model, device.Serial, to.Label()); err != nil {
			return err
		}
	}
	return nil
}

// deviceField returns the names of the two inputs for a kind of device.
func deviceField(kind model.DeviceKind) (modelName, serialName string) {
	if kind == model.Laptop {
		return "laptopModel", "laptopSerial"
	}
	return "phoneModel", "phoneSerial"
}

func (w *work) deliveryFields() ([]Field, error) {
	missing, err := w.missingDevices()
	var fields []Field
	for _, kind := range missing {
		modelName, serialName := deviceField(kind)
		fields = append(fields,
			ShortField(modelName, texts.ModelSuffix.With(kind.Label()), texts.DeviceModelHelp, w.lang),
			SerialField(serialName, texts.SerialSuffix.With(kind.Label()), w.lang))
	}
	return fields, err
}

func (w *work) applyDelivery(values map[string]string) error {
	missing, err := w.missingDevices()
	if err != nil {
		return err
	}
	for _, kind := range missing {
		modelName, serialName := deviceField(kind)
		// Look first: after a failed insert the transaction could not go on.
		if existing, err := w.Tx.Devices.Find(store.Eq{"serial": values[serialName]}); err != nil {
			return err
		} else if len(existing) > 0 {
			return invalidField(serialName, texts.SerialExists, values[serialName])
		}
		device := model.Device{Kind: kind, Model: values[modelName], Serial: values[serialName],
			Status: model.DeviceReserved, EmployeeID: w.employee.ID}
		if err := w.Tx.Devices.Insert(&device); err != nil {
			return err
		}
		if err := w.Log("I_Lieferung", texts.LogDelivered, kind.Label(), device.Model, device.Serial); err != nil {
			return err
		}
	}
	return nil
}

// Teams lists the roles that receive tickets. The person who introduces a new
// employee is chosen in each case and is no team.
func Teams() (roles []model.Role) {
	for _, role := range model.AssignableRoles {
		for _, task := range tasks(texts.English) {
			if task.role == role {
				roles = append(roles, role)
				break
			}
		}
	}
	return roles
}
