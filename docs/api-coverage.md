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
| `POST /cases/{number}/cancel` | Cancel a case | `POST cases/{caseNumber}/cancel` | `cases:cancel` |
| `POST /cases/{number}/timers/{id}` | Fire a timer now | `POST cases/{caseNumber}/timers/{id}/fire` | `timers:fire` |
| `POST /cases/{number}/comment` | Comment on a case | `POST comments/add` | `comments:create` |
| `POST /tickets/{number}/comment` | Comment on a ticket | `POST comments/add` | `comments:create` |
| `POST /tickets/{number}/complete` | Complete a ticket | `POST tickets/{ticketNumber}/complete` | `tickets:complete` |
| `POST /tickets/{number}/complete` | Try a failed step again | `POST tickets/{ticketNumber}/retry` | `tickets:retry` |
| `POST /tickets/{number}/take` | Take a ticket | `POST tickets/{ticketNumber}/take` | `ticket-assignment:take` |
| `POST /tickets/{number}/release` | Give a ticket back | `POST tickets/{ticketNumber}/release` | `ticket-assignment:release` |
| `POST /tickets/{number}/password` | Show the initial password once | Only in the interface | The password must not travel through scripts and their logs |
| `POST /profile/language` | Choose the language | `PATCH profile` | `profile:update` |
| `POST /profile/picture` | Upload a picture | `PUT profile/picture` | `profile:update` |
| `POST /profile/picture/{source}` | Choose initials or Gravatar | `PUT profile/picture` | `profile:update` |
| `POST /profile/sessions` | End the other sessions | `DELETE profile/sessions` | `sessions:end-own` |
| `POST /setup/{step}` | First-run setup and the guide | Only in the interface | Before the setup there are no tokens. Afterwards users, settings and master data have endpoints of their own |
| `POST /introduction/close` | Hide the short introduction | Only in the interface | It exists only as a page and changes no data of the application |
| `POST /password` | Change the own password | `POST profile/password` | `profile:change-password` |
| `POST /profile/tokens` | Create a personal token | `POST profile/tokens` | `tokens:create` |
| `POST /profile/tokens/{id}/revoke` | Revoke an own token | `DELETE profile/tokens/{id}` | `tokens:revoke` |
| `POST /profile/tokens/create` | Go back from the summary to the form | Only in the interface | The summary is a step of the form and changes nothing |
| `POST /profile/tokens/review` | Show the summary of a token | Only in the interface | It only shows what the form contains. A script sees the same after creating with `GET tokens/{id}` |
| `POST /profile/tokens/{id}` | Change a token | `PATCH tokens/{id}` | `tokens:update` |
| `POST /profile/tokens/{id}/pause` | Pause a token | `PATCH tokens/{id}` | `tokens:update` |
| `POST /profile/tokens/{id}/resume` | Let a token work again | `PATCH tokens/{id}` | `tokens:update` |
| `POST /profile/tokens/{id}/roll` | Give a token a new value | `POST tokens/{id}/roll` | `tokens:roll` |
| `POST /api/docs/token` | Create a test token for one hour | `POST profile/tokens` | `tokens:create` |
| `POST /api/docs/token/{id}/revoke` | Revoke the test token | `DELETE profile/tokens/{id}` | `tokens:revoke` |
| `POST /admin/tokens` | Create a service token | `POST tokens` | `tokens:manage-others` |
| `POST /admin/tokens/{id}/revoke` | Revoke any token | `DELETE tokens/{id}` | `tokens:manage-others` |
| `POST /admin/tokens/create` | Go back from the summary to the form | Only in the interface | The summary is a step of the form and changes nothing |
| `POST /admin/tokens/review` | Show the summary of a token | Only in the interface | It only shows what the form contains. A script sees the same after creating with `GET tokens/{id}` |
| `POST /admin/tokens/{id}` | Change a token | `PATCH tokens/{id}` | `tokens:update` |
| `POST /admin/tokens/{id}/pause` | Pause a token | `PATCH tokens/{id}` | `tokens:update` |
| `POST /admin/tokens/{id}/resume` | Let a token work again | `PATCH tokens/{id}` | `tokens:update` |
| `POST /admin/tokens/{id}/roll` | Give a token a new value | `POST tokens/{id}/roll` | `tokens:roll` |
| `POST /admin/scim/token` | Create the SCIM token | `POST tokens/scim` | `tokens:create-scim` |
| `POST /admin/{section}` | Change settings | `PATCH settings/{group}` | `by group` |
| `POST /admin/passwords` | Preview the password rules | `POST settings/{group}/preview` | `by group` |
| `POST /admin/database` | Preview or test the connection | `POST settings/{group}/preview` | `by group` |
| `POST /admin/config/apply` | Write the reviewed change | `PATCH settings/{group}` | `by group` |
| `POST /admin/ldap/test` | Test the directory | `POST settings/{group}/test` | `by group` |
| `POST /admin/sso/test` | Test the provider | `POST settings/{group}/test` | `by group` |
| `POST /admin/mail/test` | Send a test message | `POST settings/{group}/test` | `by group` |
| `POST /admin/{section}/{id}` | Create or change a user | `POST users` | `users:create` |
| `POST /admin/{section}/{id}` | Change a user | `PATCH users/{id}` | `users:update` |
| `POST /admin/{section}/{id}` | Create a department | `POST departments` | `departments:create` |
| `POST /admin/{section}/{id}` | Change a department | `PATCH departments/{id}` | `departments:update` |
| `POST /admin/{section}/{id}` | Create a location | `POST locations` | `locations:create` |
| `POST /admin/{section}/{id}` | Change a location | `PATCH locations/{id}` | `locations:update` |
| `POST /admin/{section}/{id}` | Create a cost centre | `POST cost-centres` | `cost-centres:create` |
| `POST /admin/{section}/{id}` | Change a cost centre | `PATCH cost-centres/{id}` | `cost-centres:update` |
| `POST /admin/{section}/{id}` | Create a role profile | `POST role-profiles` | `role-profiles:create` |
| `POST /admin/{section}/{id}` | Change a role profile | `PATCH role-profiles/{id}` | `role-profiles:update` |
| `POST /admin/{section}/{id}` | Add a device | `POST devices` | `devices:create` |
| `POST /admin/{section}/{id}` | Change a device | `PATCH devices/{id}` | `devices:update` |
| `POST /admin/{section}/{id}` | Create a holiday | `POST holidays` | `holidays:create` |
| `POST /admin/{section}/{id}` | Change a holiday | `PATCH holidays/{id}` | `holidays:update` |
| `POST /admin/{section}/{id}/delete` | Delete a holiday | `DELETE holidays/{id}` | `holidays:delete` |
| `POST /admin/users/{id}/sessions` | End the sessions of a user | `DELETE users/{id}/sessions` | `sessions:end` |
| `POST /admin/users/{id}/picture` | Remove the picture of a user | `DELETE users/{id}/picture` | `users:remove-picture` |
| `POST /admin/outbox/{id}/send` | Send a message again | `POST outbox/{id}/send` | `notifications:send` |
| `POST /admin/demo/load` | Load sample data | `POST demo/load` | `settings:load-samples` |

