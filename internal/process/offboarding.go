package process

import "github.com/ItzEmoji/onboarding-surwerk/internal/model"

// offboarding is the process "Austrittsprozess (Offboarding)" of the BPMN model.
// A test compares it with the BPMN file.
var offboarding = Definition{
	Type: model.Offboarding,
	Elements: []Element{
		{ID: "S2_Start", Name: "Kündigung / Vertragsende bestätigt", Kind: StartEvent, Lane: LaneHR, Trigger: Message},
		{ID: "T2_Datum", Name: "Austrittsdatum und letzten Arbeitstag erfassen", Kind: UserTask, Lane: LaneHR},
		{ID: "T2_Verteilen", Name: "Austrittsaufgaben automatisch zuweisen", Kind: ServiceTask, Lane: LanePlatform},
		{ID: "G2_Split", Name: "", Kind: Parallel, Lane: LanePlatform},
		{ID: "T2_Fin", Name: "Schlussabrechnung erstellen, Spesenkonto schliessen", Kind: UserTask, Lane: LaneFinance},
		{ID: "T2_Ablauf", Name: "Badge-Ablaufdatum auf letzten Arbeitstag setzen", Kind: ManualTask, Lane: LaneFacility},
		{ID: "I2_HD", Name: "Letzter Arbeitstag", Kind: CatchEvent, Lane: LaneFacility, Trigger: Timer},
		{ID: "T2_Einzug", Name: "Badge einziehen, Kaffeeguthaben und Arbeitsplatz freigeben", Kind: ManualTask, Lane: LaneFacility},
		{ID: "I2_IT", Name: "Letzter Arbeitstag", Kind: CatchEvent, Lane: LaneIT, Trigger: Timer},
		{ID: "T2_Sperren", Name: "Konto und Mailbox sperren, alle Rechte entziehen", Kind: ServiceTask, Lane: LaneIT},
		{ID: "T2_Geraete", Name: "Laptop und Mobiltelefon zurücknehmen", Kind: UserTask, Lane: LaneIT},
		{ID: "G2_Join", Name: "", Kind: Parallel, Lane: LanePlatform},
		{ID: "T2_Audit", Name: "Austritt protokollieren (Audit-Nachweis)", Kind: ServiceTask, Lane: LanePlatform},
		{ID: "E2_Ende", Name: "Alle Zugänge entzogen", Kind: EndEvent, Lane: LanePlatform},
	},
	Flows: []Flow{
		{"S2_Start", "T2_Datum", ""},
		{"T2_Datum", "T2_Verteilen", ""},
		{"T2_Verteilen", "G2_Split", ""},
		{"G2_Split", "T2_Fin", ""},
		{"G2_Split", "T2_Ablauf", ""},
		{"G2_Split", "I2_IT", ""},
		{"T2_Fin", "G2_Join", ""},
		{"T2_Ablauf", "I2_HD", ""},
		{"I2_HD", "T2_Einzug", ""},
		{"T2_Einzug", "G2_Join", ""},
		{"I2_IT", "T2_Sperren", ""},
		{"T2_Sperren", "T2_Geraete", ""},
		{"T2_Geraete", "G2_Join", ""},
		{"G2_Join", "T2_Audit", ""},
		{"T2_Audit", "E2_Ende", ""},
	},
}
