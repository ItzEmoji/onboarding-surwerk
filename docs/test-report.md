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
| Installer with simulated system calls (Pester 5), in Windows PowerShell 5.1 and PowerShell 7 | All pass | All passed | 31 Dec 2026 |
| MSI on a Windows Server 2025 of GitHub: silent installation, repair, upgrade, older version, uninstall | Service runs each time, data stays, older version refused | As expected | 31 Dec 2026 |
| `install.ps1` on a Windows Server 2025 of GitHub, without a domain and without questions: plan, installation with MySQL 8.4.11, setup in the browser pages, second run, repair after deliberate damage, update with backup, uninstall of the program, installation again, uninstall of everything | Every state as described in [installation.md](installation.md); no secrets in logs; only its own parts removed | As expected. The MySQL of the image was removed first; the files came from a folder, both downloads were checked separately | 31 Dec 2026 |
| Uninstall pages of the MSI, clicked by a script on the same server, with pictures: cancel, folder that is refused, "Keep my data", database that cannot be reached (cancel and retry), "Remove everything" with the PowerShell window for MySQL | Nothing changes before the confirmation; database, user and MySQL are gone afterwards, the backup is complete | As expected, after corrections: two texts were cut off at first | 31 Dec 2026 |
| Upgrade of the MSI from the released version 0.5.1, and `msiexec /x /qn` with and without `REMOVE_DATABASE=1` | Data stays after the upgrade, one visible entry; the database goes only with the property; no password in the log | As expected | 31 Dec 2026 |
| About window in Edge: opening, tabs, keyboard, three ways of closing, English light 1280 px and German dark 768 px | Focus returns, same page | As expected | 31 Dec 2026 |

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
| Real Active Directory over LDAPS | Steps 4 and 6 of the checklist below, then `TestRealAD` |
| Microsoft Entra ID: sign-in | Steps in [entra-id.md](entra-id.md) with a test tenant |
| Microsoft Entra ID: SCIM with the provisioning agent | Checklist in [scim.md](scim.md) |
| Microsoft Forms, Power Automate, SharePoint, data gateway | Checklist in [power-automate.md](power-automate.md) |
| HTTPS from another computer | Step 5 of the checklist below |
| Sending through a real SMTP server | Administration → Notifications → Test message |
| Complete run on a clean Windows Server 2025 that is a domain controller | The checklist below |
| The pages of the MSI, and “Continue setup” at the end | Step 10 of the checklist below |
| Restart of the server | Step 7 of the checklist below |

## Checklist for a clean server

For a new Windows Server 2025 that is a domain controller and has nothing else installed. Allow about an hour. Enter only what
you have seen, with the date, in the table above.

| No. | Step | Expected |
|---|---|---|
| 1 | Create a snapshot. Download `install.ps1` of the release, `Unblock-File`, then `.\install.ps1 -Action Install -WhatIf` | The plan appears, nothing changes |
| 2 | `.\install.ps1`, Install, Active Directory: **yes** | Domain and controller are found; the plan names OU, six groups, service account and, if LDAPS is missing, a certificate |
| 3 | Confirm | Every step ends with “done”; differences are shown for `my.ini` and `config.toml`; the browser opens the setup with the code filled in |
| 4 | Complete the setup | Active Directory is “Already configured” and the connection test succeeds; you are signed in as administrator |
| 5 | Open the address from a second computer in the domain | Certificate warning until `web.pem` is trusted, then the sign-in page. `/setup` is refused |
| 6 | One onboarding and one offboarding to the end | The account appears in the OU, enabled and with its groups; at the end it is disabled and without groups |
| 7 | Start another onboarding, restart the server | Both services start; the open case continues |
| 8 | Run `install.ps1 -Action Install` again | “Everything is in order” |
| 9 | Stop the service, delete `surrwerk-tickets.exe` and the firewall rule, then **Repair** | The table names the damage, everything works afterwards, the case is still there |
| 10 | Go back to the snapshot and install with the MSI | Welcome, licence, folder, summary, progress; the last page starts `install.ps1` |
| 11 | **Update** to a later release, as soon as there is one | Backup of the database, new version under About, data still there |
| 12 | **Uninstall**, everything, and Active Directory **yes** | Backup offered; the name of the database must be typed; accounts of employees and the OU with them stay; the list at the end is right |

### Uninstalling with the mouse

**Not tested yet.** CI clicks through the pages on a Windows Server, but nobody has done it in Windows Settings, with a domain and as a person. Use a VM
with a snapshot, **never the real domain controller**. Go back to the snapshot after each block.

| No. | Step | Expected |
|---|---|---|
| 1 | Settings → Apps → Installed apps | Exactly one entry "Surrwerk Tickets", with version, publisher and icon. The same in "Programs and Features" |
| 2 | Uninstall there | The page "What should be removed?" opens. Program, firewall rule, database, configuration and logs are ticked, everything else is not |
| 3 | Cancel, then open it with the Start menu, and by double-clicking the MSI and **Remove** | The same page each time. After cancelling, the web interface still works |
| 4 | **Keep my data**, Next, Uninstall | Windows asks for administrator rights; the result names what stays. The entry disappears |
| 5 | Install the same version again with `install.ps1` | It finds the data and offers it; old cases are there |
| 6 | Uninstall with the ticks as they are and a folder for the backup | **Uninstall** is grey until "Delete the database permanently" is ticked. Progress shows the backup, then the deletion. The result names the backup file |
| 7 | Snapshot. Stop the service `MySQL84`, then uninstall with the database | A message says that the service does not run. Cancel: the program is still there. **Continue in PowerShell** opens a visible window with the reason |
| 8 | Snapshot. **Remove everything** | The last page offers PowerShell for MySQL. The window shows each step and waits for Enter. MySQL, both folders and the scripts in `C:\Windows\Temp` are gone |
| 9 | Look into Active Directory after step 8 | Accounts of employees and the OU with them are there. The empty groups and the service account are gone |
| 10 | Snapshot. Update from version 0.5.1 to the current one by double-clicking the MSI | One entry in "Installed apps", with the new version. Data still there |
