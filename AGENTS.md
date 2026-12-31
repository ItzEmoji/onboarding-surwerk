# Guide for AI agents

Read this before you change anything. It explains what the project is, how the code fits together, which rules must
never break, and how to make the most common changes. Detailed documents are linked where they matter.

## 1. The project in short

Surrwerk Tickets is a ticket system for the onboarding and offboarding processes of the fictional Surrwerk AG. A BPMN
model defines both processes. The program runs them: when a process reaches a human task, the responsible team gets a
ticket; automatic steps run by themselves, including creating and disabling Active Directory accounts.

- **It is a school project** (Swiss ICT module M431). It is presented and graded, not used in production. Somebody must
  be able to explain every part, so clear code beats clever code, and small beats complete.
- **The BPMN file is the source of truth:** [`docs/bpmn/Onboarding_Surrwerk.bpmn`](docs/bpmn/Onboarding_Surrwerk.bpmn).
  A test compares it with the code.
- **Stack:** Go (version in [`go.mod`](go.mod)), `net/http`, `html/template`, plain CSS and JavaScript, MySQL 8.4,
  LDAPS, PowerShell 7.0. One Windows binary with everything embedded. No Node, no Docker, no web framework, no ORM.
- **Target:** one Windows Server 2025 that is also the domain controller. Tests and demo mode need none of that.

### Words you need

| Term | Meaning |
|---|---|
| Case (German: Vorgang) | One run of a process for one person. `EIN-2027-0001` is an onboarding, `AUS-2027-0001` an offboarding |
| Ticket | One piece of work in a case, e.g. `EIN-2027-0001-03`. It exists only once the process has reached its task |
| Element | A node of the BPMN model, always named by its ID: `T_Rolle`, `G_Join1`, `I_IBAN`. Offboarding IDs contain a `2`: `T2_Sperren` |
| Token | Marks where a case is. Ended tokens stay stored and are the trace of the path |
| Job | An automatic step that talks to AD. Stored first, executed later by the worker |
| Timer | Makes a token wait until a point in time |
| Role | The team that receives a ticket: HR, Department (supervisor), IT, Facility services, Finance, Development, Administrator |

## 2. Commands

Run everything from the root of the repository. The development computer runs Windows and has no `make`, `gcc` or `gh`,
so use the plain commands.

| Purpose | Command |
|---|---|
| All tests | `go test ./...` |
| One test | `go test ./internal/tickets -run TestReminder_B_Frist` |
| Static check | `go vet ./...` |
| Lint, if installed (CI always runs it) | `golangci-lint run` |
| Check the API description | `go test -count=1 -run TestOpenAPI ./internal/web` |
| Build | `go build -o out/surrwerk-tickets.exe ./cmd/surrwerk-tickets` |
| Demo | `go run ./cmd/surrwerk-tickets --demo` |
| Demo of the first-run setup, with an empty installation | `go run ./cmd/surrwerk-tickets --demo --setup` |
| Demo while working on templates and CSS | `go run ./cmd/surrwerk-tickets --demo --assets internal/web` |
| Renew the licence list after a changed dependency | `go generate ./internal/about` |
| Renew the file for Power Automate after a change of `openapi.json` | `go run ./tools/connector` |
| Renew the permissions in `openapi.json` and `docs/api-permissions.md` | `go test ./internal/web -run "TestOpenAPI_Permissions\|TestDocs_Permissions" -update` |
| Release archive | `go run ./tools/dist` (**deletes the whole `out/` folder first**) |
| PowerShell tests | `Invoke-Pester powershell/tests, installer/tests` (needs Pester 5) |
| Checksums of `out/` again, after the MSI was added | `go run ./tools/dist checksums` |

**Demo mode** needs no database, AD or configuration. It listens on <http://127.0.0.1:8080> (`--port` changes that) and
keeps its data in memory. The password of every user is `demo`:

| User | Role | User | Role |
|---|---|---|---|
| `admin` | Administrator | `beat.huber` | Facility services |
| `anna.keller` | HR | `monika.graf` | Finance |
| `hans.meier`, `petra.wolf` | Department | `sven.arnold` | Development |
| `reto.frei` | IT | `lina.vogt` | no team |

With `--assets`, templates and static files are read from disk, so a reload shows changes. Go code still needs a restart.

**Tests that are off by default:**

- MySQL: set `SURRWERK_TEST_DSN`. The tests **drop and recreate the database named in it**. Only ever use an empty test database.
- Real AD: `SURRWERK_TEST_AD=yes`. This changes a real domain. Never switch it on without being asked to.
- The race detector (`go test -race ./...`) needs a C compiler and runs in CI.

