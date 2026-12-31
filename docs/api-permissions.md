# API permissions

What an API token may do consists of single permissions such as `comments:create`. The part before the colon is the resource, the part
after it the action. [`api.md`](api.md) explains tokens in general.

- **Levels** are a short form. *Read* contains all reading actions of a resource, *Write* contains *Read* and all writing actions. A
  different choice is shown as *Custom*.
- **Sensitive** actions belong to no level. They are chosen one by one, because they complete work, affect other people or open more rights.
- **A personal token never does more than its owner may do right now.** The program checks this with every request. A service token
  belongs to no team; an administrator has chosen its permissions.
- **Every endpoint needs exactly one permission.** The groups of settings have their own ones. If it is missing, the answer is `403` and names it.
- Some parts of an answer have a permission of their own, such as the history of a case. Without it they are empty, and `withheld` names them.
- Some fields of a user are sensitive: `password` needs `users:set-password`, `active` needs `users:deactivate`, and `roles` and `linkedTo` need `users:change-roles`.

The definition is [`internal/model/permissions.go`](../internal/model/permissions.go). The program refuses to start if an endpoint has no
permission from it. The tables below are written by `go test ./internal/web -run TestDocs_Permissions -update`.

## Restrictions

Restrictions say where, from where and when a token may do what its permissions allow.

| Restriction | In the API | Effect |
|---|---|---|
| Case type | `caseType` | Only onboarding or only offboarding |
| Departments | `departments` | Only cases of people in these departments. The token can start cases only for them |
| Lanes | `lanes` | Only tickets of these teams |
| Own tickets | `onlyAssigned` | Only tickets that are assigned to the owner. Not for service tokens |
| Addresses | `addresses.allow`, `addresses.deny` | Single addresses or networks, IPv4 or IPv6. An excluded address wins over an allowed one |
| Requests | `requestsPerMinute` | At most the limit in the settings |
| Validity | `validFrom`, `validUntil` | At most 365 days. Administrators can allow tokens without an end under **Administration → API** |

- **What is outside does not exist.** The answer is `404`, as for an unknown number. Lists, searches, totals, comments and history leave it out.
- **With lanes or own tickets, a token sees only a part of a case:** its tickets with their steps and history. Timers, comments on the case and
  the audit record belong to the whole case and are missing. It cannot cancel a case.
- **Some permissions show all cases** and do not work together with restrictions to cases or tickets: `metrics:view`, `audit-log:list`,
  `notifications:list-outbox`, `notifications:send` and `settings:load-samples`.
- **A token that does not work gets `401` without a reason:** unknown, expired, not valid yet, revoked or from a wrong address. The
  audit log contains the reason, at most once in ten minutes for each token and reason.
- **A token created by another token** gets its restrictions. They can only become narrower.

## Templates

`GET /api/v1/tokens/templates` returns starting points for a new token. Everything can be changed before it is created.

| Template | Permissions |
|---|---|
| Read only | *Read* for cases, tickets, comments and master data |
| Microsoft Forms and Power Automate | Only `cases:create`, with HR confirmation switched on |
| PowerShell onboarding | `cases:create`, and *Read* for cases, role profiles and departments |
| Comment bot | *Read* for tickets, and `comments:create` |
| Monitoring | Only `metrics:view` and `status:view` |
| Finance integration | *Read* for tickets and `tickets:complete`, only the lane `finance`, without whole IBANs |

## Examples

A token for Finance that works from one network for a quarter. `permissions` is either a list such as `["tickets:list"]`, or an
object with a level or a list of actions for each resource. Sensitive actions always stand by name, for example in `actions`.

```json
{
  "name": "Finance integration",
  "permissions": { "tickets": "read", "comments": ["list", "create"], "actions": ["tickets:complete"] },
  "restrictions": {
    "lanes": ["finance"],
    "addresses": { "allow": ["192.168.10.0/24"], "deny": ["192.168.10.99/32"] },
    "validFrom": "2027-01-04T00:00:00Z",
    "validUntil": "2027-03-31T22:00:00Z"
  }
}
```

