package tickets

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/ItzEmoji/onboarding-surwerk/internal/iban"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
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
var tasks = map[string]task{
	"T_Stamm": {role: model.RoleHR,
		instruction: "Erfassen Sie alle Stammdaten vollständig. Sie werden nur hier eingegeben und an alle weiteren Schritte übergeben.",
		fields:      func(w *work) ([]Field, error) { return masterFields(w.Tx, w.today()) }, apply: (*work).applyMaster},
	"T_Rolle": {role: model.RoleSupervisor,
		instruction: "Wählen Sie das Rollenprofil. Es bestimmt Rechte, Software und Zutritte.",
		fields: func(w *work) ([]Field, error) {
			profiles, err := w.Tx.RoleProfiles.Find(store.Eq{"active": true})
			return []Field{{Name: "roleProfile", Label: "Rollenprofil", Kind: SelectField, Required: true,
				Options: options(profiles, func(p model.RoleProfile) (string, string, bool) {
					label := p.Name
					if p.NeedsTraining() {
						label += " (nur Entwicklung, mit Hochvolt-Unterweisung)"
					}
					return p.Name, label, true
				})}}, err
		}, apply: (*work).applyProfile},
	"T_Einf": {role: model.RoleSupervisor,
		instruction: "Bestimmen Sie, wer die neue Person am ersten Arbeitstag begrüsst und einführt.",
		fields: func(w *work) ([]Field, error) {
			users, err := userOptions(w.Tx, "")
			return []Field{{Name: "introducer", Label: "Einführungsperson", Kind: SelectField, Required: true, Options: users}}, err
		},
		apply: func(w *work, values map[string]string) error {
			user, err := store.One(w.Tx.Users, store.Eq{"username": values["introducer"]})
			w.employee.IntroducerID = user.ID
			return err
		}},
	"T_NDA": {role: model.RoleDevelopment,
		instruction: "Lassen Sie die Geheimhaltungsvereinbarung unterzeichnen und erfassen Sie das Datum der Unterschrift.",
		fields: func(w *work) ([]Field, error) {
			return []Field{pastField("ndaDate", "Unterzeichnet am", w.today())}, nil
		},
		apply: func(w *work, values map[string]string) error {
			w.employee.NDADate = model.Date(values["ndaDate"])
			return nil
		}},
	"T_HV": {role: model.RoleDevelopment,
		instruction: "Führen Sie die Hochvolt-Sicherheitsunterweisung durch. Ohne diese Bestätigung gibt es keinen Zutritt zum Hochvoltbereich.",
		fields: func(w *work) ([]Field, error) {
			return []Field{pastField("trainingDate", "Unterweisung durchgeführt am", w.today()),
				PersonField("trainingBy", "Durchgeführt von")}, nil
		},
		apply: func(w *work, values map[string]string) error {
			w.employee.TrainingDate = model.Date(values["trainingDate"])
			w.employee.TrainingBy = values["trainingBy"]
			return nil
		}},
	"T_Badge": {role: model.RoleFacility,
		instruction: "Programmieren Sie den Badge am Badge-Rechner genau mit diesen Zutritten. Der Rechner hat kein Netzwerk, übertragen Sie die Angaben von Hand.",
		fields:      only(confirm("Der Badge ist mit den aufgeführten Zutritten programmiert")), details: (*work).badgeDetails},
	"T_Kaffee": {role: model.RoleFacility,
		instruction: "Aktivieren Sie das Kaffeeguthaben und weisen Sie einen Arbeitsplatz zu.",
		fields: only(ShortField("workplace", "Arbeitsplatz", "z. B. 2. OG, Platz 14"),
			confirm("Das Kaffeeguthaben ist aktiviert")),
		apply: func(w *work, values map[string]string) error {
			w.employee.Workplace = values["workplace"]
			return nil
		}},
	"T_Budget": {role: model.RoleFinance,
		instruction: "Geben Sie das Budget für die fehlenden Geräte frei. Danach wird automatisch bestellt.",
		fields:      only(Field{Name: "amount", Label: "Betrag in CHF", Kind: NumberField, Required: true, Max: 100000}),
		details: func(w *work) ([]Detail, error) {
			missing, err := w.missingDevices()
			return []Detail{{"Zu bestellen", joinKinds(missing)}}, err
		}},
	"I_Lieferung": {role: model.RoleIT,
		instruction: "Die Bestellung ist unterwegs. Erfassen Sie den Wareneingang, sobald die Geräte eingetroffen sind. Sie werden ins Inventar aufgenommen und für diese Person reserviert.",
		fields:      (*work).deliveryFields, apply: (*work).applyDelivery},
	"T_Aufsetzen": {role: model.RoleIT,
		instruction: "Setzen Sie die Geräte auf und installieren Sie die Software.",
		fields:      only(confirm("Laptop und Mobiltelefon sind aufgesetzt")), details: (*work).setupDetails},
	"T_KST": {role: model.RoleFinance,
		instruction: "Weisen Sie die Kostenstelle zu.",
		fields: func(w *work) ([]Field, error) {
			centers, err := w.Tx.CostCenters.Find(store.Eq{"active": true})
			return []Field{{Name: "costCenter", Label: "Kostenstelle", Kind: SelectField, Required: true,
				Options: options(centers, func(c model.CostCenter) (string, string, bool) { return c.Number, c.Number + " " + c.Name, true })}}, err
		},
		apply: func(w *work, values map[string]string) error {
			center, err := store.One(w.Tx.CostCenters, store.Eq{"number": values["costCenter"]})
			w.employee.CostCenterID = center.ID
			return err
		}},
	"I_IBAN": {role: model.RoleFinance,
		instruction: "Die IBAN fehlt oder hat die Prüfung nicht bestanden. Klären Sie die Nummer und erfassen Sie sie hier. Sie wird danach erneut geprüft.",
		fields:      only(Field{Name: "iban", Label: "IBAN des Lohnkontos", Kind: TextField, Required: true}),
		apply: func(w *work, values map[string]string) error {
			w.employee.IBAN = iban.Normalize(values["iban"])
			return w.Log("I_IBAN", "IBAN erfasst: %s", iban.Mask(w.employee.IBAN))
		}},
	"T_Konten": {role: model.RoleFinance,
		instruction: "Eröffnen Sie im ERP das Lohn- und das Spesenkonto. Das ERP ist nicht angebunden, bestätigen Sie die Eröffnung hier.",
		fields:      only(confirm("Lohn- und Spesenkonto sind eröffnet")),
		details: func(w *work) ([]Detail, error) {
			return w.costCenterDetail()
		}},
	"T_Personal": {role: model.RoleIT,
		instruction: "Personalisieren Sie die Geräte mit dem AD-Konto und machen Sie sie übergabebereit.",
		fields:      only(confirm("Die Geräte sind personalisiert und übergabebereit")),
		details:     (*work).handoverDetails, apply: (*work).applyHandover},
	"T_Begr": {role: model.RoleIntroducer,
		instruction: "Begrüssen Sie die neue Person und führen Sie sie in den Betrieb ein.",
		fields:      only(confirm("Begrüssung und Einführung sind erfolgt")),
		details: func(w *work) ([]Detail, error) {
			return []Detail{{"Arbeitsplatz", w.employee.Workplace}}, nil
		}},

	"T2_Datum": {role: model.RoleHR,
		instruction: "Erfassen Sie das Austrittsdatum und den letzten Arbeitstag.",
		fields:      func(w *work) ([]Field, error) { return dateFields(w.today()), nil }, apply: (*work).applyDates},
	"T2_Fin": {role: model.RoleFinance,
		instruction: "Erstellen Sie die Schlussabrechnung und schliessen Sie das Spesenkonto.",
		fields:      only(confirm("Schlussabrechnung ist erstellt, Spesenkonto ist geschlossen")),
		details: func(w *work) ([]Detail, error) {
			return w.costCenterDetail()
		}},
	"T2_Ablauf": {role: model.RoleFacility,
		instruction: "Setzen Sie am Badge-Rechner das Ablaufdatum des Badges auf den letzten Arbeitstag.",
		fields:      only(confirm("Das Ablaufdatum ist gesetzt"))},
	"T2_Einzug": {role: model.RoleFacility,
		instruction: "Ziehen Sie den Badge ein und geben Sie Kaffeeguthaben und Arbeitsplatz frei.",
		fields:      only(confirm("Badge ist eingezogen, Kaffeeguthaben und Arbeitsplatz sind freigegeben")),
		details: func(w *work) ([]Detail, error) {
			return []Detail{{"Arbeitsplatz", w.employee.Workplace}}, nil
		},
		apply: func(w *work, _ map[string]string) error {
			w.employee.Workplace = ""
			return nil
		}},
	"T2_Geraete": {role: model.RoleIT,
		instruction: "Nehmen Sie die aufgeführten Geräte zurück. Sie gehen danach wieder ins Inventar.",
		fields:      only(confirm("Alle aufgeführten Geräte sind zurückgegeben")),
		details:     (*work).deviceDetails,
		apply: func(w *work, _ map[string]string) error {
			return w.moveDevices(model.DeviceIssued, model.DeviceInStock)
		}},
}

