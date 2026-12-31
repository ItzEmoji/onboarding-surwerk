# Plan: installer, first-run setup, complete API, languages

This is the plan for [prompt 4](prompts/4.md). Two questions were answered by the owner on 31 December 2026:

- The maintenance fee agreement of WiX Toolset 7 is accepted. The project has no revenue, so no fee is due.
- German stays. Prompt 4 names English as the only language, but version 0.4.0 already contains a German interface. Its texts
  move into `locales/de.toml` and are delivered with the program.

## Installing version 0.4.0 on paper

Every step that a person carries out by hand today, and what happens to it:

| No. | Manual step today | In the new installer |
|---|---|---|
| 1 | Create a snapshot of the VM | **Stays manual.** Only the owner of the VM can do it. The installer reminds them before the plan |
| 2 | Install PowerShell 7 | Gone: the installer runs in Windows PowerShell 5.1 |
| 3 | Download the archive, compare the checksum, unpack it, `Unblock-File` | `install.ps1` downloads and verifies the MSI and the modules |
| 4 | Open PowerShell as administrator | The installer offers to restart itself with administrator rights |
| 5 | Run `Test-Prerequisites.ps1` and read the list | Module `Prerequisites`, always runs first |
| 6 | Download and install MySQL and the Visual C++ runtime, choose a root password | Module `MySql` |
| 7 | Set `bind-address` and `mysqlx` in `my.ini` | Module `MySql`, with a diff |
| 8 | Run `Initialize-Database.ps1`, type the root password | Module `Database`; the password is only needed for a MySQL server that exists already |
| 9 | Run `New-WebCertificate.ps1` | Module `Certificate` |
| 10 | Run `Install-TicketService.ps1` | MSI and the modules `Application` and `Firewall` |
| 11 | Run `--create-admin`, copy the one-time password, sign in, type a new password twice | First-run setup, one password field |
| 12 | Run `Initialize-LdapsCertificate.ps1` and `Initialize-LabDirectory.ps1` | Modules `Certificate` and `ActiveDirectory` |
| 13 | Copy server, base DN, OU, account, password and CA file into the administration, test, switch the simulation off | The installer hands the values over; the setup shows them as "Already configured" |
| 14 | Enter departments and users one by one | First-run setup, several at once |
| 15 | Restart the service after a change of `config.toml` | The installer restarts it. In the administration it stays a manual step, because the page would lose its own server |
| 16 | Trust `web.pem` on the computers of the users | **Stays manual.** It changes other computers. The installer prints the file and names the group policy |
| 17 | Store a copy of `config.toml` in a safe place | **Stays manual.** Only a person knows a safe place outside the server |

## Order and branches

Every line is at least one branch and one pull request. The application works after each merge.

| Stage | Result |
|---|---|
| 1. Languages | Texts in `locales/*.toml` with descriptive keys, `go-i18n`, a language per person, `locale new` and `locale check` |
| 2. Configuration | `config set` with diff and backup that keeps comments, `[password_policy]`, one password field |
| 3. API | Shared rules for lists, errors, `Idempotency-Key`, `ETag` and limits; all actions; comments; `/metrics`; coverage test |
| 4. API page | Swagger UI delivered with the program, test token |
| 5. First-run setup | Setup mode with a one-time code, eight steps |
| 6. Installer | `install.ps1` and the eight modules, `dependencies.json`, `install-state.json`, Pester tests in 5.1 and 7 |
| 7. MSI | WiX project, Windows job in CI and in the release workflow |
| 8. About window | `<dialog>`, `/about` stays |
| 9. End | Documents, checklist for the run on a clean Windows Server 2025 |

## Design

**Languages.** A text in the code is a key such as `ticket.action.complete`. `internal/texts` loads the built-in files and those in
`C:\ProgramData\SurrwerkTickets\locales`. The language of a request travels in its context: profile, then browser, then the
default of the installation. History and audit records are evidence and are written once, so they use the default of the installation.
An email uses the language of its recipient.

**Configuration.** One Go package changes single lines of a TOML file and leaves comments and order alone. The command line, the
first-run setup and the administration all use it, so all three show the same diff.

**API.** Handlers call the same functions of `tickets`, `admin` and `accounts` as the pages. A table lists every action of the
interface with its endpoint; a test compares it with the routes.

**Setup.** The service also starts without a configuration or without an administrator. It then serves only `/setup`, only to
the server itself, and only with the code.

**Installer.** `install.ps1` asks, builds a plan from the `test` functions of all modules, shows it, and calls the modules. A
module never asks and never prints a plan itself. That keeps `-WhatIf`, `-Unattended` and the tests simple.

## What this computer cannot test

There is no clean Windows Server 2025, no domain controller and no MySQL here. MySQL runs in CI, the MSI on a Windows runner.
Everything else on the server stays open until somebody works through the checklist in `docs/test-report.md`.