An unknown permission, resource or field is refused with `422`, and the answer names it. What can a token do right now? It can ask itself:

```powershell
Invoke-RestMethod -Authentication Bearer -Token $token -Uri "$server/api/v1/tokens/verify"
```

<!-- generated -->

## Process

### Cases

| Permission | Level | Allows | Who | Endpoints |
|---|---|---|---|---|
| `cases:list` | Read | List cases | Everybody | `GET cases` |
| `cases:view` | Read | Show a case | Everybody | `GET cases/{caseNumber}` |
| `cases:create` | Write | Start cases | HR, Administrator | `POST onboardings`, `GET onboardings/fields`, `POST offboardings`, `GET offboardings/fields` |
| `cases:cancel` | **Sensitive** | Cancel cases | Administrator | `POST cases/{caseNumber}/cancel` |

### Case history and progress

| Permission | Level | Allows | Who | Endpoints |
|---|---|---|---|---|
| `case-history:view` | Read | Show steps and history | Everybody |  |

### Audit records

| Permission | Level | Allows | Who | Endpoints |
|---|---|---|---|---|
| `audit-records:view` | Read | Show the audit record of an offboarding | Everybody | `GET cases/{caseNumber}/audit` |

### Timers

| Permission | Level | Allows | Who | Endpoints |
|---|---|---|---|---|
| `timers:list` | Read | List waiting timers | Administrator | `GET timers` |
| `timers:fire` | **Sensitive** | Trigger timers now | Administrator | `POST cases/{caseNumber}/timers/{id}/fire` |

## Tickets

### Tickets

| Permission | Level | Allows | Who | Endpoints |
|---|---|---|---|---|
| `tickets:list` | Read | List tickets | Everybody | `GET tickets` |
| `tickets:view` | Read | Show a ticket | Everybody | `GET tickets/{ticketNumber}` |
| `tickets:complete` | **Sensitive** | Complete tickets | Everybody | `POST tickets/{ticketNumber}/complete` |
| `tickets:retry` | **Sensitive** | Retry failed automatic steps | Everybody | `POST tickets/{ticketNumber}/retry` |

### Ticket assignment

| Permission | Level | Allows | Who | Endpoints |
|---|---|---|---|---|
| `ticket-assignment:take` | Write | Take tickets | Everybody | `POST tickets/{ticketNumber}/take` |
| `ticket-assignment:release` | Write | Return tickets to the team | Everybody | `POST tickets/{ticketNumber}/release` |
| `ticket-assignment:assign` | Write | Assign tickets to a member of the team | Everybody | `POST tickets/{ticketNumber}/assign` |

### Comments

| Permission | Level | Allows | Who | Endpoints |
|---|---|---|---|---|
| `comments:list` | Read | Read comments on tickets | Everybody | `GET tickets/{ticketNumber}/comments` |
| `comments:list-on-cases` | Read | Read comments on cases | Everybody | `GET cases/{caseNumber}/comments` |
| `comments:create` | Write | Comment on tickets | Everybody | `POST tickets/{ticketNumber}/comments`, `POST comments/add` |
| `comments:create-on-cases` | Write | Comment on cases | Everybody | `POST cases/{caseNumber}/comments` |
| `comments:update` | Write | Change own comments | Everybody | `PATCH comments/{id}` |
| `comments:delete` | Write | Delete own comments | Everybody | `DELETE comments/{id}` |

### Bank account numbers

| Permission | Level | Allows | Who | Endpoints |
|---|---|---|---|---|
| `iban:view` | **Sensitive** | Read the whole IBAN | HR, Finance, Administrator |  |

## Master data

### Departments