Two actions have no endpoint of their own because the process does them:

- **Receive a delivery and return a device:** complete the ticket `I_Lieferung` or `T2_Ruecknahme`. The status of a device follows
  from the case, so nobody can set it to “issued” by hand, neither here nor in the interface.
- **Sign in and sign out:** a token replaces both.

## Pages that show something

| Page | Endpoint | Permission |
|---|---|---|
| `GET /tickets` | `GET tickets` | `tickets:list` |
| `GET /tickets/{number}` | `GET tickets/{ticketNumber}` | `tickets:view` |
| `GET /cases` | `GET cases` | `cases:list` |
| `GET /cases/{number}` | `GET cases/{caseNumber}` | `cases:view` |
| `GET /cases/{number}/audit` | `GET cases/{caseNumber}/audit` | `audit-records:view` |
| `GET /new/onboarding` | `GET onboardings/fields` | `cases:create` |
| `GET /new/offboarding` | `GET offboardings/fields` | `cases:create` |
| `GET /setup/{step}` | `GET settings/{group}` | `by group` |
| `GET /password` | `GET settings/{group}` | `by group` |
| `GET /profile/overview` | `GET profile` | `profile:view` |
| `GET /profile/picture` | `GET profile` | `profile:view` |
| `GET /profile/appearance` | `GET profile` | `profile:view` |
| `GET /profile/security` | `GET profile/sessions` | `sessions:list` |
| `GET /profile/tokens` | `GET profile/tokens` | `tokens:list` |
| `GET /profile/tokens/new` | `GET tokens/templates` | `tokens:list` |
| `GET /profile/tokens/create` | `GET tokens/permissions` | `tokens:list` |
| `GET /profile/tokens/{id}` | `GET tokens/{id}` | `tokens:view` |
| `GET /profile/tokens/{id}/edit` | `GET tokens/{id}` | `tokens:view` |
| `GET /pictures/{id}` | `GET pictures/{id}` | `profile:view-pictures` |
| `GET /admin/{section}` | `GET users` | `users:list` |
| `GET /admin/{section}` | `GET settings/{group}` | `by group` |
| `GET /admin/{section}` | `GET departments` | `departments:list` |
| `GET /admin/{section}` | `GET locations` | `locations:list` |
| `GET /admin/{section}` | `GET cost-centres` | `cost-centres:list` |
| `GET /admin/{section}` | `GET role-profiles` | `role-profiles:list` |
| `GET /admin/{section}` | `GET devices` | `devices:list` |
| `GET /admin/{section}` | `GET holidays` | `holidays:list` |
| `GET /admin/{section}/{id}` | `GET users/{id}` | `users:view` |
| `GET /admin/directory` | `GET directory` | `users:search-directory` |
| `GET /admin/tokens` | `GET tokens` | `tokens:list-all` |
| `GET /admin/tokens/new` | `GET tokens/templates` | `tokens:list` |
| `GET /admin/tokens/create` | `GET tokens/permissions` | `tokens:list` |
| `GET /admin/tokens/{id}` | `GET tokens/{id}` | `tokens:view` |
| `GET /admin/tokens/{id}/edit` | `GET tokens/{id}` | `tokens:view` |
| `GET /admin/passwords` | `GET settings/{group}` | `by group` |
| `GET /admin/database` | `GET settings/{group}` | `by group` |
| `GET /admin/outbox` | `GET outbox` | `notifications:list-outbox` |
| `GET /admin/log` | `GET log` | `audit-log:list` |
| `GET /admin/demo` | `GET status` | `status:view` |
