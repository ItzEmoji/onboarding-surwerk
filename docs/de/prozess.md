# Prozess

> Deutsche Fassung. Verbindlich ist die [englische Fassung](../process.md). Die Oberfläche ist englisch, darum stehen Beschriftungen hier englisch.

Verbindlich ist das Modell [`Onboarding_Surrwerk.bpmn`](../bpmn/Onboarding_Surrwerk.bpmn). Der Test
`TestConformance_DefinitionsMatchBPMNFile` vergleicht jedes Element und jeden Sequenzfluss mit
[`onboarding.go`](../../internal/process/onboarding.go) und [`offboarding.go`](../../internal/process/offboarding.go).
`TestEveryElementIsImplemented` prüft, dass zu jeder Aufgabe ein Verhalten gehört.

Die Spalte «Test» nennt den aussagekräftigsten Test. Beide Prozesse laufen zusätzlich vollständig über HTTP in
`TestAPI_OnboardingAndOffboardingFromStartToEnd`.

## Eintritt

| Element | Bezeichnung im Modell | Umsetzung | Test |
|---|---|---|---|
| `S_Start` | Arbeitsvertrag unterschrieben | Start über Weboberfläche, API oder `New-Onboarding.ps1` | `TestAPI_StartOnboarding` |
| `T_Stamm` | Stammdaten einmalig erfassen | Formular; bei vollständigen Daten sofort erledigt, sonst Ticket für HR | `TestStart_IncompleteData_GivesHRATicketWithTheInput` |
| `T_Nr` | Personal- und Ablaufnummer generieren | Automatisch: Personalnummer aus einem gesperrten Zähler | `TestOnboarding_OutsideDevelopmentWithStock_EndsWithAccountAndGroups` |
| `T_Dossier` | Eintrittsdossier anlegen und Aufgaben zuweisen | Automatisch: Zuständige bestimmen | `TestOnboarding_OutsideDevelopmentWithStock_EndsWithAccountAndGroups` |
| `G_Split1` | (ohne Bezeichnung) | Startet drei Pfade | `TestJoins_ThreePathsInAnyOrder_ContinueExactlyOnce` |
| `T_Rolle` | Rollenprofil wählen (Rechte, Software, Zutritte) | Ticket für die vorgesetzte Person | `TestOnboarding_OutsideDevelopment_RefusesHighVoltageProfile` |
| `B_Frist` | 10 Arbeitstage vor Eintritt | Zeitereignis, bricht das Ticket nicht ab | `TestReminder_B_Frist` |
| `T_Mahnen` | Vorgesetzte mahnen, HR in Kopie | Automatisch: Nachricht in den Postausgang, HR in Kopie | `TestReminder_B_Frist` |
| `E_Gemahnt` | Erinnerung versendet | Beendet nur den Pfad der Erinnerung | `TestReminder_B_Frist` |
| `T_Einf` | Einführungsperson bestimmen | Ticket für die vorgesetzte Person | `TestOnboarding_OutsideDevelopmentWithStock_EndsWithAccountAndGroups` |
| `G_Entw` | Eintritt in die Entwicklung? | Entscheidet nach der Abteilung | `TestOnboarding_DevelopmentWithoutStock_TakesLongPaths` |
| `T_NDA` | Geheimhaltungs-vereinbarung unterzeichnen lassen | Ticket mit Datum | `TestOnboarding_DevelopmentWithoutDevices_OrdersAndTrains` |
| `T_HV` | Hochvolt-Sicherheits-unterweisung durchführen und bestätigen | Ticket mit Datum und Instruktor/in | `TestOnboarding_DevelopmentWithoutDevices_OrdersAndTrains` |
| `G_EntwJoin` | (ohne Bezeichnung) | Führt beide Wege zusammen | `TestOnboarding_OutsideDevelopmentWithStock_TakesShortPaths` |
| `G_Split2` | (ohne Bezeichnung) | Startet Konto und Badge | `TestOnboarding_OutsideDevelopmentWithStock_TakesShortPaths` |
| `T_AD` | AD-Konto und Mailbox anlegen | Automatisch über LDAPS oder simuliert | `TestLDAPFailure_StopsOnlyItsPath_AndCanBeRetried` |
| `T_Rechte` | Rechte gemäss Rollenprofil vergeben | Automatisch: Gruppen des Rollenprofils, nach Prüfung der Hochvolt-Regel | `TestOnboarding_OutsideDevelopmentWithStock_EndsWithAccountAndGroups` |
| `I_Fenster` | Nächstes Zeitfenster | Wartet auf 07:00–09:30 an einem Arbeitstag | `TestBadgeWindow_TicketAppearsWhenTheWindowOpens` |
| `T_Badge` | Badge programmieren (Standort, Stockwerke, Werkstatt, Ladestation) | Ticket mit den genauen Zutritten | `TestBadgeWindow_TicketAppearsWhenTheWindowOpens` |
| `T_Kaffee` | Kaffeeguthaben aktivieren und Arbeitsplatz zuweisen | Ticket mit Arbeitsplatz | `TestOnboarding_OutsideDevelopmentWithStock_EndsWithAccountAndGroups` |
| `G_Join2` | (ohne Bezeichnung) | Wartet auf Konto und Badge | `TestOnboarding_OutsideDevelopmentWithStock_TakesShortPaths` |
| `T_Lager` | Lagerbestand Laptop und Mobiltelefon prüfen | Automatisch: reserviert Geräte aus dem Inventar | `TestOnboarding_OnlyOneDeviceMissing_OrdersOnlyThatOne` |
| `G_Lager` | Geräte an Lager? | Ja nur, wenn Laptop und Mobiltelefon vorhanden sind | `TestOnboarding_OnlyOneDeviceMissing_OrdersOnlyThatOne` |
| `T_Budget` | Budget digital freigeben | Ticket mit Betrag | `TestOnboarding_DevelopmentWithoutDevices_OrdersAndTrains` |
| `T_Bestellen` | Laptop und Mobiltelefon bestellen | Automatisch: Bestellung der fehlenden Geräte im Verlauf | `TestOnboarding_OnlyOneDeviceMissing_OrdersOnlyThatOne` |
| `I_Lieferung` | Lieferung eingetroffen | Ticket für den Wareneingang mit Seriennummern | `TestOnboarding_DevelopmentWithoutDevices_OrdersAndTrains` |
| `G_LagerJoin` | (ohne Bezeichnung) | Führt beide Wege zusammen | `TestOnboarding_DevelopmentWithoutStock_TakesLongPaths` |
| `T_Aufsetzen` | Laptop und Mobiltelefon aufsetzen | Ticket mit Geräten und Software | `TestOnboarding_OutsideDevelopmentWithStock_EndsWithAccountAndGroups` |
| `T_KST` | Kostenstelle zuweisen | Ticket | `TestOnboarding_OutsideDevelopmentWithStock_EndsWithAccountAndGroups` |
| `G_IBANJoin` | (ohne Bezeichnung) | Einstieg der IBAN-Schleife | `TestIBANLoop_RunsUntilCheckPasses` |
| `T_IBAN` | Lohnkonto (IBAN) beim Mitarbeitenden anfragen | Nur im Verlauf, keine Nachricht | `TestIBAN_InvalidNumberIsFlagged_AndOtherPathsContinue` |
| `I_IBAN` | IBAN erhalten | Weiter, sobald eine IBAN da ist; sonst Ticket für Finanzen | `TestIBAN_InvalidNumberIsFlagged_AndOtherPathsContinue` |
| `T_Test` | Testüberweisung über 0.01 CHF auslösen | Mathematische Prüfung statt Überweisung | `TestIBAN_InvalidNumberIsFlagged_AndOtherPathsContinue` |
| `G_Test` | Überweisung angekommen? | Nein: markieren und zurück; Ja: weiter | `TestIBANLoop_RunsUntilCheckPasses` |
| `T_Konten` | Lohn- und Spesenkonto im ERP eröffnen | Ticket, Bestätigung | `TestIBAN_InvalidNumberIsFlagged_AndOtherPathsContinue` |
| `G_Join1` | (ohne Bezeichnung) | Wartet auf alle drei Pfade | `TestJoins_ThreePathsInAnyOrder_ContinueExactlyOnce` |
| `T_Personal` | Geräte personalisieren und übergabebereit machen | Ticket, zeigt das Initialpasswort einmal | `TestInitialPassword_IsShownOnceAndDeleted` |
| `T_Status` | Willkommensinfo und Status an alle Beteiligten senden | Automatisch: Nachricht an die internen Beteiligten | `TestOnboarding_OutsideDevelopmentWithStock_EndsWithAccountAndGroups` |
| `I_Tag1` | Erster Arbeitstag | Wartet bis zum Eintrittsdatum | `TestOnboarding_OutsideDevelopmentWithStock_EndsWithAccountAndGroups` |
| `T_Begr` | Begrüssung und Einführung durch Einführungsperson | Ticket für die Einführungsperson | `TestOnboarding_OutsideDevelopmentWithStock_EndsWithAccountAndGroups` |
| `E_Ende` | Mitarbeitende/r ab Tag 1 arbeitsfähig | Schliesst den Vorgang | `TestOnboarding_OutsideDevelopmentWithStock_EndsWithAccountAndGroups` |