| Permission | Level | Allows | Who | Endpoints |
|---|---|---|---|---|
| `departments:list` | Read | List entries | Administrator | `GET departments` |
| `departments:view` | Read | Show an entry | Administrator | `GET departments/{id}` |
| `departments:create` | Write | Create entries | Administrator | `POST departments` |
| `departments:update` | Write | Change entries | Administrator | `PATCH departments/{id}` |

### Locations

| Permission | Level | Allows | Who | Endpoints |
|---|---|---|---|---|
| `locations:list` | Read | List entries | Administrator | `GET locations` |
| `locations:view` | Read | Show an entry | Administrator | `GET locations/{id}` |
| `locations:create` | Write | Create entries | Administrator | `POST locations` |
| `locations:update` | Write | Change entries | Administrator | `PATCH locations/{id}` |

### Cost centres

| Permission | Level | Allows | Who | Endpoints |
|---|---|---|---|---|
| `cost-centres:list` | Read | List entries | Administrator | `GET cost-centres` |
| `cost-centres:view` | Read | Show an entry | Administrator | `GET cost-centres/{id}` |
| `cost-centres:create` | Write | Create entries | Administrator | `POST cost-centres` |
| `cost-centres:update` | Write | Change entries | Administrator | `PATCH cost-centres/{id}` |

### Role profiles

| Permission | Level | Allows | Who | Endpoints |
|---|---|---|---|---|
| `role-profiles:list` | Read | List entries | Everybody | `GET role-profiles` |
| `role-profiles:view` | Read | Show an entry | Administrator | `GET role-profiles/{id}` |
| `role-profiles:create` | Write | Create entries | Administrator | `POST role-profiles` |
| `role-profiles:update` | Write | Change entries | Administrator | `PATCH role-profiles/{id}` |

### Holidays

| Permission | Level | Allows | Who | Endpoints |
|---|---|---|---|---|
| `holidays:list` | Read | List entries | Administrator | `GET holidays` |
| `holidays:view` | Read | Show an entry | Administrator | `GET holidays/{id}` |
| `holidays:create` | Write | Create entries | Administrator | `POST holidays` |
| `holidays:update` | Write | Change entries | Administrator | `PATCH holidays/{id}` |
| `holidays:delete` | Write | Delete entries | Administrator | `DELETE holidays/{id}` |

### Devices

| Permission | Level | Allows | Who | Endpoints |
|---|---|---|---|---|
| `devices:list` | Read | List entries | Administrator | `GET devices` |
| `devices:view` | Read | Show an entry | Administrator | `GET devices/{id}` |
| `devices:create` | Write | Create entries | Administrator | `POST devices` |
| `devices:update` | Write | Change entries | Administrator | `PATCH devices/{id}` |

## Accounts

### Users

| Permission | Level | Allows | Who | Endpoints |
|---|---|---|---|---|
| `users:list` | Read | List users | Administrator | `GET users` |
| `users:view` | Read | Show a user | Administrator | `GET users/{id}` |
| `users:search-directory` | Read | Search the directory | Administrator | `GET directory` |
| `users:create` | Write | Create users | Administrator | `POST users` |
| `users:update` | Write | Change users | Administrator | `PATCH users/{id}` |
| `users:remove-picture` | Write | Remove profile pictures | Administrator | `DELETE users/{id}/picture` |
| `users:deactivate` | **Sensitive** | Deactivate and reactivate users | Administrator |  |
| `users:set-password` | **Sensitive** | Set the password of a local user | Administrator |  |
| `users:change-roles` | **Sensitive** | Change the roles of users | Administrator |  |

### Sessions

| Permission | Level | Allows | Who | Endpoints |
|---|---|---|---|---|
| `sessions:list` | Read | List the own sessions | Everybody | `GET profile/sessions` |
| `sessions:end-own` | Write | End the own sessions | Everybody | `DELETE profile/sessions` |
| `sessions:end` | Write | Sign out other people | Administrator | `DELETE users/{id}/sessions` |

### Own profile