If you could not run one of these, say so. Do not claim that it passed.

## 3. Architecture

```text
Browser ─┐
         ├─> internal/web ──> internal/tickets ──> internal/process   (engine and definitions)
Scripts ─┘        │                 │
                  │                 ├──> internal/store       MySQL or memory
                  │                 └──> internal/directory   LDAPS or simulation
                  └─> internal/admin
internal/app connects the parts and runs the background worker
```

| Path | Contents |
|---|---|
| `cmd/surrwerk-tickets` | Entry point, flags, Windows service |
| `internal/model` | Data types. Their `db` tags define the columns. `permissions.go` defines every permission of the API and the roles |
| `internal/process` | Both processes as data (`onboarding.go`, `offboarding.go`), the token engine, progress and sections for display |
| `internal/tickets` | **All business rules**: starting, completing, permissions, fields, notifications, the worker for timers and jobs |
| `internal/store` | `Store` interface with a MySQL and an in-memory version, migrations runner |
| `internal/directory` | `Directory` interface with an LDAPS and a simulated version, login names, passwords |
| `internal/accounts` | Account types, login and its limits, passwords, AD synchronisation, the last administrator |
| `internal/about` | Author, repository, licence and the generated list of third-party software. Renew it with `go generate ./internal/about` |
| `internal/password` | Rules for the passwords of local accounts, generating passwords |
| `internal/sso` | Sign-in at an OpenID Connect provider. The account rules for it are in `internal/accounts/sso.go` |
| `internal/scim` | SCIM 2.0 server for SSO accounts and groups |
| `internal/metrics` | Metrics for Prometheus, counting wrappers around the store and the directory |
| `internal/pictures` | Profile pictures: checking, cropping, Gravatar |
| `internal/admin` | Users, master data, saving settings |
| `internal/settings` | Definition, default and validation of every setting |
| `internal/texts` | The key of every text (`texts.go`), choosing the language, reading and checking the language files |
| `locales` | Every text for people, one file per language. English is the reference |
| `internal/web` | Pages, REST API, templates, CSS, JavaScript, `openapi.json`, the workflow graph |
| `internal/app` | Wiring, demo mode, background work, end-to-end tests over HTTP |
| `internal/demo` | Sample data for demo mode **and tests** |
| `internal/calendar`, `iban`, `secret`, `notify`, `config`, `version` | Working days and Swiss time, IBAN check, encryption, outbox and SMTP, `config.toml` with its line editor and diff, version |
| `migrations` | SQL files, embedded in the binary |
| `powershell` | Scripts that call the API, `setup/` for the manual installation, `tests/` |
| `installer` | `install.ps1`, one file per module with `Test`, `Install`, `Repair` and `Uninstall`, `dependencies.json`, `msi/` for WiX, `tests/` |
| `testdata/ibans.json` | IBAN examples shared by the Go and PowerShell tests |
| `tools/connector` | Converts `openapi.json` into `docs/connector.swagger.json` for Power Automate; a test compares them |
| `tools/dist` | Builds the release archive |

### How a ticket is completed

1. The web page or API handler calls `tickets.Service.Complete`.
2. `onTicket` checks that the ticket exists, that the actor may change it and that it is open.
3. `change` opens a transaction and **locks the case**, then checks the ticket again.
4. `complete` validates the input against the fields of the task and runs its `apply` function.
5. The engine ends the token and moves on until every path waits for a ticket, timer, job or join.
6. Everything is saved in one transaction: ticket, tokens, follow-up tickets and history. Then the worker is woken.

### How an automatic AD step runs

`T_AD`, `T_Rechte` and `T2_Sperren` only store a job. The worker (`RunDue` in `internal/tickets/worker.go`) claims the job
in one transaction, calls the directory **without an open transaction**, and records the result in another. If the step
fails, IT gets a ticket with the status "Fehlgeschlagen"; completing that ticket means "try again". Other paths continue.
A job that was interrupted by a restart runs again, so every directory operation must be repeatable.

All other automatic steps run directly inside the transaction, in `work.Automatic` (`internal/tickets/behaviour.go`).

## 4. Rules that must not break

**Process**

1. The code follows the BPMN model: elements, names, lanes, flows. Never change `onboarding.go` or `offboarding.go` to
   something the model does not contain, and never change the model without being asked to.
2. `Name` in the process definition is the exact German label of the model, including odd hyphens. The German interface
   shows it, the English one the title from `internal/process/titles.go`. The ticket page also shows the BPMN ID.
