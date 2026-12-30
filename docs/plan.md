# Implementation plan

This is the plan of the first version. It is based on [`docs/prompts/1.md`](prompts/1.md); the binding process model is
[`docs/bpmn/Onboarding_Surrwerk.bpmn`](bpmn/Onboarding_Surrwerk.bpmn). Accounts, SSO and English follow in
[plan-auth.md](plan-auth.md).

## Starting state (checked on 25 December 2026)

| Item | Finding |
|---|---|
| Operating system | Windows 11 Pro, no domain: development computer, not the target server |
| PowerShell | 7.7.1, the target is 7.0 |
| Go | 1.27.5 |
| GPG | Key `2B69366CC04B4ED3` present, Git already uses Gpg4win |
| MySQL, LDAPS (636), domain | Not present |
| Ports 389, 636, 3306, 8080 | Not in use |
| `gh`, `make`, `gcc` | Not installed; pull requests go through the GitHub connection |
| Pester | Only 3.4.0 (Windows PowerShell) |
| Existing scripts | None |

Consequence: everything except real AD, the Windows service and PowerShell 7.0 can be checked here. These three items are
checked later on the server, and the test report lists them as open until then.

## Structure

| Package | Task |
|---|---|
| `internal/model` | Data types |
| `internal/store` | Storage: MySQL and memory behind the same interface |
| `internal/process` | Process definitions as data and a small token engine |
| `internal/tickets` | Business logic: cases, tickets, rights, rules |
| `internal/directory` | Active Directory: LDAPS and simulation |
| `internal/notify` | Outbox and SMTP |
| `internal/web` | Web pages and REST API |
| `internal/app` | Wiring, background work, demo data |

## Order

1. Foundation: configuration, storage, migrations, CI
2. Process engine and conformance test
3. Cases and tickets
4. Web interface
5. Complete onboarding, demo mode
6. Complete offboarding, audit record
7. Administration
8. Active Directory over LDAPS
9. REST API, PowerShell, Windows service
10. End-to-end tests and documentation