| Permission | Level | Allows | Who | Endpoints |
|---|---|---|---|---|
| `profile:view` | Read | Show the own profile | Everybody | `GET profile` |
| `profile:view-pictures` | Read | Load profile pictures | Everybody | `GET pictures/{id}` |
| `profile:update` | Write | Change language and picture | Everybody | `PATCH profile`, `PUT profile/picture` |
| `profile:change-password` | Write | Change the own password | Everybody | `POST profile/password` |

### API tokens

| Permission | Level | Allows | Who | Endpoints |
|---|---|---|---|---|
| `tokens:list` | Read | List the own tokens | Everybody | `GET profile/tokens`, `GET tokens/permissions`, `GET tokens/templates` |
| `tokens:view` | Read | Show an own token | Everybody | `GET tokens/{id}` |
| `tokens:list-all` | Read | List the tokens of everybody | Administrator | `GET tokens` |
| `tokens:create` | Write | Create tokens with at most the same rights | Everybody | `POST profile/tokens` |
| `tokens:update` | Write | Change the own tokens | Everybody | `PATCH tokens/{id}` |
| `tokens:roll` | Write | Give the own tokens a new value | Everybody | `POST tokens/{id}/roll` |
| `tokens:revoke` | Write | Revoke the own tokens | Everybody | `DELETE profile/tokens/{id}` |
| `tokens:manage-others` | **Sensitive** | Create service tokens and manage the tokens of others | Administrator | `POST tokens`, `DELETE tokens/{id}` |
| `tokens:create-scim` | **Sensitive** | Create SCIM tokens | Administrator | `POST tokens/scim` |

## Administration

### General settings

| Permission | Level | Allows | Who | Endpoints |
|---|---|---|---|---|
| `settings:list` | Read | List the groups of settings | Administrator | `GET settings` |
| `settings:view` | Read | Show settings | Administrator | `GET settings/api`, `GET settings/database`, `GET settings/language`, `GET settings/pictures` |
| `settings:update` | Write | Change settings | Administrator | `PATCH settings/api`, `PATCH settings/language`, `PATCH settings/pictures` |
| `settings:preview` | Write | Preview and test changes | Administrator | `POST settings/api/preview`, `POST settings/database/preview`, `POST settings/language/preview`, `POST settings/pictures/preview`, `POST settings/api/test`, `POST settings/database/test`, `POST settings/language/test`, `POST settings/pictures/test` |
| `settings:change-database` | **Sensitive** | Change the database connection | Administrator | `PATCH settings/database` |
| `settings:load-samples` | **Sensitive** | Load or reset the sample data | Administrator | `POST demo/load` |

### Sign-in and Active Directory settings

| Permission | Level | Allows | Who | Endpoints |
|---|---|---|---|---|
| `sign-in-settings:view` | Read | Show sign-in and Active Directory settings | Administrator | `GET settings/access`, `GET settings/ldap`, `GET settings/passwords`, `GET settings/scim`, `GET settings/sso` |
| `sign-in-settings:test` | Write | Preview and test changes | Administrator | `POST settings/access/preview`, `POST settings/ldap/preview`, `POST settings/passwords/preview`, `POST settings/scim/preview`, `POST settings/sso/preview`, `POST settings/access/test`, `POST settings/ldap/test`, `POST settings/passwords/test`, `POST settings/scim/test`, `POST settings/sso/test` |
| `sign-in-settings:change` | **Sensitive** | Change sign-in, single sign-on, SCIM, password rules and Active Directory | Administrator | `PATCH settings/access`, `PATCH settings/ldap`, `PATCH settings/passwords`, `PATCH settings/scim`, `PATCH settings/sso` |

### Process settings

| Permission | Level | Allows | Who | Endpoints |
|---|---|---|---|---|
| `process-settings:view` | Read | Show deadlines and reminders | Administrator | `GET settings/process` |
| `process-settings:update` | Write | Change deadlines and reminders | Administrator | `PATCH settings/process` |
| `process-settings:preview` | Write | Preview changes | Administrator | `POST settings/process/preview`, `POST settings/process/test` |