## Austritt

| Element | Bezeichnung im Modell | Umsetzung | Test |
|---|---|---|---|
| `S2_Start` | Kündigung / Vertragsende bestätigt | Start über Weboberfläche, API oder `Start-Offboarding.ps1` | `TestOffboarding_ChecksDatesAndPerson` |
| `T2_Datum` | Austrittsdatum und letzten Arbeitstag erfassen | Formular mit zwei Daten | `TestOffboarding_ChecksDatesAndPerson` |
| `T2_Verteilen` | Austrittsaufgaben automatisch zuweisen | Automatisch: Zuständige bestimmen | `TestOffboarding_EndsWithAuditRecord` |
| `G2_Split` | (ohne Bezeichnung) | Startet drei Pfade | `TestOffboarding_EndsWithAuditRecord` |
| `T2_Fin` | Schlussabrechnung erstellen, Spesenkonto schliessen | Ticket | `TestOffboarding_EndsWithAuditRecord` |
| `T2_Ablauf` | Badge-Ablaufdatum auf letzten Arbeitstag setzen | Ticket, sofort | `TestOffboarding_EndsWithAuditRecord` |
| `I2_HD` | Letzter Arbeitstag | Wartet auf den letzten Arbeitstag, 07:00 | `TestOffboarding_EndsWithAuditRecord` |
| `T2_Einzug` | Badge einziehen, Kaffeeguthaben und Arbeitsplatz freigeben | Ticket | `TestOffboarding_EndsWithAuditRecord` |
| `I2_IT` | Letzter Arbeitstag | Wartet auf den letzten Arbeitstag, 17:00 | `TestOffboarding_EndsWithAuditRecord` |
| `T2_Sperren` | Konto und Mailbox sperren, alle Rechte entziehen | Automatisch: Konto in dieser Anwendung schliessen, im AD sperren, Gruppen entfernen, zurücklesen | `TestOffboarding_ReadBackFailureBlocksCompletion` |
| `T2_Geraete` | Laptop und Mobiltelefon zurücknehmen | Ticket mit den Geräten der Person, danach wieder im Inventar | `TestOffboarding_EndsWithAuditRecord` |
| `G2_Join` | (ohne Bezeichnung) | Wartet auf alle drei Pfade | `TestOffboarding_EndsWithAuditRecord` |
| `T2_Audit` | Austritt protokollieren (Audit-Nachweis) | Automatisch: Audit-Nachweis | `TestOffboarding_EndsWithAuditRecord` |
| `E2_Ende` | Alle Zugänge entzogen | Schliesst den Vorgang | `TestOffboarding_EndsWithAuditRecord` |

