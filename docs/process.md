# Process

The model [`Onboarding_Surrwerk.bpmn`](bpmn/Onboarding_Surrwerk.bpmn) is binding, and it is in German. The test
`TestConformance_DefinitionsMatchBPMNFile` compares every element and every sequence flow with
[`onboarding.go`](../internal/process/onboarding.go) and [`offboarding.go`](../internal/process/offboarding.go).
`TestEveryElementIsImplemented` checks that every task has a behaviour. The English titles come from
[`titles.go`](../internal/process/titles.go); a test compares them with the tables below. The German interface shows the labels of the model.

The column "Test" names the most meaningful test. Both processes also run completely over HTTP in
`TestAPI_OnboardingAndOffboardingFromStartToEnd`.

## Onboarding

| BPMN ID | German label | English title | Implementation | Test |
|---|---|---|---|---|
| `S_Start` | Arbeitsvertrag unterschrieben | Employment contract signed | Started from the web interface, the API or `New-Onboarding.ps1` | `TestAPI_StartOnboarding` |
| `T_Stamm` | Stammdaten einmalig erfassen | Enter master data once | Form; done at once if the data is complete, otherwise a ticket for HR | `TestStart_IncompleteData_GivesHRATicketWithTheInput` |
| `T_Nr` | Personal- und Ablaufnummer generieren | Generate personnel and process number | Automatic: personnel number from a locked counter | `TestOnboarding_OutsideDevelopmentWithStock_EndsWithAccountAndGroups` |
| `T_Dossier` | Eintrittsdossier anlegen und Aufgaben zuweisen | Create onboarding file and assign tasks | Automatic: determines who is responsible | `TestOnboarding_OutsideDevelopmentWithStock_EndsWithAccountAndGroups` |
| `G_Split1` | – | – | Starts three paths | `TestJoins_ThreePathsInAnyOrder_ContinueExactlyOnce` |
| `T_Rolle` | Rollenprofil wählen (Rechte, Software, Zutritte) | Choose role profile (rights, software, access) | Ticket for the supervisor | `TestOnboarding_OutsideDevelopment_RefusesHighVoltageProfile` |
| `B_Frist` | 10 Arbeitstage vor Eintritt | 10 working days before the start date | Timer that does not interrupt the ticket | `TestReminder_B_Frist` |
| `T_Mahnen` | Vorgesetzte mahnen, HR in Kopie | Remind supervisor, HR in copy | Automatic: message in the outbox, copy to HR | `TestReminder_B_Frist` |
| `E_Gemahnt` | Erinnerung versendet | Reminder sent | Ends only the path of the reminder | `TestReminder_B_Frist` |
| `T_Einf` | Einführungsperson bestimmen | Choose onboarding buddy | Ticket for the supervisor | `TestOnboarding_OutsideDevelopmentWithStock_EndsWithAccountAndGroups` |
| `G_Entw` | Eintritt in die Entwicklung? | Joining Development? | Decides by department | `TestOnboarding_DevelopmentWithoutStock_TakesLongPaths` |
| `T_NDA` | Geheimhaltungs-vereinbarung unterzeichnen lassen | Have the non-disclosure agreement signed | Ticket with a date | `TestOnboarding_DevelopmentWithoutDevices_OrdersAndTrains` |
| `T_HV` | Hochvolt-Sicherheits-unterweisung durchführen und bestätigen | Carry out and confirm high-voltage safety training | Ticket with date and trainer | `TestOnboarding_DevelopmentWithoutDevices_OrdersAndTrains` |
| `G_EntwJoin` | – | – | Merges both ways | `TestOnboarding_OutsideDevelopmentWithStock_TakesShortPaths` |
| `G_Split2` | – | – | Starts account and badge | `TestOnboarding_OutsideDevelopmentWithStock_TakesShortPaths` |
| `T_AD` | AD-Konto und Mailbox anlegen | Create AD account and mailbox | Automatic over LDAPS or simulated | `TestLDAPFailure_StopsOnlyItsPath_AndCanBeRetried` |
| `T_Rechte` | Rechte gemäss Rollenprofil vergeben | Grant rights according to role profile | Automatic: groups of the role profile, after checking the high-voltage rule | `TestOnboarding_OutsideDevelopmentWithStock_EndsWithAccountAndGroups` |
| `I_Fenster` | Nächstes Zeitfenster | Next time window | Waits for 07:00–09:30 on a working day | `TestBadgeWindow_TicketAppearsWhenTheWindowOpens` |
| `T_Badge` | Badge programmieren (Standort, Stockwerke, Werkstatt, Ladestation) | Program badge (location, floors, workshop, charging station) | Ticket with the exact access | `TestBadgeWindow_TicketAppearsWhenTheWindowOpens` |
| `T_Kaffee` | Kaffeeguthaben aktivieren und Arbeitsplatz zuweisen | Activate coffee credit and assign workplace | Ticket with the workplace | `TestOnboarding_OutsideDevelopmentWithStock_EndsWithAccountAndGroups` |
| `G_Join2` | – | – | Waits for account and badge | `TestOnboarding_OutsideDevelopmentWithStock_TakesShortPaths` |
| `T_Lager` | Lagerbestand Laptop und Mobiltelefon prüfen | Check stock of laptops and mobile phones | Automatic: reserves devices from the inventory | `TestOnboarding_OnlyOneDeviceMissing_OrdersOnlyThatOne` |
| `G_Lager` | Geräte an Lager? | Devices in stock? | Yes only if both laptop and mobile phone are available | `TestOnboarding_OnlyOneDeviceMissing_OrdersOnlyThatOne` |
| `T_Budget` | Budget digital freigeben | Approve budget digitally | Ticket with an amount | `TestOnboarding_DevelopmentWithoutDevices_OrdersAndTrains` |
| `T_Bestellen` | Laptop und Mobiltelefon bestellen | Order laptop and mobile phone | Automatic: order of the missing devices in the history | `TestOnboarding_OnlyOneDeviceMissing_OrdersOnlyThatOne` |
| `I_Lieferung` | Lieferung eingetroffen | Delivery arrived | Ticket for the delivery with serial numbers | `TestOnboarding_DevelopmentWithoutDevices_OrdersAndTrains` |
| `G_LagerJoin` | – | – | Merges both ways | `TestOnboarding_DevelopmentWithoutStock_TakesLongPaths` |
| `T_Aufsetzen` | Laptop und Mobiltelefon aufsetzen | Set up laptop and mobile phone | Ticket with devices and software | `TestOnboarding_OutsideDevelopmentWithStock_EndsWithAccountAndGroups` |
| `T_KST` | Kostenstelle zuweisen | Assign cost centre | Ticket | `TestOnboarding_OutsideDevelopmentWithStock_EndsWithAccountAndGroups` |
| `G_IBANJoin` | – | – | Entry of the IBAN loop | `TestIBANLoop_RunsUntilCheckPasses` |
| `T_IBAN` | Lohnkonto (IBAN) beim Mitarbeitenden anfragen | Ask employee for salary account (IBAN) | Only in the history, no message | `TestIBAN_InvalidNumberIsFlagged_AndOtherPathsContinue` |
| `I_IBAN` | IBAN erhalten | IBAN received | Continues as soon as there is an IBAN, otherwise a ticket for Finance | `TestIBAN_InvalidNumberIsFlagged_AndOtherPathsContinue` |
| `T_Test` | Testüberweisung über 0.01 CHF auslösen | Trigger test transfer of CHF 0.01 | Mathematical check instead of a transfer | `TestIBAN_InvalidNumberIsFlagged_AndOtherPathsContinue` |
| `G_Test` | Überweisung angekommen? | Transfer arrived? | No: flag and go back; Yes: continue | `TestIBANLoop_RunsUntilCheckPasses` |
| `T_Konten` | Lohn- und Spesenkonto im ERP eröffnen | Open salary and expense account in the ERP | Ticket with a confirmation | `TestIBAN_InvalidNumberIsFlagged_AndOtherPathsContinue` |
| `G_Join1` | – | – | Waits for all three paths | `TestJoins_ThreePathsInAnyOrder_ContinueExactlyOnce` |
| `T_Personal` | Geräte personalisieren und übergabebereit machen | Personalise devices and prepare them for handover | Ticket, shows the initial password once | `TestInitialPassword_IsShownOnceAndDeleted` |
| `T_Status` | Willkommensinfo und Status an alle Beteiligten senden | Send welcome information and status to everyone involved | Automatic: message to the internal people involved | `TestOnboarding_OutsideDevelopmentWithStock_EndsWithAccountAndGroups` |
| `I_Tag1` | Erster Arbeitstag | First working day | Waits until the start date | `TestOnboarding_OutsideDevelopmentWithStock_EndsWithAccountAndGroups` |
| `T_Begr` | Begrüssung und Einführung durch Einführungsperson | Welcome and introduction by the onboarding buddy | Ticket for the onboarding buddy | `TestOnboarding_OutsideDevelopmentWithStock_EndsWithAccountAndGroups` |
| `E_Ende` | Mitarbeitende/r ab Tag 1 arbeitsfähig | Employee able to work from day 1 | Closes the case | `TestOnboarding_OutsideDevelopmentWithStock_EndsWithAccountAndGroups` |