3. No workshop or high-voltage access without the confirmed training from `T_HV`. This is checked in several places
   (`applyProfile`, `badgeDetails`, `grantRights`). Nobody can bypass it, not even an administrator or the API.
4. Offboarding ends only after the account state was read back and shows that the account is disabled and has no groups.

**Data and transactions**

5. Every change to a running case goes through `Service.change`, because the lock makes a join continue exactly once.
6. A function passed to `Store.Update` may run again after a deadlock. It must have no effects outside the transaction
   and must reset variables that it fills outside.
7. Never call LDAP or SMTP inside a transaction, and never start a transaction inside another one. The in-memory store
   uses one lock, so nesting them blocks forever.
8. Never edit a migration that has been released. Add a new file.
9. The audit log is only ever appended to. Master data is deactivated, not deleted, because old cases refer to it. Only
   sections with `CanDelete` in `internal/admin/sections.go` allow deleting.

**Privacy and security**

10. Only HR, Finance and administrators may know about the IBAN, including whether its check failed. Everywhere else
    it is masked or missing. History lines are hidden from other teams if they belong to the loop `ibanSteps` (`views.go`) or
    **contain the word "IBAN"**, so every other history line about the bank account must contain that word.
    A token shows the whole number only with `iban:view`, and only if its owner has one of these roles.
11. The initial password is encrypted, shown exactly once, and never returned by the API or written to a log.
12. Everybody who is logged in may read all cases and tickets and comment on them. Only the responsible team and
    administrators may change them. The server checks this; hiding a button is not enough.
13. Every API request needs a token, also from the server itself. Keep the checks in `guard`: token, permission (only `Grant.Allows` decides), caller
    address, JSON only, no CORS. A token is shown once, stored as a hash, and never put into an address or a log.
    Never trust headers such as `X-Forwarded-For`.
14. LDAP uses LDAPS with certificate verification, always. The program changes nothing outside the target OU and never
    deletes AD objects. A failed connection never falls back to the simulation.
    The setup mode (`internal/web/setup.go`) is open only without an administrator, only from the server and only with the code.
    Once completed, it must never open again.
15. Demo mode must not contain any way to reach a real database or LDAP server.
16. The Content Security Policy allows no inline styles, inline scripts or external sources. Do not loosen it.
17. Never commit secrets, `config.toml`, keys or certificates.

**Out of scope:** messages to the new employee, budget rejection, test transfers, Exchange, real ERP, bank, supplier or
badge interfaces, a general workflow engine or process editor. Write other ideas into
[`docs/decisions.md`](docs/decisions.md) under "Possibilities" instead of building them.

## 5. Conventions

### Language

| What | Language |
|---|---|
| Interface texts, error messages, history, notifications | In `locales/en.toml` and `locales/de.toml`, never in the code. The code uses the key: a constant in `internal/texts/texts.go`, or `{{t "area.key"}}` in a template. Quote with “ ” in English and « » in German |
| Log file, scripts, `openapi.json` | English |
| Documentation, code, comments, tests, commits, pull requests | English |
| `docs/de/` | German version of the documents, Swiss spelling. Update it in the same branch as the English one, which is binding |
| BPMN file and the labels taken from it | German, unchanged |

Everybody reads in their own language (`request.lang`, `Actor.Language`). History, audit log and API use the one of the installation (`texts.Current`).
Pass a `texts.Phrase` around and call `In(language)` where it is shown; `texts.Say` does this for errors. Never build a sentence from fragments, use
placeholders. German uses Swiss spelling and “Sie”.

Dates look like `1 Feb 2027` or `01.02.2027` (`Language.Day`). The German labels of the BPMN model stay in the process definition. Old German addresses redirect
(`internal/web/redirects.go`).

### Go

- Every package and exported identifier has a doc comment; the linter checks it. Other comments explain why, not what.
- Take the time from `Service.Now`, never from `time.Now()` in business logic. Store UTC, calculate in `calendar.Zone`.
- Use `model.Date` for calendar days and `time.Time` for points in time.
- Return `*tickets.Error` (through `fail` or `invalidField`) for problems the user can solve. Its message is shown as it
  is. Every other error becomes a general message, and the details go to the server log.
- Error messages for people may start with a capital letter. The linter is configured for that.
- Validate on the server with `Field` and `Check`. The browser checks are only a convenience.
- Avoid new dependencies. If one is necessary, its license must fit GPLv3; explain it in `docs/decisions.md` and list it
  in `docs/dependencies.md`.

### Web interface

Read [`PRODUCT.md`](PRODUCT.md) and [`DESIGN.md`](DESIGN.md) before you change how something looks.

