# Surrwerk Tickets

[Source code](https://github.com/itzemoji/onboarding-surwerk) · Built by [itzemoji](https://github.com/itzemoji) · [GNU General Public License v3.0](LICENSE.md)

Ticket system for the onboarding and offboarding process of the fictional Surrwerk AG. It implements the BPMN model of the
company: every task becomes a ticket for the responsible team at the right time, accounts and rights are created
automatically in Active Directory, and every offboarding ends with an audit record.

Deutsche Dokumentation: [docs/de/README.md](docs/de/README.md)

> School project for module M431. Surrwerk AG is a fictional company. **Not intended for production use.**

![A running onboarding, light appearance](docs/images/case.png)

![The same onboarding, dark appearance](docs/images/case-dark.png)

| Light | Dark |
|---|---|
| ![Ticket list, light](docs/images/my-tickets.png) | ![Ticket list, dark](docs/images/my-tickets-dark.png) |

## Installation

On a Windows Server 2025. **Create a snapshot of the VM first.** Everything else, such as MySQL and the certificate, is installed for you.

**With the script**

1. Download `install.ps1` from the [latest release](https://github.com/ItzEmoji/onboarding-surwerk/releases/latest).
2. Open PowerShell in that folder and run `powershell -ExecutionPolicy RemoteSigned -Command "Unblock-File .\install.ps1; .\install.ps1"`.
3. Choose **Install** and answer the questions. Enter takes the suggestion.
4. Read the plan and confirm it.
5. The browser opens. Follow the [first-run setup](docs/first-run-setup.md).

**With the MSI**

1. Download `SurrwerkTickets-<version>.msi` from the [latest release](https://github.com/ItzEmoji/onboarding-surwerk/releases/latest) and [compare its checksum](docs/installation.md#is-the-file-genuine).
2. Double-click it and follow the pages. Leave **Continue setup** selected at the end.
3. Continue with step 3 above.

**By hand:** the archive contains a script for every step, see [Manual installation](docs/installation.md#manual-installation).

The installer also checks, repairs, updates and uninstalls. [docs/installation.md](docs/installation.md) describes every question, the
installation without internet or without questions, and what is created where.

## Try it in one minute

Demo mode needs neither MySQL nor Active Directory nor a configuration:

```powershell
./surrwerk-tickets.exe --demo
```

The program is in the `.zip` of the release. Then open <http://127.0.0.1:8080> and sign in as `admin` with the password `demo`. The program prints the users of the
other teams when it starts. All data is lost when it stops. [docs/demo.md](docs/demo.md) is the script for a presentation.

## Features

- Onboarding and offboarding exactly as in the BPMN model, with parallel paths, deadlines and loops
- The workflow of every case as a moving graph: green is done, orange is open
- Light and dark appearance
- A separate ticket list for HR, Department, Development, IT, Facility services and Finance
- AD account, groups and locking over LDAPS, or as a simulation (default)
- IBAN check, device inventory, badge time window, reminders
- Audit record with the state that was read back from AD after locking
- REST API with a description at `/api/docs`, and scripts for PowerShell 7.0

## Structure

```mermaid
flowchart LR
    Browser --> Web
    PS[PowerShell scripts] -->|REST API| Web
    subgraph Program[surrwerk-tickets.exe]
        Web[Web interface and API] --> Logic[Cases and tickets]
        Logic --> Engine[Process engine]
        Work[Background work] --> Logic
        Logic --> Storage{{Storage}}
        Work --> Directory{{Directory}}
        Work --> Mail[Outbox]
    end
    Storage --> MySQL[(MySQL)]
    Storage -.Demo.-> RAM[Memory]
    Directory -->|LDAPS| AD[(Active Directory)]
    Directory -.Default.-> Sim[Simulation]
    Mail --> SMTP
```

[docs/plan.md](docs/plan.md) describes the folders, [docs/decisions.md](docs/decisions.md) the important decisions.

## Configuration

`C:\ProgramData\SurrwerkTickets\config.toml` only contains what the program needs to start: address, database, log,
key and language. The template is [config.example.toml](config.example.toml). Everything else is in the administration.

Pages appear in the language of the browser, English or German, or as chosen in the profile. You can
[add a language](docs/translations.md) without programming. [More](docs/admin.md#language)

| Option | Effect |
|---|---|
| `--config <path>` | Another configuration file |
| `--demo` | Demo mode, only reachable on this computer |
| `--port <port>` | Port for demo mode, default 8080 |
| `--assets <folder>` | Only with `--demo`, for development: read templates and styles from a folder on every request, e.g. `internal/web` |
| `--setup` | Only with `--demo`: show the first-run setup of an empty installation |
| `--create-admin <name>` | Set up an administrator or reset their password |
| `--version` | Show the version |

## Scripts and REST API

Every request to the API needs a token. Create one in the user menu under **API tokens**, then enter it once per window:

```powershell
$env:SURRWERK_API_TOKEN = Read-Host 'API token' -MaskInput
```

```powershell
./powershell/New-Onboarding.ps1 -FirstName Lea -LastName Müller -EntryDate 2027-02-01 -Function 'Administrative assistant' `
    -Department Finance -Supervisor hans.meier -Workload 80 -Location Headquarters -Iban 'CH93 0076 2011 6238 5295 7'

./powershell/New-Onboarding.ps1 -CsvPath ./onboardings.csv -WhatIf

./powershell/Start-Offboarding.ps1 -Person lea.mueller -ExitDate 2027-06-30 -LastWorkDay 2027-06-25
```

An offboarding is only possible for people whose onboarding is done in the system.

The whole process also works without the web interface:

```powershell
. ./powershell/Invoke-TicketApi.ps1
(Invoke-TicketApi /api/v1/cases).cases | Format-Table caseNumber, employee, status
```

The program shows all endpoints with examples to copy at `/api/docs`. Tokens, permissions and
limits: [docs/api.md](docs/api.md).

## Development

You only need Go in the version from [go.mod](go.mod).

| Purpose | With `make` | Without `make` (Windows) |
|---|---|---|
| Tests | `make test` | `go test ./...` |
| Check the API description | `make check-api` | `go test -count=1 -run TestOpenAPI ./internal/web` |
| Build the program | `make build` | `go build -o out/surrwerk-tickets.exe ./cmd/surrwerk-tickets` |
| Build the release archive | `make dist-all` | `go run ./tools/dist` |
| Check the scripts and the installer | | `Invoke-Pester powershell/tests, installer/tests` (Pester 5) |

`make test` also looks for data races. That needs a C compiler and therefore mostly runs in CI. Two groups of tests are
off without environment variables:

- **MySQL:** `SURRWERK_TEST_DSN`, e.g. `root:password@tcp(127.0.0.1:3306)/surrwerk_test?parseTime=true`. Only use an empty test database.
- **Real AD:** `SURRWERK_TEST_AD=yes` and the variables from [realad_test.go](internal/directory/realad_test.go). The test leaves a disabled account in the lab OU.

**Workflow:** one branch per subtask, signed commits after [Conventional Commits](https://www.conventionalcommits.org/),
a pull request, and a merge commit after green checks. From these, release-please maintains a pull request with the
version and the changelog. Merging it creates the release with MSI, `install.ps1`, archive and checksums.
The checks install the program for real on a throwaway Windows Server of GitHub, with MySQL but without Active Directory.

- In the repository settings, Actions → General → "Allow GitHub Actions to create and approve pull requests" must be on.
- The workflow uses the built-in `GITHUB_TOKEN`. The checks may therefore not start by themselves on the release pull request.

## Troubleshooting

| Problem | Solution |
|---|---|
| The service does not start | Event Viewer → Windows Logs → Application, source `SurrwerkTickets`; then `surrwerk.log`. Often MySQL is not running yet; Windows tries again. |
| `… reachable from the network without HTTPS` | Create a certificate with `surrwerk-tickets.exe certificate <folder> <name>` and enter both files in `config.toml`, or set `listen = "127.0.0.1:8080"` to use it on the server only. |
| `port … is in use` | Demo: `--port 8090`. Service: change `listen` in `config.toml` and restart the service. |
| A script is blocked | `Get-ChildItem -Recurse *.ps1 \| Unblock-File` |
| A script reports 403 | Call from another computer: allow the address in Administration → API. |
| LDAPS fails | The server name must be in the certificate exactly like this, and the CA file must have issued it. |
| A step has failed | The ticket of IT names the cause. Remove it, then select "Try again". |
| Administrator password forgotten | `--create-admin admin` sets a new one. |

## Limits

- No Exchange: "mailbox" only means that the email address is in AD.
- ERP, supplier and badge system are not connected. The IBAN is calculated, not tested with a transfer.
- New employees receive no messages.
- No multi-factor sign-in.
- The [test report](docs/test-report.md) lists what has not been checked on a real server yet.

## Documents

| Document | Content |
|---|---|
| [installation.md](docs/installation.md) | Install, update, repair, uninstall, troubleshooting |
| [uninstall.md](docs/uninstall.md) | What an uninstall removes, backup, parameters |
| [process.md](docs/process.md) | Every BPMN element with its German label, English title, implementation and test |
| [user-guide.md](docs/user-guide.md) | Guide for every role |
| [api.md](docs/api.md) | API tokens, permissions, use from scripts |
| [api-coverage.md](docs/api-coverage.md) | Every action of the interface with its endpoint and permission |
| [metrics.md](docs/metrics.md) | Metrics for Prometheus |
| [configuration.md](docs/configuration.md) | Every entry of `config.toml`, changing it with a preview |
| [authentication.md](docs/authentication.md) | Account types, password rules, sessions, emergency access |
| [entra-id.md](docs/entra-id.md) | Single sign-on with Microsoft Entra ID or another provider |
| [scim.md](docs/scim.md) | SSO accounts and groups from an identity system |
| [power-automate.md](docs/power-automate.md) | Start cases with Microsoft Forms |
| [admin.md](docs/admin.md) | Settings, Active Directory, backup, service |
| [demo.md](docs/demo.md) | Presentation in 10 minutes |
| [test-report.md](docs/test-report.md) | Observed test results |
| [decisions.md](docs/decisions.md) | Decisions with reasons |
| [dependencies.md](docs/dependencies.md) | Modules in use and their licences |

## Licence

GPLv3, see [LICENSE.md](LICENSE.md).
