# Start cases with Microsoft Forms and Power Automate

HR fills in a form, and an onboarding or offboarding starts in the ticket system. HR then confirms the data there, so a
form never creates or locks an account by itself.

> **Not tested with a real tenant.** The script was tested with a simulated SharePoint list, the flows were not run. Names in the
> Microsoft pages can differ. Work through the [checklist](#checklist-for-a-real-tenant) after the setup.

## Choose a variant

Power Automate runs in the cloud and cannot reach a server in the internal network.

```text
A  Form → flow → custom connector → data gateway (second computer) → API
B  Form → flow → SharePoint list ← script in the internal network → API
```

| | A: Data gateway | B: Pick-up by script (**recommended**) |
|---|---|---|
| Second computer | Yes. Microsoft does not support the gateway on a domain controller, and this server is one | No |
| Inbound connection from the internet | No | No |
| Starts the case | At once | At the next run, for example every 5 minutes |
| Licence | A premium licence of Power Automate, for the custom connector and the gateway | Only standard connectors: Forms, SharePoint, Outlook. Check the current terms |

**Never open the server to the internet for this.** It is the domain controller: whoever takes it over controls every account and
every computer of the domain. Both variants only need outgoing connections.

## 1. Service token

**Administration** → **API tokens** → **Create token** → template **Microsoft Forms and Power Automate**. It already contains:

- Permission: only **Start cases** (`cases:create`)
- **Require HR confirmation for new cases: on.** Without it, a wrong form could lock an account.

Add yourself:

- An end, for example one year. The administrators get a notice seven days before.
- Variant B: allow only the address of the computer that runs the script (`127.0.0.1` and `::1` on the server itself)

The token is shown once. Do not put it into an email, a chat or a script. Before it expires, open the token and choose **New value**.
The old value can keep working for up to 24 hours, so there is time to save the new one.

## 2. Forms

Create both forms in [Microsoft Forms](https://forms.office.com/) **as group forms of the HR group**, so that they do not belong to one person.
Under **Settings**, choose **Specific people in my organization** and enter the HR group. Never choose “Anyone can respond”.
Switch on **Record name**.

**Do not ask for the IBAN.** It would be stored in several cloud services without need. Finance receives a ticket and enters it.

### Form “New employee”

| Question | Type | Required | Allowed values | API field |
|---|---|---|---|---|
| First name | Text | Yes | | `firstName` |
| Last name | Text | Yes | | `lastName` |
| Start date | Date | Yes | From today | `entryDate` |
| Function | Text | Yes | | `function` |
| Department | Choice | Yes | The names from Administration → Departments | `department` |
| Login name of the supervisor | Choice | Yes | For example `hans.meier`, `petra.wolf` | `supervisor` |
| Workload in per cent | Choice | Yes | 100, 80, 60, 50, 40 | `workload` |
| Location | Choice | Yes | The names from Administration → Locations | `location` |

### Form “Employee leaves”

| Question | Type | Required | Allowed values | API field |
|---|---|---|---|---|
| Login name of the employee | Text | Yes | For example `lea.mueller` | `login` |
| Exit date | Date | Yes | End of the contract | `exitDate` |
| Last working day | Date | Yes | Not after the exit date | `lastWorkDay` |

Choices must be written exactly as in the administration. Update the form when a department, location or supervisor changes.

## Variant B: pick-up by script

### 3. SharePoint list

Create a SharePoint site that only HR can open, and in it the list **HR requests**. Create the columns with exactly these names, because the
script uses them:

| Column | Type |
|---|---|
| `RequestType` | Choice: `Onboarding`, `Offboarding` |
| `Status` | Choice: `New`, `Sending`, `Done`, `Exists`, `Error`; default `New` |
| `FirstName`, `LastName`, `JobFunction`, `Department`, `Supervisor`, `Workload`, `Location`, `EntryDate` | Single line of text, not required |
| `Login`, `ExitDate`, `LastWorkDay` | Single line of text, not required |
| `CaseNumber` | Single line of text |
| `Result` | Multiple lines of text, **plain text** |

- **Dates are text on purpose.** A date column stores midnight in the time zone of the site, which can become the day before.
- **List settings** → **Indexed columns**: add `Status`. Microsoft Graph can otherwise refuse the filter.
- The list contains personal data. Delete finished entries regularly, for example after 30 days.

### 4. Two flows that fill the list

In [Power Automate](https://make.powerautomate.com/): **Create** → **Automated cloud flow**. One flow for each form:

1. Trigger **When a new response is submitted** (Microsoft Forms). *Form Id*: the form. A group form is not in the list: choose **Enter custom value** and paste the part after `id=` from its address.
2. Action **Get response details** (Microsoft Forms). *Form Id*: the same. *Response Id*: `Response Id` from the trigger.
3. Action **Create item** (SharePoint). *Site Address* and *List Name*: the list. Fill the columns with the answers:

   | Column | Value for “New employee” |
   |---|---|
   | `Title` | Expression `concat(outputs('Get_response_details')?['body/responder'], ' ', utcNow('yyyy-MM-dd HH:mm'))` |
   | `RequestType` | `Onboarding` |
   | `Status` | `New` |
   | `EntryDate` | Expression `formatDateTime(<answer Start date>, 'yyyy-MM-dd')` |
   | `Workload` | The answer, without a per cent sign |
   | All others | The matching answer |

   For “Employee leaves”: `RequestType` = `Offboarding`, `Login`, and `ExitDate` and `LastWorkDay` with the same date expression.
   Insert `<answer …>` by choosing the answer in **Dynamic content** while the expression is open.

### 5. One flow that informs HR

1. Trigger **When an item is created or modified** (SharePoint) on the list.
2. **Condition**: `Status Value` is equal to `Error`, **or** `Status Value` is equal to `Exists`.
3. If yes: **Send an email (V2)** (Office 365 Outlook) to the mailbox of HR, with `Result`, `CaseNumber` and `Link to item`.

A second flow finds requests that nobody picks up: **Recurrence** every hour → **Get items** with the filter query
`Status eq 'New' and Created lt '@{addHours(utcNow(), -1)}'` → **Condition** `length(outputs('Get_items')?['body/value'])` is greater than `0` →
**Send an email (V2)** to HR and IT.

### 6. App registration for the script

The script signs in with a certificate, and it gets access **to this one site only**.

1. On the computer that will run the script, as administrator:

   ```powershell
   $certificate = New-SelfSignedCertificate -Subject 'CN=Surrwerk Forms import' -CertStoreLocation Cert:\LocalMachine\My `
       -KeyExportPolicy NonExportable -NotAfter (Get-Date).AddYears(1)
   Export-Certificate -Cert $certificate -FilePath .\forms-import.cer
   $certificate.Thumbprint
   Install-Module Microsoft.Graph.Authentication -Scope AllUsers
   ```

2. [Microsoft Entra admin center](https://entra.microsoft.com/) → **App registrations** → **New registration**, single tenant, no redirect address.
   Note the application ID and the tenant ID.
3. **Certificates & secrets** → **Certificates** → upload `forms-import.cer`. Do not create a client secret.
4. **API permissions** → **Microsoft Graph** → **Application permissions** → `Sites.Selected` → **Grant admin consent**. This alone opens no site.
5. An administrator gives the app access to the site. This needs `Sites.FullControl.All` once, for the person and not for the app:

   ```powershell
   Connect-MgGraph -Scopes Sites.FullControl.All
   $site = Invoke-MgGraphRequest -Uri 'v1.0/sites/<tenant>.sharepoint.com:/sites/<name of the site>'
   $site.id
   $body = @{ roles = @('write'); grantedToIdentities = @(@{ application = @{ id = '<application ID>'; displayName = 'Surrwerk Forms import' } }) }
   Invoke-MgGraphRequest -Method POST -Uri "v1.0/sites/$($site.id)/permissions" -Body ($body | ConvertTo-Json -Depth 5) -ContentType 'application/json'
   ```

### 7. Scheduled task

The script can run on the server or on another computer of the domain. Use an account of its own **without administrator rights**, here
`SURRWERK\svc-forms`. It needs the right **Log on as a batch job**, which ordinary accounts do not have on a domain controller, and read access
to the private key: `certlm.msc` → the certificate → **All Tasks** → **Manage Private Keys**.

As administrator, in the folder with the scripts:

```powershell
$file = 'C:\ProgramData\SurrwerkForms\token.bin'
./Import-FormsRequests.ps1 -SaveToken -TokenPath $file -Account SURRWERK\svc-forms

# First look what would happen:
$options = @{ TenantId = '<tenant ID>'; ClientId = '<application ID>'; CertificateThumbprint = '<thumbprint>'
    SiteId = '<ID of the site>'; TokenPath = $file; BaseUrl = 'https://srv01.surrwerk.local:8443' }
./Import-FormsRequests.ps1 @options -WhatIf
```

The token file is encrypted for this computer, and only administrators and the account can read it. Then create the task:

```powershell
$arguments = "-NoProfile -File `"$PWD\Import-FormsRequests.ps1`" " + (($options.GetEnumerator() | ForEach-Object { "-$($_.Key) `"$($_.Value)`"" }) -join ' ')
$action = New-ScheduledTaskAction -Execute (Get-Command pwsh).Source -Argument $arguments
$trigger = New-ScheduledTaskTrigger -Once -At (Get-Date) -RepetitionInterval (New-TimeSpan -Minutes 5)
$settings = New-ScheduledTaskSettingsSet -MultipleInstances IgnoreNew -ExecutionTimeLimit (New-TimeSpan -Minutes 4)
$account = Get-Credential SURRWERK\svc-forms
Register-ScheduledTask 'Surrwerk Forms import' -Action $action -Trigger $trigger -Settings $settings `
    -User $account.UserName -Password $account.GetNetworkCredential().Password
```

The computer must trust the certificate of the ticket system, see [HTTPS](admin.md#https).

## Variant A: data gateway

1. Install the **on-premises data gateway** (standard mode) on a second Windows computer that is always on, never on the domain controller. Sign in and
   register it. The computer must reach the ticket system and trust its certificate.
2. Power Automate → **Custom connectors** → **New custom connector** → **Import an OpenAPI file** →
   [`connector.swagger.json`](connector.swagger.json). Power Automate only accepts OpenAPI 2.0, so this file is generated from the description of the API.
   A test checks that both match. It does not contain the IBAN.
3. **General**: switch on **Connect via on-premises data gateway** and set the host to your server, e.g. `srv01.surrwerk.local:8443`.
   **Security**: API key, header `Authorization`.
4. **Create connector** → **Test** → **New connection**: enter `Bearer swt_…` as key and choose the gateway. The token is stored in the connection. Do not share the connection.
5. One flow for each form: trigger and **Get response details** as in step 4 of variant B, then **Start an onboarding** or **Start an offboarding** of the connector:

   | Field | Value |
   |---|---|
   | `entryDate`, `exitDate`, `lastWorkDay` | Expression `formatDateTime(<answer>, 'yyyy-MM-dd')` |
   | `workload` | Expression `int(<answer>)` |
   | All others | The matching answer |

6. In the **Settings** of this action, switch on **Secure inputs** and **Secure outputs**. The history of the flow then shows no personal data.
7. Add **Send an email (V2)** to HR after it. In **Configure run after**, choose **has failed** and **has timed out**. Text: “The request of
   `Responders' Email` was not accepted. Please look at it in the ticket system.” With secure outputs, the message of the API is not available in the email.

## What happens if something goes wrong

| Case | Variant B | Variant A |
|---|---|---|
| Onboarding with a missing or unknown value, for example the department | The case starts. HR completes the value in the ticket | The same |
| No name, wrong format or unknown employee: `400`, `404`, `422` | Status `Error` with the reason. HR corrects the entry and sets the status to `New` | Email to HR, who start the case by hand |
| A case is already running, `409` | Status `Exists` with the number of that case. Nothing is started twice | Email to HR |
| Token invalid or expired, `401` | All entries wait. `Result` shows the reason, HR and IT get the hourly email | Email to HR for every request |
| Server or network unavailable | The same. The next run continues | Power Automate tries again a few times, then email to HR |
| Script interrupted | Status `Sending`. The next run sends it again and gets the existing number with `409` | – |

`Exists` can also mean two people with the same name and start date. HR then starts the second case by hand.

## Example with fictional data

**Form answer:** Lea Müller, 1 February 2027, Administrative assistant, Finance, `hans.meier`, 80, Headquarters

**Request**

```json
{"firstName": "Lea", "lastName": "Müller", "entryDate": "2027-02-01", "function": "Administrative assistant",
 "department": "Finance", "supervisor": "hans.meier", "workload": 80, "location": "Headquarters"}
```

**Answer**, status `201`

```json
{"caseNumber": "EIN-2027-0001", "personnelNumber": "", "status": "running",
 "url": "https://srv01.surrwerk.local:8443/cases/EIN-2027-0001", "warnings": ["HR must confirm the data before the case continues"]}
```

**Result:** case `EIN-2027-0001` (the personnel number follows after the confirmation) with the open ticket “Enter master data once” for HR, already filled in. After HR has completed it, the process continues.
Finance receives a ticket for the missing IBAN.

## Troubleshooting

| Status | Meaning | Solution |
|---|---|---|
| `400` | The request has the wrong format | Check the names of the columns and the date format `yyyy-MM-dd` |
| `401` | Token missing, wrong, revoked, expired or not valid from this address | The audit log names the reason. Create a new token and save it with `-SaveToken`. Variant A: the key must start with `Bearer ` |
| `403` | The token lacks `cases:create`, or the settings of the API do not allow the address | Compare the token in the administration with step 1 |
| `404` | The login name of the employee is unknown | Compare it with the case of the onboarding |
| `409` | A case for this person is already running | Open the case with the number from the message |
| `422` | A value is wrong or missing | The message names the field |

| Problem of the script | Solution |
|---|---|
| “The requests cannot be read … Access denied” | Repeat step 6.5. Admin consent for `Sites.Selected` alone is not enough |
| The certificate is not found or the key cannot be read | Thumbprint without spaces; read access to the private key for the account |
| The filter is refused | Index the column `Status` |
| It works by hand, but not as a task | Right **Log on as a batch job**, access to the script folder and the module installed for all users |

## Checklist for a real tenant

- [ ] Somebody outside the HR group cannot open the forms
- [ ] An answer appears in the list with status `New` and the correct date
- [ ] `-WhatIf` lists the entry and changes nothing
- [ ] After the next run, the status is `Done`, and the ticket for HR is open and filled in
- [ ] The same answer again gives `Exists` with the same number
- [ ] An unknown login name in “Employee leaves” gives `Error` and an email to HR. After a correction and `New`, the case starts
- [ ] With the ticket system stopped, the entry stays on `New`, and the case starts after the restart
- [ ] The app registration cannot open another SharePoint site
- [ ] An offboarding from the form locks no account before HR has confirmed it
- [ ] Variant A only: the connector accepts the file, and the history of the flow shows no personal data