### Notifications and outbox

| Permission | Level | Allows | Who | Endpoints |
|---|---|---|---|---|
| `notifications:view-settings` | Read | Show the settings of notifications | Administrator | `GET settings/mail` |
| `notifications:list-outbox` | Read | List sent and waiting messages | Administrator | `GET outbox` |
| `notifications:update-settings` | Write | Change the settings of notifications | Administrator | `PATCH settings/mail` |
| `notifications:test` | Write | Preview changes and send a test message | Administrator | `POST settings/mail/preview`, `POST settings/mail/test` |
| `notifications:send` | Write | Send a message again | Administrator | `POST outbox/{id}/send` |

### Audit log

| Permission | Level | Allows | Who | Endpoints |
|---|---|---|---|---|
| `audit-log:list` | Read | Search the audit log | Administrator | `GET log` |

## Monitoring

### Metrics

| Permission | Level | Allows | Who | Endpoints |
|---|---|---|---|---|
| `metrics:view` | Read | Read metrics | Administrator | `GET /metrics` |

### System status

| Permission | Level | Allows | Who | Endpoints |
|---|---|---|---|---|
| `status:view` | Read | Show version and state | Everybody | `GET status` |

## Tokens from version 0.5 and earlier

The program converts them once at its first start. They keep exactly the rights that they had. The audit log names every converted token.

| Before | Now |
|---|---|
| every token | `status:view` |
| `cases:create` | `cases:create` |
| `cases:read` | `cases:list`, `cases:view`, `case-history:view`, `audit-records:view`, `comments:list-on-cases` |
| `cases:manage` | `cases:cancel`, `timers:list`, `timers:fire` |
| `tickets:read` | `tickets:list`, `tickets:view`, `comments:list` |
| `tickets:complete` | `tickets:complete`, `tickets:retry`, `ticket-assignment:take`, `ticket-assignment:release`, `ticket-assignment:assign`, `comments:create` |
| `comments:write` | `comments:create`, `comments:create-on-cases`, `comments:update`, `comments:delete` |
| `iban:read` | `iban:view` |
| `role-profiles:read` | `role-profiles:list` |
| `profile:read` | `sessions:list`, `profile:view`, `profile:view-pictures`, `tokens:list` |
| `profile:write` | `sessions:end-own`, `profile:update`, `profile:change-password` |
| `tokens:write` | `tokens:create`, `tokens:revoke`, `tokens:manage-others` |
| `master-data:read` | `departments:list`, `departments:view`, `locations:list`, `locations:view`, `cost-centres:list`, `cost-centres:view`, `role-profiles:list`, `role-profiles:view`, `holidays:list`, `holidays:view`, `devices:list`, `devices:view` |
| `master-data:write` | `departments:create`, `departments:update`, `locations:create`, `locations:update`, `cost-centres:create`, `cost-centres:update`, `role-profiles:create`, `role-profiles:update`, `holidays:create`, `holidays:update`, `holidays:delete`, `devices:create`, `devices:update` |
| `users:read` | `users:list`, `users:view`, `users:search-directory`, `tokens:list-all` |
| `users:write` | `users:create`, `users:update`, `users:remove-picture`, `users:deactivate`, `users:set-password`, `users:change-roles`, `sessions:end` |
| `settings:read` | `settings:list`, `settings:view`, `sign-in-settings:view`, `process-settings:view`, `notifications:view-settings` |
| `settings:write` | `settings:update`, `settings:preview`, `settings:change-database`, `sign-in-settings:test`, `sign-in-settings:change`, `process-settings:update`, `process-settings:preview`, `notifications:update-settings`, `notifications:test` |
| `operations:read` | `notifications:list-outbox`, `audit-log:list` |
| `operations:write` | `settings:load-samples`, `notifications:send` |
| `metrics:read` | `metrics:view` |
| `tokens:write` together with `users:write` | also `tokens:create-scim` |
