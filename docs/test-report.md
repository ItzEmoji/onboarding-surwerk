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

## Still open

These items are **not checked**. They need the server or additional software.

| Check | Procedure |
|---|---|
| Scripts on PowerShell 7.0 | Repeat the Pester tests and test cases 8 to 11 with `pwsh` 7.0 |
| Real Active Directory over LDAPS | Snapshot, `Initialize-LabDirectory.ps1`, then `TestRealAD` and one onboarding and offboarding |
| `Initialize-LabDirectory.ps1`, `Initialize-LdapsCertificate.ps1` | First with `-WhatIf`, then run them twice |
| Windows service | `Install-TicketService.ps1`, restart the server, check open cases, `Uninstall-TicketService.ps1` |
| Sending through a real SMTP server | Administration → Notifications → Test message |
| Installation after the README on a new Windows Server 2025 | All steps in order |