- Colours only as custom properties from the top of `internal/web/static/app.css`, each with a light and a dark value.
- Orange means live or open, green means done. No state is shown by colour alone.
- One primary button per page. Pages must work without JavaScript, by keyboard, and from 768 to 1920 px.
- Fonts and icons are local. Icons are symbols in `layout.html`, used with `{{template "icon" "name"}}`.
- Shared parts (`fields`, `details`, `status`, `ibanflag`) are defined in `layout.html`. Use them again.

### PowerShell

Scripts must run on PowerShell 7.0: no features from later versions. Every script has `#Requires -Version 7.0`,
comment-based help and, if it changes something, `-WhatIf`. `installer/` must also run in
Windows PowerShell 5.1 and contains only ASCII. `install.ps1`, `powershell/setup` and `installer/tests/Test-*.ps1` change a real server. Never run them
without explicit permission; the job `installer` in CI does it on a throwaway server.

### Tests

- Write the test with the code. For a bug, first write a test that fails because of it.
- `go test ./...` must pass without setup, configuration or internet access.
- Never wait with `time.Sleep`; move the test clock. Never weaken or skip a test to make it pass.
- Check what a user would notice: ticket status, history, account state. Name the scenario, and the BPMN ID if there is one:
  `TestOnboarding_WithoutTraining_RefusesWorkshopAccess`.

| To test | Start from |
|---|---|
| Business rules | `setup` in `internal/tickets/tickets_test.go`: in-memory store, controllable clock, directory with faults |
| Pages | `startDemo` and `open` in `internal/app/app_test.go`: a logged-in browser |
| REST API | `internal/app/api_test.go` |
| Storage | `forEachStore` in `internal/store/store_test.go`: runs against both stores |
| Engine only | `internal/process/engine_test.go` |

`TestEveryPageRendersForEveryRole` follows every link as every demo user, so a linked page is covered automatically.

## 6. Recipes

**Change what a ticket asks or does.** Edit its entry in `tasks()` in `internal/tickets/tasks.go`: `role`,
`instruction`, `fields`, `details` (read-only information) and `apply` (what completing it changes). The web form and the
API both use it. Then update the tests, `openapi.json` if an example changes, and the user guide.

**Follow a change of the BPMN model.** Only if the model itself was changed on request:

1. Elements and flows in `internal/process/onboarding.go` or `offboarding.go`
2. The behaviour: `tasks` for human tasks and message events, `Automatic`, `Decide` or `DueAt` in `behaviour.go`, and
   `runJob` in `worker.go` if the step talks to AD
3. The section in `internal/process/progress.go` and the position in `graphPlaces` in `internal/web/graph.go`
4. A default due date in `dueOffsets` in `internal/settings/settings.go`, if a ticket needs one
5. The table in `docs/process.md`

Tests fail if an element, its behaviour, its section or its place in the graph is missing.

**Add a status, role or kind.** Store a code such as `in_progress`, never a text for people. Its texts belong into the
language files, in the table of its kind, such as `ticket_status`.

**Add or change a text.** Add a key with a descriptive name to `locales/en.toml` and `locales/de.toml`, with a comment if a translator needs context, and
a constant in `internal/texts/texts.go` if Go code uses it. The tests in `internal/texts` find what is missing, unused or has other placeholders.

**Add a column.** Add the field with its `db` tag in `internal/model/model.go`, and a new file such as
`migrations/0002_short_name.sql`. Statements are separated by a semicolon at the end of a line. MySQL cannot roll back
schema changes, so a file must be repeatable; put an `ALTER TABLE` alone in its own file. A new **table** also needs a
field in `store.Tx` and an entry in both `memoryTx` and `mysqlTx`. Run the storage tests with MySQL, because the
in-memory store does not notice a missing migration.

**Add a setting.** Add a key and a `Definition` in `internal/settings/settings.go`. The administration shows it
automatically in its group. Check whether it needs its own validation, and describe it in `docs/admin.md`.

**Change `config.toml` from the program.** Only through `config.File`: `Plan` checks the change and returns the diff without secrets, `Apply` makes the backup
and writes. A new entry needs a field with a `toml` tag, a line in `config.example.toml` and one in `docs/configuration.md`.

**Change the installer.** Say in `Test-X` what is wrong; plan, status and repair follow from it. Record what `Install-X` creates with `Add-Created`, and remove only that
in `Uninstall-X`. Modules never ask. What a person can choose, the checks and the order are in `modules/Uninstall.ps1`. A new table goes into `$OwnTables` in `modules/Database.ps1`; a test compares it with the migrations. Add a simulated test to `installer/tests/Installer.Tests.ps1` and a real check to `Test-Installer.ps1`.
A component that can be removed also needs its line in `msi/Uninstall.wxs` and `msi/actions/Actions.cs`; a test compares them. `-FromMsi` is the way from the MSI to the modules: lines that start with `@` go to its pages.

