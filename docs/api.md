# REST API and tokens

The program describes all endpoints with examples for PowerShell and `curl` at `/api/docs`. The OpenAPI file is at `/api/openapi.json`.

## Try it out

Everybody can read `/api/docs`. After signing in, you can also send requests there:

1. Choose **Create test token**. The page uses the token at once and shows it a single time, with a button to copy it.
2. Open an endpoint, choose **Try it out**, fill in the fields and choose **Send request**. The answer appears with its status and duration.
3. Choose **Revoke test token** when you are done. Otherwise it ends after one hour.

The requests are real and change real data. The page asks before every request that is not only reading. In demo mode nothing can break.
A test token has the rights of its owner, but not `iban:read`. Only the open page knows it: after a reload, create a new one. Its owner
finds it under **API tokens**, like every other token.

## Every request needs a token

```text
Authorization: Bearer swt_…
```

Without a valid token the answer is `401`, also for requests from the server itself. A token in the address and the
session of a browser do not count. Only `/healthz`, outside the API, answers without a token: `ok` if the program is running.

| | Personal token | Service token |
|---|---|---|
| Created by | Everybody, in the user menu under **API tokens** | Administrators, under **Administration → API tokens** |
| Rights | The chosen permissions, and never more than its owner has right now | The chosen permissions, for all teams |
| Ends when the owner loses the access | Yes, it is revoked | No. Check the service tokens when an administrator leaves. |
| For | Your own scripts | Imports, Power Automate |

The program shows a token once and stores only its SHA-256 hash. A lost token cannot be shown again: revoke it and
create a new one. A token is valid for 90 days unless you choose something else, at most 365. The list shows the last use,
exact to about a minute.

## Permissions

| Permission | Allows |
|---|---|
| `cases:create` | Start onboardings and offboardings, show the fields for them |
| `cases:read` | List and show cases with their history, comments and audit record |
| `cases:manage` | Cancel cases, show and fire timers (administrators) |
| `tickets:read` | List and show tickets |
| `tickets:complete` | Complete, take, release and assign tickets, retry a failed step |
| `comments:write` | Comment on everything the owner can see, change and delete own comments. Ticked for new personal tokens |
| `iban:read` | Show the whole IBAN where the interface shows it (owners in HR, Finance or administration) |
| `role-profiles:read` | List role profiles |
| `profile:read`, `profile:write` | The own profile, picture, sessions and password (personal tokens) |
| `tokens:write` | Create and revoke tokens. A new token never has more rights, other networks or a longer life than the one that creates it |
| `master-data:read`, `master-data:write` | Departments, locations, cost centres, role profiles, devices, holidays (administrators) |
| `users:read`, `users:write` | Accounts, roles, sessions of others, search in the directory, list of tokens (administrators) |
| `settings:read`, `settings:write` | Settings, preview, connection tests (administrators) |
| `operations:read`, `operations:write` | Audit log and outbox, send again, sample data (administrators) |
| `metrics:read` | `GET /metrics` (administrators) |

If a permission is missing, the answer is `403` and names it. Choose only what the script needs.

`users:write` and `tokens:write` are powerful: whoever can change users can also create an administrator.

Without the matching permission to read, such as `tickets:read`, the answer to a change is empty (`204`). Tokens from earlier
versions with `tickets:complete` can still comment through `/api/v1/tickets/{ticketNumber}/comments`.

A service token learns only with `tickets:complete` or `iban:read` whether an IBAN is wrong, because then it also works for Finance.
IBANs are masked everywhere else. Secrets such as the password for LDAP can be set but never read, and the API never returns an
initial password.

## Rules for all endpoints

Everything that is possible in the interface is also possible here; [the table](api-coverage.md) shows where.

| Topic | Rule |
|---|---|
| Lists | `page` and `pageSize` (at most 500), `sort` (`-name` reverses the order), `search` and filters such as `status=open`. The answer contains `total` |
| Errors | `application/problem+json` as in RFC 9457, with `code` for programs, `detail` for people and the affected `field`. The object `error` of earlier versions is still included |
| Creating something twice | Send any unique text in the header `Idempotency-Key`. The same request with the same key gets the first answer for 24 hours |
| Simultaneous changes | Users, settings and master data have a version in the header `ETag`. Send it back in `If-Match`. If somebody else was faster, the answer is `412`; without the header it is `428` |
| Limit | 600 requests per minute and token (Administration → API). Then the answer is `429`, and `Retry-After` says how many seconds to wait |

```powershell
$user = Invoke-RestMethod -Authentication Bearer -Token $token -Uri "$server/api/v1/users/7" -ResponseHeadersVariable headers
$body = @{ roles = @('it', 'facility') } | ConvertTo-Json
Invoke-RestMethod -Authentication Bearer -Token $token -Method Patch -Uri "$server/api/v1/users/7" `
    -Headers @{ 'If-Match' = "$($headers.ETag)" } -ContentType 'application/json; charset=utf-8' -Body $body
```

## Comments

```http
POST /api/v1/comments/add

{ "ticket": "EIN-2027-0001-03", "text": "Laptop is ready for pickup." }
```

`"case": "EIN-2027-0001"` works instead of `ticket`. The author is always the owner of the token. Everybody can change and delete
their own comments; the history of the case then says so.

Metrics for Prometheus have their [own page](metrics.md).

## Require HR confirmation for new cases

This option of a service token is meant for data that nobody has checked, such as a form. The first ticket
(“Enter master data once” or the exit dates) stays open for HR with the submitted data. No account is created or locked before HR has
completed it. Such a token cannot have `tickets:complete`, because it could confirm its own cases.

## Further limits

- **For one token:** allowed source addresses, one IP address or network per line.
- **For the whole API:** Administration → API → “Only accept requests from certain addresses”. This was always on in earlier versions.
- The program uses the address of the connection and ignores headers such as `X-Forwarded-For`.
- Without HTTPS, the program can only be reached from the server itself. See [Administration guide](admin.md).

## Use it from Microsoft Forms

See [Microsoft Forms and Power Automate](power-automate.md).

## Use it from PowerShell

```powershell
$token = Read-Host 'API token' -AsSecureString
./powershell/New-Onboarding.ps1 -CsvPath ./onboardings.csv -Token $token
```

Without `-Token`, the scripts read the environment variable `SURRWERK_API_TOKEN`. Never write a token into a script. The
scripts do not print or log it, do not follow redirects, and refuse to send it to another computer without HTTPS.

Your own scripts can use the same function:

```powershell
. ./powershell/Invoke-TicketApi.ps1
(Invoke-TicketApi /api/v1/cases -Token $token).cases | Format-Table caseNumber, employee, status
```

## Use it from curl

`curl` reads the header from a file, so that the token appears neither in the list of processes nor in the history of the shell.
The file contains one line, `Authorization: Bearer swt_…`. Only you should be able to read it; delete it afterwards.

```shell
curl --header @token.txt https://srv01.surrwerk.local:8443/api/v1/cases
curl --header @token.txt --json @onboarding.json https://srv01.surrwerk.local:8443/api/v1/onboardings
```

In demo mode, the program creates a new token at every start and prints it.

## Change from version 0.2

- Every script needs a token.
- The field `actor` is gone; a request that contains it is refused. The history shows the owner and the name of the token.
- `GET /api/v1/health` is replaced by `/healthz`, which reveals no version and no state of the database.
- The setting for additional host names is gone.
- The parameter `-Actor` of the scripts is gone.