## Offboarding

| BPMN ID | German label | English title | Implementation | Test |
|---|---|---|---|---|
| `S2_Start` | Kündigung / Vertragsende bestätigt | Termination / end of contract confirmed | Started from the web interface, the API or `Start-Offboarding.ps1` | `TestOffboarding_ChecksDatesAndPerson` |
| `T2_Datum` | Austrittsdatum und letzten Arbeitstag erfassen | Enter exit date and last working day | Form with two dates | `TestOffboarding_ChecksDatesAndPerson` |
| `T2_Verteilen` | Austrittsaufgaben automatisch zuweisen | Assign offboarding tasks automatically | Automatic: determines who is responsible | `TestOffboarding_EndsWithAuditRecord` |
| `G2_Split` | – | – | Starts three paths | `TestOffboarding_EndsWithAuditRecord` |
| `T2_Fin` | Schlussabrechnung erstellen, Spesenkonto schliessen | Prepare final settlement, close expense account | Ticket | `TestOffboarding_EndsWithAuditRecord` |
| `T2_Ablauf` | Badge-Ablaufdatum auf letzten Arbeitstag setzen | Set badge expiry date to the last working day | Ticket, at once | `TestOffboarding_EndsWithAuditRecord` |
| `I2_HD` | Letzter Arbeitstag | Last working day | Waits for the last working day, 07:00 | `TestOffboarding_EndsWithAuditRecord` |
| `T2_Einzug` | Badge einziehen, Kaffeeguthaben und Arbeitsplatz freigeben | Collect badge, release coffee credit and workplace | Ticket | `TestOffboarding_EndsWithAuditRecord` |
| `I2_IT` | Letzter Arbeitstag | Last working day | Waits for the last working day, 17:00 | `TestOffboarding_EndsWithAuditRecord` |
| `T2_Sperren` | Konto und Mailbox sperren, alle Rechte entziehen | Lock account and mailbox, remove all rights | Automatic: close the account in this application, lock in AD, remove groups, read back | `TestOffboarding_ReadBackFailureBlocksCompletion` |
| `T2_Geraete` | Laptop und Mobiltelefon zurücknehmen | Take back laptop and mobile phone | Ticket with the devices of the person, which then return to the inventory | `TestOffboarding_EndsWithAuditRecord` |
| `G2_Join` | – | – | Waits for all three paths | `TestOffboarding_EndsWithAuditRecord` |
| `T2_Audit` | Austritt protokollieren (Audit-Nachweis) | Record offboarding (audit record) | Automatic: audit record | `TestOffboarding_EndsWithAuditRecord` |
| `E2_Ende` | Alle Zugänge entzogen | All access removed | Closes the case | `TestOffboarding_EndsWithAuditRecord` |

