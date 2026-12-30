# Plan: accounts, SSO, SCIM, API tokens, profiles, Forms, English, About

This is the plan for [prompt 3](prompts/3.md). It replaces three earlier decisions: the API without a key, "SSO is out of
scope", and German as the language of the application.

## Starting state (30 December 2026, commit `07fb68a`)

- `go vet ./...` and `go test ./...` pass. The MySQL tests, the real-AD test and the race detector are off on the
  development computer; MySQL and the race detector run in CI.
- One account type: a user name with an optional bcrypt hash. If the local check fails, the same password goes to AD.
- Sessions live in memory for 12 hours. The API has no login; the caller's address decides.
- Statuses, roles and device states are stored as German words.

## Data model

| Table | Change |
|---|---|
| `users` | `type` (`local`, `domain`, `sso`), `account_key` (unique), `mapped_roles`, `department`, `employee_no`, `linked_to`, `must_change_password`, `session_epoch`, `last_login_at`, `external_id`, `picture`. The user name is no longer unique |
| `api_tokens` | New: kind (personal, service, SCIM), name, owner, permissions, hash (SHA-256, never the token), allowed source addresses, "require HR confirmation", and the times of creation, expiry, last use and revocation |
| `pictures` | New: re-encoded profile pictures, uploaded or fetched from Gravatar |
| `scim_groups`, `scim_requests` | New: groups from the identity provider, and the last requests for the administration |

**One key identifies an account.** `account_key` contains the type and the permanent identifier: `local:<internal ID>`,
`domain:<objectGUID>`, `sso:<issuer>#<subject>` or, for Entra ID, `sso:<tenant>/<object ID>`. The database rejects duplicates.
Renaming an account does not change its key. The user name of a local account is a separate attribute and must be unique
among local accounts. A local
and a domain account with the same name have different keys, so they never meet. The email address is never compared.

**Roles have a source.** `roles` contains what an administrator assigned, `mapped_roles` what a group or app role gave.
A person has both. Login and synchronisation only ever replace `mapped_roles`.

**Sessions stay in memory** (after a restart people log in again), but every session remembers the `session_epoch` of
its user. Increasing the number ends all sessions of the person at once, from any part of the program.

## Login flows

| Method | Flow |
|---|---|
| Local | Attempt limit → bcrypt → possibly "choose a new password" → new session |
| Domain | Attempt limit (below the AD lockout) → LDAPS bind → account by `objectGUID` → mapped groups → new session |
| SSO | Redirect with `state`, `nonce` and PKCE → library verifies the ID token → account by issuer and subject (Entra ID: check the configured tenant, then `tid` and `oid`) → mapped app roles → new session |

The user chooses the method. A password is only ever checked by the system the user chose.

## Migration of existing data

1. German statuses, roles and device kinds become codes (`Offen` → `open`, `Finanzen` → `finance`). The audit log and
   comments stay as they were written: the log is only ever appended to.
2. Accounts with a password become local accounts. Accounts without one become domain accounts with a temporary key.
   The first domain login with that name replaces it by the `objectGUID`.
3. IDs do not change, so tickets, comments and history keep their owner.
4. A test loads old data into the first schema, runs the later migrations and compares the result.

## Order of work

Every line is at least one branch and one pull request. The application works after each merge.

| Step | Branch | Content |
|---|---|---|
| 0a | `feat/language-codes` | Codes instead of German words in storage, English titles for BPMN elements |
| 0b | `feat/english-interface` | Texts, pages, addresses with redirects, scripts |
| 0c | `docs/english` | All documents, renamed files |
| 1 | `feat/account-types` | Types, keys, role sources, migration, last local administrator |
| 2 | `feat/login-methods`, `feat/https` | Separate login, limits, sessions, AD synchronisation, offboarding, HTTPS |
| 3 | `feat/api-tokens` | Tokens, permissions, HR confirmation, scripts, OpenAPI, demo token (breaking) |
| 4 | `feat/profile`, `feat/about-page` | Profile, pictures, Gravatar, About page |
| 5 | `feat/oidc` | OpenID Connect with Entra ID |
| 6 | `feat/scim` | SCIM server |
| 7 | `feat/forms` | `Import-FormsRequests.ps1`, Power Automate guide |
| 8 | `fix/security-review` | Review of these changes, test report, final check |

## Not planned

A language switch, MFA for local accounts, self-registration, logout through the provider's back channel, and SCIM as a
way to start a case.