func (w *work) applyMaster(values map[string]string) error {
	if err := w.fillMaster(values); err != nil {
		return err
	}
	return w.Log("T_Stamm", "Stammdaten vollständig erfasst")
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
	if supervisor, err := store.One(w.Tx.Users, store.Eq{"username": values["supervisor"]}); err == nil && supervisor.Has(model.RoleSupervisor) {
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
		return w.Log(element, "IBAN-Prüfung nicht bestanden (%s): %s", iban.Mask(w.employee.IBAN), err)
	}
	return w.Log(element, "IBAN-Prüfung bestanden (%s)", iban.Mask(w.employee.IBAN))
}

// applyProfile rejects a profile whose access needs the training that only
// people in Entwicklung receive.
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
		return invalidField("roleProfile", "Das Rollenprofil «%s» enthält Werkstatt- oder Hochvoltzutritt. Es ist nur für Eintritte in die Entwicklung möglich, weil nur dort die Hochvolt-Unterweisung stattfindet.", profile.Name)
	}
	w.employee.RoleProfileID = profile.ID
	return w.Log("T_Rolle", "Rollenprofil «%s» gewählt", profile.Name)
}

func (w *work) applyDates(values map[string]string) error {
	exit, last := model.Date(values["exitDate"]), model.Date(values["lastWorkDay"])
	if last > exit {
		return invalidField("lastWorkDay", "Der letzte Arbeitstag darf nicht nach dem Austrittsdatum liegen")
	}
	if last < w.employee.EntryDate {
		return invalidField("lastWorkDay", "Der letzte Arbeitstag darf nicht vor dem Eintritt am %s liegen", w.employee.EntryDate.Swiss())
	}
	w.Case.ExitDate, w.Case.LastWorkDay = exit, last
	return w.Log("T2_Datum", "Austritt am %s, letzter Arbeitstag am %s", exit.Swiss(), last.Swiss())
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
			return "Nein"
		case !w.employee.Trained():
			return "Gesperrt: keine bestätigte Hochvolt-Unterweisung"
		}
		return "Ja"
	}
	charging := "Nein"
	if profile.ChargingStation {
		charging = "Ja"
	}
	return []Detail{
		{"Zutritt Standort", location.Name},
		{"Stockwerke", orNone(profile.Floors)},
		{"Werkstatt", restricted(profile.Workshop)},
		{"Hochvoltbereich", restricted(profile.HighVoltage)},
		{"Ladestation", charging},
	}, nil
}