## Rules from the model

| Rule | Implementation |
|---|---|
| Enter master data only once | `T_Stamm` is the only form for it. All tickets only show the information. |
| Role profiles instead of copied users | There is no function "same rights as". |
| No high-voltage access without training | The server checks when the profile is chosen, before the AD groups and before the badge ticket. Administrators cannot bypass it either. |
| Badge computer without a network | The ticket contains the access, and Facility services copies it by hand. |
| Locking must be provable | The state is read back from AD after the change. Without confirmation, the case does not end. |

## Deliberate simplifications

- **No messages to new employees.** `T_IBAN` and `T_Status` are in the history; only the internal people receive the status.
- **A budget cannot be rejected.** The model has no path for it.
- **The IBAN is calculated, not tested with 0.01 CHF.** The check covers characters, length per country and checksum (ISO 13616, modulo 97). It shows that the number is well formed, not that the account exists.
- **The mailbox is simulated.** There is no Exchange server; only the attribute `mail` is set.
- **ERP, supplier and badge system are not connected.** The responsible people confirm their work in the ticket.

## Special situations

| Situation | Behaviour |
|---|---|
| An automatic step fails | IT receives a ticket with the cause and "Try again". Other paths continue. |
| A point in time is in the past | The timer triggers at once. |
| `T_Rolle` is done before the deadline | There is no reminder. |
| A case was started by mistake | Administrators cancel it with a reason. Reserved devices are released; changes in AD stay and are listed in the history. |

Working days are Monday to Friday without the public holidays from the administration. Times are calculated in
`Europe/Zurich` and stored in UTC.
