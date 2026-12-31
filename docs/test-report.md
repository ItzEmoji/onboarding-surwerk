# Test report

This report only contains results that were really observed. Environment: Windows 11 Pro (development computer without a
domain), Go 1.27.5, PowerShell 7.7.1. MySQL: 8.4.13 for the results of 25 Dec 2026, 8.4.7 for those of 30 Dec 2026.

## Automated tests

| Check | Expected | Observed | Date |
|---|---|---|---|
| `go test ./...` with MySQL | All pass | All passed | 25 Dec 2026 |
| `golangci-lint run` | No findings | 0 findings | 25 Dec 2026 |
| Tests with race detector and MySQL (GitHub Actions, Linux) | Pass | Passed (pull request 13) | 25 Dec 2026 |
| Comparison with the BPMN model | Definition and model are equal | Equal | 25 Dec 2026 |
| Both processes only through the REST API | Run to the end | Ran to the end | 25 Dec 2026 |
| Release archive from a clean checkout | ZIP and checksum | Both created, content complete | 25 Dec 2026 |
| English version: `go test ./...`, linter | All pass, no findings | All passed, 0 findings | 30 Dec 2026 |
| Storage tests with MySQL, including the migration of German data | Codes and placeholders converted, history unchanged | As expected | 30 Dec 2026 |
| Pester tests (Pester 5.9.2, PowerShell 7.7.1) | All pass | 47 of 47 passed | 30 Dec 2026 |
| Accounts, tokens, single sign-on, SCIM and Forms: `go test ./...`, linter | All pass, no findings | All passed, 0 findings | 30 Dec 2026 |
| Storage tests with MySQL 8.4.7 after the last migration | All pass | 13 of 13 passed | 30 Dec 2026 |
| Pester tests with the import from Forms | All pass | 68 of 68 passed | 30 Dec 2026 |
| Requests from the SCIM documentation of Microsoft | User created, changed, closed and opened again | As expected, against the program in the test | 30 Dec 2026 |
| German interface: `go test ./...` (every page as every demo user), linter, Pester, storage tests with MySQL 8.4.7 | All pass, no findings | All passed, 0 findings, 68 of 68, 13 of 13 | 30 Dec 2026 |

[process.md](process.md) shows which test covers which element.

## Checked by hand

| No. | Test case | Expected | Observed | Date |
|---|---|---|---|---|
| 1 | Onboarding in the browser (Edge), every team with its own login | Ends as done | Done, no errors in the browser | 25 Dec 2026 |
| 2 | Start with a wrong IBAN check digit | Note, other paths continue, Finance receives a ticket | As expected, continues after the correction | 25 Dec 2026 |
| 3 | Initial password | Shown to IT in the ticket | Shown | 25 Dec 2026 |
| 4 | Offboarding of the same person in the browser | Account locked, groups removed, audit record | GG_Buero and GG_Drucker removed, read back: disabled, no groups (simulation) | 25 Dec 2026 |
| 5 | Restart with MySQL and open cases; three deadlines pass while it is stopped | Tickets unchanged, each deadline triggers once | Tickets unchanged, three reminders in the outbox | 25 Dec 2026 |
| 6 | `Initialize-Database.ps1` twice | The second run does not change the configuration | Unchanged; the program starts with the restricted user. Without the administrator check and with `icacls` replaced | 25 Dec 2026 |
| 7 | Backup and restore into a second database | All tables present | 21 of 21 tables | 25 Dec 2026 |
| 8 | `New-Onboarding.ps1`: one person, CSV, `-WhatIf`, duplicate person, server off | Case or an understandable message | As expected | 25 Dec 2026 |
| 9 | `Start-Offboarding.ps1`: known and unknown person | Case or an understandable message | As expected | 25 Dec 2026 |
| 10 | `Test-Iban` against the shared list | Same result as the server | No difference | 25 Dec 2026 |
| 11 | `Test-Prerequisites.ps1` | List without changes | List complete | 25 Dec 2026 |
| 12 | Commands from README and demo.md in the unpacked release archive, demo mode | Cases start | Started; an offboarding before the end of the onboarding was refused correctly | 25 Dec 2026 |
| 13 | English pages in demo mode, light and dark: ticket list, board, case, ticket, audit record, Active Directory settings | No German except the BPMN label | As expected | 30 Dec 2026 |
| 14 | Data created with version 0.2.0 in MySQL (9 users, 8 cases, 45 tickets, 170 history lines), then start of the current version | Same numbers, the old password works, the case opens | As expected | 30 Dec 2026 |
| 15 | `Import-FormsRequests.ps1` against the demo server, SharePoint list simulated: new request, duplicate, unknown person, server off | Case, existing number, readable error, request waits | As expected | 30 Dec 2026 |
| 16 | Pages for sign-in, About, single sign-on and SCIM in demo mode | Complete and readable | As expected | 30 Dec 2026 |
| 17 | German pages in demo mode: language, users, case and ticket in light, ticket list and board in dark, sign-in | German, nothing cut off | As expected | 30 Dec 2026 |
| 18 | Program with MySQL and `config.toml`: `language` is `de`, missing, `fr`; then `en` with German chosen in the database | German, English, refused with a reason; German | As expected | 30 Dec 2026 |
| 19 | Demo with an added artificial language whose texts are about half as long again, 1280 and 768 px; `locale new` and `locale check` | Nothing cut off or overlapping; empty file: every text missing, none faulty | The task column of a case was too narrow, corrected; otherwise as expected | 31 Dec 2026 |

## Still open

These items are **not checked**. They need the server or additional software.

| Check | Procedure |
|---|---|
| Scripts on PowerShell 7.0 | Repeat the Pester tests and test cases 8 to 11 with `pwsh` 7.0 |
| Real Active Directory over LDAPS | Snapshot, `Initialize-LabDirectory.ps1`, then `TestRealAD` and one onboarding and offboarding |
| `Initialize-LabDirectory.ps1`, `Initialize-LdapsCertificate.ps1` | First with `-WhatIf`, then run them twice |
| Windows service | `Install-TicketService.ps1`, restart the server, check open cases, `Uninstall-TicketService.ps1` |
| Microsoft Entra ID: sign-in | Steps in [entra-id.md](entra-id.md) with a test tenant |
| Microsoft Entra ID: SCIM with the provisioning agent | Checklist in [scim.md](scim.md) |
| Microsoft Forms, Power Automate, SharePoint, data gateway | Checklist in [power-automate.md](power-automate.md) |
| HTTPS from another computer | `New-WebCertificate.ps1`, then open the address from a second computer |
| Sending through a real SMTP server | Administration → Notifications → Test message |
| Installation after the README on a new Windows Server 2025 | All steps in order |
