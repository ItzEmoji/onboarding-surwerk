# Administration guide

[installation.md](installation.md) describes the installation.

## Settings

Changes apply at once, except for the database connection. Every change is in the **Log**, passwords only as "changed".

| Section | Content |
|---|---|
| Users and roles | Local and domain accounts, teams, passwords of local accounts. The last active local administrator cannot be removed. |
| Sign-in | “Domain account” on the sign-in page, AD groups and roles, attempts, length of sessions |
| Profile pictures | Allow Gravatar, address of the service |
| Role profiles | AD groups, software, floors, workshop, charging station, high voltage |
| Departments, Locations, Cost centres, Devices | Master data and inventory |
| Process | Reminder, badge time window, times on the last working day, due dates |
| Public holidays | Do not count as working days. Add them every year. |
| Language | Language of the installation, see [Language](#language) |
| Active Directory | Connection, target OU, pattern for login names, simulation mode |
| Search in AD | Look up users and groups, changes nothing |
| Notifications, Outbox | SMTP, templates, state of every message |
| API | Switch on and off, limit to certain addresses, allow tokens without an end |
| API tokens | All tokens with rights, restrictions, status and last use. Create, change, pause, renew and revoke service tokens. Personal tokens of others can only be paused or revoked. See [REST API and tokens](api.md). |
| Password rules | Rules for the passwords of local accounts. Shows the change of the [configuration file](configuration.md) before saving. |
| Database | Check and change the connection, schema version. Shows the change of the file before saving. |
| Demo | Load sample data |

Master data that a case uses is deactivated, not deleted. Changed deadlines and holidays do not move timers that are
already running.

![Settings for Active Directory](images/administration.png)

## Language

English and German come with the program. You can add more without rebuilding it: [Add a language](translations.md).

The language of a page is chosen in this order: the choice in the profile, the language of the browser, the language of the installation. An email
has the language of its recipient’s profile, otherwise the one of the installation. There are two places to set the language of the installation:

1. **`config.toml`** holds the language of the installation. Restart the service after a change. Without an entry it is English.

   ```toml
   [interface]
   language = "de" # the code of an installed language
   ```

2. **Administration → Language** takes effect at once and comes first. “Language of the installation” hands the choice back to `config.toml`.

Messages of the API, the audit log and new lines in the history always have the language of the installation. What is already written stays as
it is. The program does not translate email templates that you changed, or master data. The log file, the PowerShell scripts
and the description of the API are always English.

## Accounts

Account types, password rules, sessions and the emergency access: [Accounts and sign-in](authentication.md).
Single sign-on: [Microsoft Entra ID](entra-id.md). Accounts from an identity system: [SCIM](scim.md).

In the user list, “(by mapping)” marks roles that come from an AD group. Create a domain account in advance if somebody must be a
supervisor or an onboarding buddy before their first sign-in. It is connected with the `objectGUID` at that sign-in.

When the program updates a database from an earlier version, accounts with a password become local accounts and all others
domain accounts. If only domain accounts were administrators, create a local one with `--create-admin`.

## Profile pictures

Everybody has initials and can upload a picture. The program checks the content, cuts out a square, and stores it again with
256 × 256 pixels. The location and other data of the photo are lost on purpose. To remove a picture, open the person under
**Users and roles**.

**Gravatar** is off at first. If you allow it, people can choose it. This server then sends the SHA-256 hash of their email
address to the service and stores the picture for a day. Browsers never contact the service. The hash is not anonymous: somebody who
knows an address can recognise it. You can enter a compatible service, for example `https://seccdn.libravatar.org/avatar/`.
If you switch it off, the pictures disappear within ten minutes.

## Active Directory

The installer can set all of this up and enters the values itself. By hand:

1. Create an OU, the groups of the role profiles and a service account with rights on this OU only.
2. Enter the values, and the CA file for a self-signed certificate. **Test connection** checks the sign-in and the rights without changing anything.
3. Switch simulation mode off.

The service account only needs rights on the target OU and never a membership in "Domain Admins". The program

- only changes objects in the target OU, even if the service account could do more,
- never deletes an account; an offboarding disables it and removes its groups,
- only grants groups that are in the target OU too.

Cases from simulation mode have no real account. Work with new cases after you switch.

## Cases

- **Trigger now** on the page of a case ends a waiting time at once, for example in a presentation.
- **Try again** repeats a failed step. It does not create a second account.
- **Cancel case** needs a reason. Changes in AD stay; the history lists what must be cleaned up by hand.

## Service

```powershell
Get-Service SurrwerkTickets
Restart-Service SurrwerkTickets
Get-Content C:\ProgramData\SurrwerkTickets\surrwerk.log -Tail 50 -Wait
```

The service runs under its own account `NT SERVICE\SurrwerkTickets` without administrator rights and restarts after a
failure. Open cases and timers are in the database and continue after a restart. Errors at the start are in the Event
Viewer under "Application". The log file grows; you may delete it while the service is stopped. It never contains IBANs or
passwords.

**Update, repair and remove:** see [installation.md](installation.md#update). If role profiles from an earlier version use German group
names such as `GG_Buero`, they stay valid: the program never renames groups.

## HTTPS

The program serves HTTPS itself. Without a certificate, it only accepts connections from the server itself; with any other
address, it refuses to start and names the solution.

- **From the installer:** a self-signed certificate for two years. Browsers warn until `web.pem` is a trusted root certificate on the
  computers, for example through a group policy. **Repair** renews it when less than 30 days are left.
- **Self-signed, by hand:** `surrwerk-tickets.exe certificate C:\ProgramData\SurrwerkTickets srv01.surrwerk.local` writes `web.pem` and `web.key`.
- **Own certification authority:** set `tls_cert` and `tls_key` to PEM files that the service account may read, and `listen = ":8443"`.

Restart the service after a change. The installer never replaces a certificate of another authority; it only reports when it ends.

## Backup

Two things belong together: the **database** and **`config.toml`**. Without `secret_key` from this file, stored passwords
(AD, SMTP, initial passwords that have not been shown yet) cannot be decrypted. Both contain personal data or secrets:
store the copies apart from each other, readable only for administrators.

```powershell
$mysql = "$env:ProgramFiles\MySQL\MySQL Server 8.4\bin"
& "$mysql\mysqldump.exe" --host=127.0.0.1 --user=root -p --single-transaction --no-tablespaces `
    --result-file=D:/Backup/surrwerk.sql surrwerk
Copy-Item C:\ProgramData\SurrwerkTickets\config.toml E:\Keys\
```

`--result-file` matters: redirecting with `>` in PowerShell can damage accented letters.

## Restore

The backup replaces the tables in the target database. Back up the current state first.

```powershell
Stop-Service SurrwerkTickets
& "$mysql\mysql.exe" --host=127.0.0.1 --user=root -p surrwerk -e "source D:/Backup/surrwerk.sql"
Copy-Item E:\Keys\config.toml C:\ProgramData\SurrwerkTickets\
Start-Service SurrwerkTickets
```

On a new server, [install](installation.md) first. Then restore the database and copy only `secret_key` from the old `config.toml` into the new one,
because the new database has another password. Timers whose time has passed trigger at once after the start.
