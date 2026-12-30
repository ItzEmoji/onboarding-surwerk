package process

import (
	"cmp"

	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

// The model is German and stays the source of truth: Name and Lane are its
// original labels, which the German interface shows. The English interface shows
// the texts of this file.
var titles = map[string]string{
	"S_Start":     "Employment contract signed",
	"T_Stamm":     "Enter master data once",
	"T_Nr":        "Generate personnel and process number",
	"T_Dossier":   "Create onboarding file and assign tasks",
	"T_Rolle":     "Choose role profile (rights, software, access)",
	"B_Frist":     "10 working days before the start date",
	"T_Mahnen":    "Remind supervisor, HR in copy",
	"E_Gemahnt":   "Reminder sent",
	"T_Einf":      "Choose onboarding buddy",
	"G_Entw":      "Joining Development?",
	"T_NDA":       "Have the non-disclosure agreement signed",
	"T_HV":        "Carry out and confirm high-voltage safety training",
	"T_AD":        "Create AD account and mailbox",
	"T_Rechte":    "Grant rights according to role profile",
	"I_Fenster":   "Next time window",
	"T_Badge":     "Program badge (location, floors, workshop, charging station)",
	"T_Kaffee":    "Activate coffee credit and assign workplace",
	"T_Lager":     "Check stock of laptops and mobile phones",
	"G_Lager":     "Devices in stock?",
	"T_Budget":    "Approve budget digitally",
	"T_Bestellen": "Order laptop and mobile phone",
	"I_Lieferung": "Delivery arrived",
	"T_Aufsetzen": "Set up laptop and mobile phone",
	"T_KST":       "Assign cost centre",
	"T_IBAN":      "Ask employee for salary account (IBAN)",
	"I_IBAN":      "IBAN received",
	"T_Test":      "Trigger test transfer of CHF 0.01",
	"G_Test":      "Transfer arrived?",
	"T_Konten":    "Open salary and expense account in the ERP",
	"T_Personal":  "Personalise devices and prepare them for handover",
	"T_Status":    "Send welcome information and status to everyone involved",
	"I_Tag1":      "First working day",
	"T_Begr":      "Welcome and introduction by the onboarding buddy",
	"E_Ende":      "Employee able to work from day 1",

	"S2_Start":     "Termination / end of contract confirmed",
	"T2_Datum":     "Enter exit date and last working day",
	"T2_Verteilen": "Assign offboarding tasks automatically",
	"T2_Fin":       "Prepare final settlement, close expense account",
	"T2_Ablauf":    "Set badge expiry date to the last working day",
	"I2_HD":        "Last working day",
	"T2_Einzug":    "Collect badge, release coffee credit and workplace",
	"I2_IT":        "Last working day",
	"T2_Sperren":   "Lock account and mailbox, remove all rights",
	"T2_Geraete":   "Take back laptop and mobile phone",
	"T2_Audit":     "Record offboarding (audit record)",
	"E2_Ende":      "All access removed",
}

var laneTitles = map[string]string{
	LaneHR: "HR", LanePlatform: "Onboarding platform (automated)", LaneDepartment: "Department (supervisor)",
	LaneDevelopment: "Development", LaneIT: "IT", LaneFacility: "Facility services", LaneFinance: "Finance",
}

// Title returns the name of the element in the language of the interface.
func (e Element) Title() string { return translate(titles[e.ID], e.Name) }

// Team returns the name of the lane in the language of the interface.
func (e Element) Team() string { return translate(laneTitles[e.Lane], e.Lane) }

// Answer returns the text of a flow that leaves a decision.
func (f Flow) Answer() string {
	return translate(map[string]string{Yes: "Yes", No: "No"}[f.Label], f.Label)
}

func translate(english, model string) string {
	if texts.Current() == texts.German {
		return model
	}
	return cmp.Or(english, model)
}