**Add a page.** Add the handler and its route in `pageRoutes` (`server.go`) or `adminRoutes` (`admin.go`), and a template
that defines `content`. Page handlers require a login, admin routes also the administrator role. Link the page.

**Add an API endpoint.** Everything that the interface can do must be possible through the API. A new page or form needs an endpoint in `apiRoutes`
(`internal/web/api_routes.go`) that calls the same function, a permission from `internal/model/permissions.go` with its label in both
language files, its description in `openapi.json` with a summary and an `x-powershell` example,
and a row in `docs/api-coverage.md`. Tests compare the three. The permissions in `openapi.json` and in
`docs/api-permissions.md` are written by the tests with `-update`. Lists use `writeList`, creating uses `once()`, changes of shared data use `ETag` and `If-Match`.

## 7. Git and pull requests

- Never commit to `main`. Use one branch per subtask from the current `main`: `feat/short-name`, `fix/short-name`, `docs/short-name`.
- [Conventional Commits](https://www.conventionalcommits.org/) with a body that says what changed and why:
  `fix(web): show open steps of a cancelled case as cancelled`. Common scopes: `process`, `db`, `ldap`, `api`, `web`,
  `admin`, `ps`, `service`, `config`.
- Every commit is signed with the GPG key that is already configured. If signing fails, stop and report the error. Never
  use `--no-gpg-sign`, create a key or ask for the passphrase.
- Pull requests need green checks and are merged with a **merge commit**. No squash and no rebase, because they would
  replace the signed commits. No force-push to `main`.
- release-please maintains `CHANGELOG.md`, `version.json` and the release pull request. Do not edit these files, and
  never merge the release pull request; the owner decides about releases.
- Do not change or move `LICENSE.md`.

## 8. Before you say it is done

- [ ] `go vet ./...` and `go test ./...` pass
- [ ] Changed Go files are formatted with `gofmt`
- [ ] New behaviour has a test
- [ ] Visible changes were checked in demo mode, in light and dark, as the affected role
- [ ] The affected documents are updated (see below)
- [ ] An important decision has an entry in `docs/decisions.md`
- [ ] The report names everything that was not tested, such as MySQL, real AD or the Windows service

## 9. Where to read more

| Question | Document |
|---|---|
| What does each BPMN element do, and which test covers it? | [`docs/process.md`](docs/process.md) |
| Why was it built this way? | [`docs/decisions.md`](docs/decisions.md): read it before you "fix" something that looks odd |
| Who are the users, and what matters to them? | [`PRODUCT.md`](PRODUCT.md) |
| How should it look? | [`DESIGN.md`](DESIGN.md) |
| How is it installed, updated and repaired? | [`docs/installation.md`](docs/installation.md) |
| How is it uninstalled, and what protects the data? | [`docs/uninstall.md`](docs/uninstall.md) |
| How is it operated? | [`docs/admin.md`](docs/admin.md) |
| How does the first-run setup work? | [`docs/first-run-setup.md`](docs/first-run-setup.md) |
| How do accounts, sign-in and sessions work? | [`docs/authentication.md`](docs/authentication.md) |
| How does single sign-on work? | [`docs/entra-id.md`](docs/entra-id.md) |
| What is in `config.toml`, and how is it changed? | [`docs/configuration.md`](docs/configuration.md) |
| How is a language added? | [`docs/translations.md`](docs/translations.md) |
| How does SCIM work? | [`docs/scim.md`](docs/scim.md) |
| How do Microsoft Forms start a case? | [`docs/power-automate.md`](docs/power-automate.md) |
| How do API tokens work, and which rules have all endpoints? | [`docs/api.md`](docs/api.md) |
| Which permissions are there, and what do they open? | [`docs/api-permissions.md`](docs/api-permissions.md) |
| Which endpoint belongs to which page? | [`docs/api-coverage.md`](docs/api-coverage.md) |
| Which metrics are there? | [`docs/metrics.md`](docs/metrics.md) |
| How do the teams use it? | [`docs/user-guide.md`](docs/user-guide.md) |
| How is it presented? | [`docs/demo.md`](docs/demo.md) |
| What was really tested, and what is still open? | [`docs/test-report.md`](docs/test-report.md): enter only results you have observed |
| What was the original assignment? | [`docs/prompts/`](docs/prompts/): background; later decisions replace parts of it |

If this file and the code disagree, the code is right. Correct this file in the same branch.