func (w *work) setupDetails() ([]Detail, error) {
	details, err := w.deviceDetails()
	if err != nil {
		return nil, err
	}
	profile, chosen, err := w.profile()
	software := "Noch offen: Das Rollenprofil ist noch nicht gewählt"
	if chosen {
		software = orNone(profile.Software)
	}
	return append(details, Detail{"Software", software}), err
}

func (w *work) handoverDetails() ([]Detail, error) {
	details, err := w.setupDetails()
	return append(details, Detail{"Anmeldename", w.employee.Login}, Detail{"E-Mail (simuliertes Postfach)", w.employee.Mail}), err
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
	return []Detail{{"Kostenstelle", center.Number + " " + center.Name}}, err
}

func orNone(items []string) string {
	if len(items) == 0 {
		return "Keine"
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
		details = append(details, Detail{device.Kind.Label(), fmt.Sprintf("%s, Seriennummer %s", device.Model, device.Serial)})
	}
	if len(details) == 0 {
		details = []Detail{{"Geräte", "Keine Geräte erfasst"}}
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

func joinKinds(kinds []model.DeviceKind) string {
	var names []string
	for _, kind := range kinds {
		names = append(names, "1 × "+kind.Label())
	}
	return orNone(names)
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
			if err := w.Log("T_Lager", "%s: keines an Lager", kind.Label()); err != nil {
				return err
			}
			continue
		}
		device := stock[0]
		device.Status, device.EmployeeID = model.DeviceReserved, w.employee.ID
		if err := w.Tx.Devices.Update(device); err != nil {
			return err
		}
		if err := w.Log("T_Lager", "%s reserviert: %s, Seriennummer %s", kind.Label(), device.Model, device.Serial); err != nil {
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
		if err := w.Log("", "%s %s, Seriennummer %s: neuer Zustand «%s»", device.Kind.Label(), device.Model, device.Serial, to.Label()); err != nil {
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
			ShortField(modelName, kind.Label()+": Modell", "Hersteller und Typ"),
			SerialField(serialName, kind.Label()+": Seriennummer"))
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
			return invalidField(serialName, "Die Seriennummer %s ist bereits im Inventar", values[serialName])
		}
		device := model.Device{Kind: kind, Model: values[modelName], Serial: values[serialName],
			Status: model.DeviceReserved, EmployeeID: w.employee.ID}
		if err := w.Tx.Devices.Insert(&device); err != nil {
			return err
		}
		if err := w.Log("I_Lieferung", "%s eingetroffen und reserviert: %s, Seriennummer %s", kind.Label(), device.Model, device.Serial); err != nil {
			return err
		}
	}
	return nil
}
