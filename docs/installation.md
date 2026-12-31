# Installation

Surrwerk Tickets runs on one Windows Server 2025. The installer sets up everything on it: MySQL, database, HTTPS certificate, the
Windows service, the firewall rule and, if you want, the objects in Active Directory. The rest happens in the browser, in the
[first-run setup](first-run-setup.md).

> **Create a snapshot of the VM first.** The installer installs programs and can change Active Directory. It shows everything before it
> starts, but only a snapshot takes you back completely.

## Two ways with the installer

If you prefer to do every step yourself, see [Manual installation](#manual-installation). Both ways here use the same `install.ps1` and end in the same place.

| | Script | MSI |
|---|---|---|
| Start | Download `install.ps1` from the [latest release](https://github.com/ItzEmoji/onboarding-surwerk/releases/latest) and run it | Download `SurrwerkTickets-<version>.msi` and double-click it |
| Then | It downloads and checks the other files itself | Leave “Continue setup” selected on the last page |

For the script, open PowerShell in the folder of the download. This line allows this one file and
runs it. It applies only to this start and changes no setting of Windows, also where scripts are switched off:

```powershell
powershell -ExecutionPolicy RemoteSigned -Command "Unblock-File .\install.ps1; .\install.ps1"
```

If you have unpacked the `.zip` instead, double-click `install.cmd` in it. It does the same.

Without parameters, it shows a menu. It asks for administrator rights itself. Windows PowerShell 5.1, which is part of the server, is enough.

### Is the file genuine?

The MSI and the script are not signed, so Windows says that it does not know the publisher. Compare the checksum before you
continue: it must be the same as the line of this file in `SHA256SUMS` of the same release.

```powershell
(Get-FileHash .\SurrwerkTickets-0.5.0.msi).Hash.ToLower()
```

If it differs, delete the file. If it is the same, select **More info → Run anyway**. No security feature has to be switched off.
`install.ps1` checks every file that it downloads in the same way and stops if one differs.

## Questions

All questions come at the beginning. Enter takes the answer in brackets. Afterwards you see the plan and every change of a configuration
file, and nothing happens before you confirm.

| Question | Default | Name in the answer file |
|---|---|---|
| Install MySQL, or stop to install it yourself? Only if there is none | `install` | `mysql`: `install`, `existing` |
| Port for MySQL | 3306, or the next free one | `mysqlPort` |
| Password of the MySQL user root. Only for a server that was there before | | `mysqlRootPassword` |
| Who may open the web interface? `local` means only this server, without HTTPS | `network` | `access`: `network`, `local` |
| Port of the web interface | 8443, or the next free one | `port` |
| Name under which people open it | Full name of the server | `name` |
| Connect to Active Directory? Only on a computer in a domain | `simulation` | `directory`: `yes`, `simulation`, `later` |
| Create the OU, the groups and a service account? | `yes` | `createDirectoryObjects`: `yes`, `no` |
| Name of the OU, directly below the domain | `Surrwerk` | `ouName` |
| Login name of the service account | `svc-surrwerk` | `serviceAccount` |
| Password of the service account. Only if the account was there before. It is tried at once | Empty: the account gets a new random password. Other programs that use it need it too | `servicePassword`, also `""` |

The installer finds out the domain, the domain controller and the base DN itself, and creates random passwords.

An existing MySQL server on this computer is used as it is. The installer creates one database and one user in it and changes nothing else.
MySQL on another computer is not supported by the installer; enter it in [`config.toml`](configuration.md) yourself.

## Parameters

| Parameter | Effect |
|---|---|
| `-Action Install`, `Repair`, `Update`, `Uninstall`, `Status` | Skips the menu |
| `-Version 0.5.0` | This version instead of the latest one |
| `-WhatIf` | Shows the plan and the differences, changes nothing |
| `-Offline <folder>` | Takes all files from this folder instead of the internet |
| `-Unattended` | Asks nothing and takes the default answers |
| `-AnswerFile <file>` | Takes the answers from this file. Questions without an answer are still asked, unless `-Unattended` is set |

The exit code is 0 for success, 1 for an error, and 2 if `Status` has found something to repair.

### Without questions

```json
{
  "access": "network",
  "port": 8443,
  "name": "srv01.surrwerk.local",
  "directory": "yes"
}
```

```powershell
.\install.ps1 -Action Install -Unattended -AnswerFile .\answers.json
```

If the file contains a password, only administrators should be able to read it. Delete it afterwards.

### Without internet

Put these files into one folder on another computer. The first four belong to the release, the addresses of the last two are in
[`dependencies.json`](../installer/dependencies.json):

- `install.ps1`, `SHA256SUMS`, `SurrwerkTickets-<version>.msi`, `surrwerk-tickets_v<version>_windows_amd64.zip`
- the MSI of MySQL Server and `VC_redist.x64.exe` from Microsoft, with the file names given there

```powershell
.\install.ps1 -Action Install -Offline D:\Files
```

If a file is missing, the installer names it and its address.

## What is created where

| What | Where |
|---|---|
| Program, scripts, `install.ps1` | `C:\Program Files\SurrwerkTickets` |
| Service `SurrwerkTickets` | Own account `NT SERVICE\SurrwerkTickets`, no administrator rights, automatic start |
| Configuration and its backups | `C:\ProgramData\SurrwerkTickets\config.toml` |
| Certificate for HTTPS | `web.pem` and `web.key` in the same folder; trusted on this server |
| Logs of the program and the installer | `surrwerk.log` and `logs\` in the same folder, without secrets |
| Password of the MySQL user root | `mysql-root.cnf` in the same folder, only for administrators, not for the service |
| Record of what was created | `install-state.json` in the same folder |
| MySQL 8.4 and its service `MySQL84` | `C:\Program Files\MySQL`, data in `C:\ProgramData\MySQL\MySQL Server 8.4`. Only reachable on this server |
| Database `surrwerk`, user `surrwerk_app` | The user may only use this database |
| Firewall rule | The port of the web interface, only in the domain network |
| Active Directory, if chosen | OU, six groups, service account with rights on this OU only, LDAPS certificate if there is none |

Only administrators and the service may open `C:\ProgramData\SurrwerkTickets`.

**Afterwards, by hand:**

- Keep a copy of `config.toml` in a safe place outside the server. Its key decrypts the stored passwords.
- Other computers warn about the certificate until `web.pem` is a trusted root certificate there, for example through a group policy.
  You can also use a certificate from your own authority, see [admin.md](admin.md#https).

## Check and repair

```powershell
& 'C:\Program Files\SurrwerkTickets\install.ps1' -Action Status
& 'C:\Program Files\SurrwerkTickets\install.ps1' -Action Repair
```

The Start menu entry **Surrwerk Tickets setup and repair** opens the same menu. Status only checks. Repair shows the same table and then
proposes what to correct:

- missing or damaged program files, service settings, folder permissions, firewall rule
- stopped services, a missing service of MySQL, an outdated database
- a certificate that ends in less than 30 days
- missing values in `config.toml`

It never deletes data and never resets a setting that works. It reports a damaged `config.toml` with the line, but does not guess: restore
one of the backups beside it. If the program files are damaged, start the `install.ps1` of the release, because it brings them along.

## Update

```powershell
& 'C:\Program Files\SurrwerkTickets\install.ps1' -Action Update
```

It gets the latest release, backs up the database into `C:\ProgramData\SurrwerkTickets\backups`, installs the new version and waits until
it answers. The program updates its tables when it starts. Configuration and data stay. The new MSI alone also updates the program,
but **without a backup**.

An older version is refused, because it does not know the newer tables. To go back, restore the snapshot, or uninstall the program, restore
the [backup](admin.md#restore) and install the older version.

**From a manual installation**, also of version 0.4.0 or earlier: back up the database, run `Uninstall-TicketService.ps1` from the
archive, and then install as described above. The installer finds MySQL, the database and `config.toml` and keeps them.

## Uninstall

```powershell
& 'C:\Program Files\SurrwerkTickets\install.ps1' -Action Uninstall
```

| Choice | Removes | Name in the answer file |
|---|---|---|
| `program` (default) | Program, service, firewall rule. All data stays | `remove` |
| `selection` | Asks for every part | `remove`, then `removeProgram`, `removeData`, `removeMySql` |
| `everything` | Also database, configuration, pictures, logs, and MySQL | `remove` |

- Before data is deleted, it offers a backup in `C:\ProgramData\SurrwerkTickets-backup` (`backup`), and you must type the name of the database (`confirmDatabase`).
- Only what the installer has created is removed. A MySQL server or a certificate that was there before is never touched, and MySQL stays if
  it contains other databases.
- For Active Directory, there is always a separate question (`removeDirectory`, default `no`). Accounts of employees are **never** deleted.
  Groups with members and an OU with objects stay.
- At the end, a list shows what was removed and what is still there.

**Windows Settings → Installed apps** removes the program and the service and keeps everything else. To remove the rest later, start `install.ps1` from a
release again.

## Manual installation

Instead of the installer, you can carry out every step yourself with small scripts. You need PowerShell 7.0 or later, and you install
[MySQL 8.4 LTS](https://dev.mysql.com/downloads/mysql/8.4.html) yourself first; set `bind-address=127.0.0.1` in its `my.ini`.

Download `surrwerk-tickets_v<version>_windows_amd64.zip` of the release, [compare its checksum](#is-the-file-genuine), unpack it, and open
PowerShell 7 as administrator in the unpacked folder. `Get-Help <script> -Full` describes each script, and `-WhatIf` shows its changes.

```powershell
Set-ExecutionPolicy RemoteSigned -Scope Process   # only for this window
Get-ChildItem -Recurse *.ps1 | Unblock-File

# 1. Check what is missing. Changes nothing.
./powershell/setup/Test-Prerequisites.ps1 | Format-Table -Wrap

# 2. Database, user and config.toml with random passwords
./powershell/setup/Initialize-Database.ps1

# 3. HTTPS: certificate, key and the entries in config.toml
./powershell/setup/New-WebCertificate.ps1

# 4. Service, permissions and firewall rule
./powershell/setup/Install-TicketService.ps1
```

Then open `https://<server>:8443/setup` in a browser on the server. The code for the [first-run setup](first-run-setup.md) is in
`C:\ProgramData\SurrwerkTickets\setup-code.txt`.

**Active Directory** (optional, on the domain controller): enter the printed values in the setup or in the administration.

```powershell
./powershell/setup/Initialize-LdapsCertificate.ps1   # only if LDAPS is missing
./powershell/setup/Initialize-LabDirectory.ps1       # OU, groups and service account with rights on this OU only
```

| Later | Command |
|---|---|
| Update | Back up the database, then `Install-TicketService.ps1 -Source <new surrwerk-tickets.exe>` |
| New certificate | `New-WebCertificate.ps1 -Force` |
| Uninstall | `Uninstall-TicketService.ps1`. Database, configuration and Active Directory stay |

Stay with one way: Repair, Update and Uninstall of the installer are for installations that it made. To change to the installer, see
[Update](#update).

## If something goes wrong

After a failed step, the installer says what happened. What is marked “done” is complete and stays. Correct the cause and
start it again: it continues at the failed step. Details are in `C:\ProgramData\SurrwerkTickets\logs`.

| Problem | Solution |
|---|---|
| “cannot be loaded … not digitally signed” or “running scripts is disabled” | Use the line at the top of this page, or `install.cmd` from the archive |
| The same message although you did | A group policy decides (`Get-ExecutionPolicy -List`, `MachinePolicy` or `UserPolicy`). Ask whoever manages it, or use the MSI and set up the rest by hand |
| “… was changed or is damaged” | Unpack the archive again. A file is not the one that was delivered |
| “The password of … is missing or wrong” | Type it again, or press Enter to give the account a new one |
| “The checksum … is wrong” | Download again. If it stays wrong, do not use the file and open an issue |
| “This release has no installer” | The release is older than the installer. Choose a later one |
| “Port … used by …” | Choose another port, or stop the program that is named |
| “Data of an earlier MySQL server is there” | Move the named folder away, or install that server again. The installer never deletes it |
| MySQL does not start | Read `C:\ProgramData\MySQL\MySQL Server 8.4\Data\mysql.err` |
| The page does not open on the server | `Get-Service SurrwerkTickets`, then `surrwerk.log` and the Event Viewer → Application |
| The page does not open on another computer | The firewall rule only applies to the domain network. Check the network profile with `Get-NetConnectionProfile` |
| “/setup” is refused | The setup only opens on the server itself. The code is in `C:\ProgramData\SurrwerkTickets\setup-code.txt` |
| LDAPS fails | The name of the server must be in the certificate, and the CA file must have issued it |
