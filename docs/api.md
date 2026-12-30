# REST API and tokens

The program describes all endpoints with examples to copy at `/api/docs`. The OpenAPI file is at `/api/openapi.json`.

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
| `cases:create` | Start onboardings and offboardings |
| `cases:read` | List and show cases with their history |
| `tickets:read` | List and show tickets |
| `tickets:complete` | Complete tickets and write comments |
| `role-profiles:read` | List role profiles |

If a permission is missing, the answer is `403` and names it. Choose only what the script needs.

With `tickets:complete` but without `tickets:read`, the answer to a change is empty (`204`).

A service token learns only with `tickets:complete` whether an IBAN is wrong, because then it also works for Finance.
IBANs are always masked. The API never returns an initial password.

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
