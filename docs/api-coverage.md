# What the interface can do and where the API does it

Everything that people can do in the web interface is also possible through the API, with the same rules, the same checks and
the same history: both call the same functions. This table lists every address of a page that changes something. A test
(`TestEveryActionOfTheInterfaceIsInTheAPI`) fails if an action is missing here, if an endpoint does not exist, or if it needs
another permission than the table says.

The addresses of the API start with `/api/v1/`. There is only this English version, because it is a table for developers.

## Actions

| Page | What people do there | Endpoint | Permission |
|---|---|---|---|
| `POST /new/onboarding` | Start an onboarding | `POST onboardings` | `cases:create` |
| `POST /new/offboarding` | Start an offboarding | `POST offboardings` | `cases:create` |
| `POST /cases/{number}/cancel` | Cancel a case | `POST cases/{caseNumber}/cancel` | `cases:manage` |
| `POST /cases/{number}/timers/{id}` | Fire a timer now | `POST cases/{caseNumber}/timers/{id}/fire` | `cases:manage` |
| `POST /cases/{number}/comment` | Comment on a case | `POST comments/add` | `comments:write` |
| `POST /tickets/{number}/comment` | Comment on a ticket | `POST comments/add` | `comments:write` |
| `POST /tickets/{number}/complete` | Complete a ticket | `POST tickets/{ticketNumber}/complete` | `tickets:complete` |
| `POST /tickets/{number}/complete` | Try a failed step again | `POST tickets/{ticketNumber}/retry` | `tickets:complete` |
| `POST /tickets/{number}/take` | Take a ticket | `POST tickets/{ticketNumber}/take` | `tickets:complete` |
| `POST /tickets/{number}/release` | Give a ticket back | `POST tickets/{ticketNumber}/release` | `tickets:complete` |
| `POST /tickets/{number}/password` | Show the initial password once | Only in the interface | The password must not travel through scripts and their logs |
| `POST /profile/language` | Choose the language | `PATCH profile` | `profile:write` |
| `POST /profile/picture` | Upload a picture | `PUT profile/picture` | `profile:write` |
| `POST /profile/picture/{source}` | Choose initials or Gravatar | `PUT profile/picture` | `profile:write` |
| `POST /profile/sessions` | End the other sessions | `DELETE profile/sessions` | `profile:write` |
| `POST /setup/{step}` | First-run setup and the guide | Only in the interface | Before the setup there are no tokens. Afterwards users, settings and master data have endpoints of their own |
| `POST /introduction/close` | Hide the short introduction | Only in the interface | It exists only as a page and changes no data of the application |
| `POST /password` | Change the own password | `POST profile/password` | `profile:write` |
| `POST /profile/tokens` | Create a personal token | `POST profile/tokens` | `tokens:write` |
| `POST /profile/tokens/{id}/revoke` | Revoke an own token | `DELETE profile/tokens/{id}` | `tokens:write` |
| `POST /api/docs/token` | Create a test token for one hour | `POST profile/tokens` | `tokens:write` |
| `POST /api/docs/token/{id}/revoke` | Revoke the test token | `DELETE profile/tokens/{id}` | `tokens:write` |
| `POST /admin/tokens` | Create a service token | `POST tokens` | `tokens:write` |
| `POST /admin/tokens/{id}/revoke` | Revoke any token | `DELETE tokens/{id}` | `tokens:write` |
| `POST /admin/scim/token` | Create the SCIM token | `POST tokens/scim` | `tokens:write` |
| `POST /admin/{section}` | Change settings | `PATCH settings/{group}` | `settings:write` |
| `POST /admin/passwords` | Preview the password rules | `POST settings/{group}/preview` | `settings:write` |
| `POST /admin/database` | Preview or test the connection | `POST settings/{group}/preview` | `settings:write` |
| `POST /admin/config/apply` | Write the reviewed change | `PATCH settings/{group}` | `settings:write` |
| `POST /admin/ldap/test` | Test the directory | `POST settings/{group}/test` | `settings:write` |
| `POST /admin/sso/test` | Test the provider | `POST settings/{group}/test` | `settings:write` |
| `POST /admin/mail/test` | Send a test message | `POST settings/{group}/test` | `settings:write` |
| `POST /admin/{section}/{id}` | Create or change a user | `POST users` | `users:write` |
| `POST /admin/{section}/{id}` | Change a user | `PATCH users/{id}` | `users:write` |
| `POST /admin/{section}/{id}` | Create a department | `POST departments` | `master-data:write` |
| `POST /admin/{section}/{id}` | Change a department | `PATCH departments/{id}` | `master-data:write` |
| `POST /admin/{section}/{id}` | Create a location | `POST locations` | `master-data:write` |
| `POST /admin/{section}/{id}` | Change a location | `PATCH locations/{id}` | `master-data:write` |
| `POST /admin/{section}/{id}` | Create a cost centre | `POST cost-centres` | `master-data:write` |
| `POST /admin/{section}/{id}` | Change a cost centre | `PATCH cost-centres/{id}` | `master-data:write` |
| `POST /admin/{section}/{id}` | Create a role profile | `POST role-profiles` | `master-data:write` |
| `POST /admin/{section}/{id}` | Change a role profile | `PATCH role-profiles/{id}` | `master-data:write` |
| `POST /admin/{section}/{id}` | Add a device | `POST devices` | `master-data:write` |
| `POST /admin/{section}/{id}` | Change a device | `PATCH devices/{id}` | `master-data:write` |
| `POST /admin/{section}/{id}` | Create a holiday | `POST holidays` | `master-data:write` |
| `POST /admin/{section}/{id}` | Change a holiday | `PATCH holidays/{id}` | `master-data:write` |
| `POST /admin/{section}/{id}/delete` | Delete a holiday | `DELETE holidays/{id}` | `master-data:write` |
| `POST /admin/users/{id}/sessions` | End the sessions of a user | `DELETE users/{id}/sessions` | `users:write` |
| `POST /admin/users/{id}/picture` | Remove the picture of a user | `DELETE users/{id}/picture` | `users:write` |
| `POST /admin/outbox/{id}/send` | Send a message again | `POST outbox/{id}/send` | `operations:write` |
| `POST /admin/demo/load` | Load sample data | `POST demo/load` | `operations:write` |

