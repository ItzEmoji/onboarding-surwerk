# REST API and tokens

The program describes all endpoints with examples for PowerShell and `curl` at `/api/docs`. The OpenAPI file is at `/api/openapi.json`.

## Try it out

Everybody can read `/api/docs`. After signing in, you can also send requests there:

1. Choose what the token may do: **Only this endpoint**, **Only read** or **All my rights**. Sensitive actions must be ticked one by one.
   Then choose **Create test token**. The page uses the token at once and shows it a single time, with a button to copy it.
2. Open an endpoint. It shows which permission it needs and its level. **Test token for this endpoint** chooses exactly that one. Then choose **Try it out**, fill in the fields and choose **Send request**. The answer appears with its status and duration.
3. Choose **Revoke test token** when you are done. Otherwise it ends after one hour.

The requests are real and change real data. The page asks before every request that is not only reading. In demo mode nothing can break.
A test token never has more rights than its owner. If a right is missing, the answer `403` names the permission. Only the open page knows it: after a reload, create a new one. Its owner
finds it under **API tokens**, like every other token.

## Create a token

Your own tokens are in your profile, service tokens under **Administration** → **API tokens**. Both work the same way:

1. Start with a [template](api-permissions.md#templates) or with an empty form.
2. Choose what the token can do. **Read** and **Write** cover a whole row, **Custom** opens the single actions, and sensitive actions have their
   own section. Rights that your roles do not have are visible with the reason, but cannot be chosen.
3. Choose restrictions and an end. The page suggests from one hour to one year. A token without an end needs a setting and shows a warning.
4. Read the summary. It says in sentences what the token can do, lists the endpoints and warns about risky combinations.
5. Copy the value. It is shown once, with a command for PowerShell and `curl` that tests it.

The page of a token answers **What can this token do?** with the current roles of its owner. There you also find its history, and can
change it, duplicate it, pause it, give it a new value or revoke it.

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

The program shows a token once and stores only its SHA-256 hash. A lost token cannot be shown again: give it a new value or
create another one. A token is valid for 90 days unless you choose something else, at most 365. The list shows the last use,
exact to about a minute.

## Permissions

A permission consists of a resource and an action, such as `tickets:complete`. [`api-permissions.md`](api-permissions.md) lists all of them
with their endpoints, their level (read, write or sensitive) and the roles that a person needs. Choose only what the script needs.
If a permission is missing, the answer is `403` and names it.

Sensitive actions are chosen one by one. `users:change-roles` is the most powerful one: whoever has it can also create an administrator.

Without the matching permission to read, such as `tickets:view`, the answer to a change is empty (`204`). Tokens from
version 0.5 and earlier were converted to the present permissions and keep exactly their rights.

A service token learns only with `tickets:complete` or `iban:view` whether an IBAN is wrong, because then it also works for Finance.
IBANs are masked everywhere else. Secrets such as the password for LDAP can be set but never read, and the API never returns an
initial password.

## Look after tokens

| Task | Endpoint | What happens |
|---|---|---|
| Check | `GET tokens/verify` | Every valid token learns its status, its end, its restrictions and what it may do right now |
| Look at one | `GET tokens/{id}` | Also what it may do with the present roles of its owner, and its history: created, changed (before and after), new value, refused requests |
| Change | `PATCH tokens/{id}` | Rights, restrictions, name and description. The value stays the same |
| Pause | `PATCH tokens/{id}` with `paused` | Answers `401` until `paused` is `false` again |
| New value | `POST tokens/{id}/roll` | Same rights. The old value stops at once, or after `overlapHours` (at most 24), so that a program can change over without a break |
| Revoke | `DELETE tokens/{id}` | For ever, both values |

- Without `tokens:list-all` or `tokens:manage-others`, a token sees and changes only the personal tokens of its owner.
- Administrators can pause and revoke the personal tokens of others, but not change them or give them a new value, because they act in the
  name of somebody else.
- **No token can create, change, resume or roll one that may do more than itself.** A new value of a stronger token would be a way to its rights.
- Seven days before a token ends, its owner gets a message through the outbox, unless it was only valid for seven days or less.

## Rules for all endpoints

Everything that is possible in the interface is also possible here; [the table](api-coverage.md) shows where.

| Topic | Rule |
|---|---|
| Lists | `page` and `pageSize` (at most 500), `sort` (`-name` reverses the order), `search` and filters such as `status=open`. The answer contains `total` |
| Errors | `application/problem+json` as in RFC 9457, with `code` for programs, `detail` for people and the affected `field`. The object `error` of earlier versions is still included |
| Creating something twice | Send any unique text in the header `Idempotency-Key`. The same request with the same key gets the first answer for 24 hours |
| Simultaneous changes | Users, tokens, settings and master data have a version in the header `ETag`. Send it back in `If-Match`. If somebody else was faster, the answer is `412`; without the header it is `428` |
| Limit | 600 requests per minute and token (Administration → API), or less for a token with an own limit. Then the answer is `429`, and `Retry-After` says how many seconds to wait |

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

- **For one token:** cases, tickets, addresses, time and number of requests, see [restrictions](api-permissions.md#restrictions).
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