## Regeln aus dem Modell

| Regel | Umsetzung |
|---|---|
| Stammdaten nur einmal erfassen | `T_Stamm` ist das einzige Formular dafür. Alle Tickets zeigen die Angaben nur an. |
| Rollenprofile statt kopierter Benutzer | Es gibt keine Funktion «gleiche Rechte wie». |
| Kein Hochvoltzutritt ohne Unterweisung | Der Server prüft bei der Wahl des Profils, vor den AD-Gruppen und vor dem Badge-Ticket. Auch Administratoren können das nicht umgehen. |
| Badge-Rechner ohne Netzwerk | Das Ticket enthält die Zutritte, der Hausdienst überträgt sie von Hand. |
| Sperrung muss nachweisbar sein | Der Zustand wird nach der Änderung aus dem AD zurückgelesen. Ohne Bestätigung endet der Vorgang nicht. |

## Bewusste Vereinfachungen

- **Keine Nachrichten an neue Mitarbeitende.** `T_IBAN` und `T_Status` stehen im Verlauf; Status erhalten nur die internen Beteiligten.
- **Budget lässt sich nicht ablehnen.** Das Modell kennt dafür keinen Weg.
- **IBAN wird berechnet statt mit 0.01 CHF getestet.** Geprüft werden Zeichen, Länge je Land und Prüfsumme (ISO 13616, Modulo 97). Das zeigt, dass die Nummer richtig aufgebaut ist, nicht dass das Konto existiert.
- **Mailbox ist simuliert.** Es gibt keinen Exchange-Server; gesetzt wird nur das Attribut `mail`.
- **ERP, Lieferant und Badge-System sind nicht angebunden.** Die zuständigen Personen bestätigen ihre Arbeit im Ticket.

## Besondere Situationen

| Situation | Verhalten |
|---|---|
| Automatischer Schritt schlägt fehl | Die IT erhält ein Ticket mit der Ursache und «Try again». Andere Pfade laufen weiter. |
| Termin liegt in der Vergangenheit | Das Zeitereignis löst sofort aus. |
| `T_Rolle` ist vor der Frist erledigt | Die Erinnerung entfällt. |
| Vorgang irrtümlich gestartet | Administratoren brechen ihn mit Begründung ab. Reservierte Geräte werden frei, Änderungen im AD bleiben und stehen als Liste im Verlauf. |

Arbeitstage sind Montag bis Freitag ohne die Feiertage aus der Administration. Gerechnet wird in `Europe/Zurich`, gespeichert in UTC.