Two actions have no endpoint of their own because the process does them:

- **Receive a delivery and return a device:** complete the ticket `I_Lieferung` or `T2_Ruecknahme`. The status of a device follows
  from the case, so nobody can set it to “issued” by hand, neither here nor in the interface.
- **Sign in and sign out:** a token replaces both.

## Pages that show something

| Page | Endpoint | Permission |
|---|---|---|
| `GET /tickets` | `GET tickets` | `tickets:read` |
| `GET /tickets/{number}` | `GET tickets/{ticketNumber}` | `tickets:read` |
| `GET /cases` | `GET cases` | `cases:read` |
| `GET /cases/{number}` | `GET cases/{caseNumber}` | `cases:read` |
| `GET /cases/{number}/audit` | `GET cases/{caseNumber}/audit` | `cases:read` |
| `GET /new/onboarding` | `GET onboardings/fields` | `cases:create` |
| `GET /new/offboarding` | `GET offboardings/fields` | `cases:create` |
| `GET /setup/{step}` | `GET settings/{group}` | `settings:read` |
| `GET /password` | `GET settings/{group}` | `settings:read` |
| `GET /profile/overview` | `GET profile` | `profile:read` |
| `GET /profile/picture` | `GET profile` | `profile:read` |
| `GET /profile/appearance` | `GET profile` | `profile:read` |
| `GET /profile/security` | `GET profile/sessions` | `profile:read` |
| `GET /profile/tokens` | `GET profile/tokens` | `profile:read` |
| `GET /pictures/{id}` | `GET pictures/{id}` | `profile:read` |
| `GET /admin/{section}` | `GET users` | `users:read` |
| `GET /admin/{section}` | `GET settings/{group}` | `settings:read` |
| `GET /admin/{section}` | `GET departments` | `master-data:read` |
| `GET /admin/{section}` | `GET locations` | `master-data:read` |
| `GET /admin/{section}` | `GET cost-centres` | `master-data:read` |
| `GET /admin/{section}` | `GET role-profiles` | `role-profiles:read` |
| `GET /admin/{section}` | `GET devices` | `master-data:read` |
| `GET /admin/{section}` | `GET holidays` | `master-data:read` |
| `GET /admin/{section}/{id}` | `GET users/{id}` | `users:read` |
| `GET /admin/directory` | `GET directory` | `users:read` |
| `GET /admin/tokens` | `GET tokens` | `users:read` |
| `GET /admin/passwords` | `GET settings/{group}` | `settings:read` |
| `GET /admin/database` | `GET settings/{group}` | `settings:read` |
| `GET /admin/outbox` | `GET outbox` | `operations:read` |
| `GET /admin/log` | `GET log` | `operations:read` |
| `GET /admin/demo` | `GET status` | any |
