# Uninstall

You choose what is removed. Accounts of employees in Active Directory are never deleted.

Start it in one of these ways. All of them open the same pages:

- Windows Settings → **Apps → Installed apps** → Surrwerk Tickets → **Uninstall**, or the classic "Programs and Features"
- Start menu → **Uninstall Surrwerk Tickets**
- Double-click the MSI of the installed version → **Remove**

| Page | What it does |
|---|---|
| 1. What should be removed? | The components below. **Keep my data** switches off database, configuration, language files, logs, MySQL and earlier backups. **Remove everything** selects the whole list. Below it, the backup of the database and its folder |
| Access to MySQL | Appears only if the installer does not know the password of the MySQL user `root`. It is used once, and neither stored nor written to a log |
| 2. Is this right? | What is removed and what stays. With the database, **Uninstall** works only after you tick **Delete the database permanently** |
| 3. Progress | Every step by name. You can no longer cancel |
| 4. Result | What was removed, what is still there and where, and the path of the backup |

Until you press **Uninstall** on page 2, nothing changes. If the database cannot be reached after that, a message offers **Retry**, **Ignore** (keep the database
and continue) and **Cancel** (the program stays).

The same is possible as text in PowerShell:

```powershell
& 'C:\Program Files\SurrwerkTickets\install.ps1' -Action Uninstall
```

The script shows a list. Switch a component on or off with its number, `k` keeps all data, `a` selects everything, Enter continues.

| Component | Selected at first | Shown if |
|---|---|---|
| Program and Windows service | yes, always | always |
| Firewall rule | yes | the installer has created it |
| **Database and its user**, with all cases, accounts and profile pictures | **yes** | always |
| Configuration files, with the key for the stored passwords | yes | always |
| Own language files | yes | there are some |
| Logs | yes | always |
| MySQL Server and its data folder | no | the installer has installed it |
| Backups of the configuration, and of the database before updates | no | there are some |
| Certificates | no | the installer has created them |
| Service account, groups and OU in Active Directory | no | the installer has created them |

In PowerShell, too, nothing changes before you confirm. If the database is selected, you type its name.

## What happens, in this order

1. The service stops.
2. The database is saved in `C:\ProgramData\SurrwerkTickets-backup` or a folder that you choose. The file is checked. If this fails,
   nothing is deleted and the service starts again. Beside it is a copy of `config.toml`, because its key decrypts the stored passwords. **Both files contain
   personal data and secrets.** Only administrators can read them. Delete them when you no longer need them.
3. The database and its user are deleted, and the script checks that both are gone.
4. MySQL, if selected.
5. Active Directory, certificates, firewall rule, files and the program.

From step 4 on, a failed step does not stop the others. The result names it. Correct the cause and start the uninstall again: it continues with what is left.

## When PowerShell continues

Some things cannot be done inside the MSI. The last page then offers to continue in PowerShell. Windows asks for administrator rights again, and a visible
window takes over your choices, shows every step and stays open until you press Enter.

- **MySQL Server:** Windows cannot run two MSIs at the same time, so MySQL is removed after ours has finished. Its database is already gone then.
- **A step has failed:** the window tries it again. If the whole uninstall has failed, the program is still there, and the window starts from the beginning.

The scripts for it are in a folder in `C:\Windows\Temp` that only administrators can change. It removes itself at the end. If you do not continue, run
`install.ps1` from the [release page](https://github.com/ItzEmoji/onboarding-surwerk/releases) later and choose Uninstall.

## What protects your data

- **Database:** it is deleted only if `config.toml` names it, it is on this server, and it contains the tables of this program and no
  others. Its user is deleted only if it has no rights for other databases.
- **MySQL** stays if it contains another database. This is checked again directly before removing it, and the result names the database.
- **Active Directory:** a group with members and an OU with objects stay.
- **Files:** only folders of this installation are touched. A link in them is removed, but not followed.
- **Upgrades** remove the old version internally, but never data.
- **What was there before** the installer stays: a MySQL server, a certificate, a group.

## Without questions

```powershell
.\install.ps1 -Action Uninstall -KeepData
.\install.ps1 -Action Uninstall -Remove Database,Configuration,Logs -BackupPath D:\Backup -ConfirmDatabaseName surrwerk
.\install.ps1 -Action Uninstall -RemoveAll -ConfirmDatabaseName surrwerk -WhatIf
```

| Parameter | Effect |
|---|---|
| `-KeepData` | Removes only the program, the service and the firewall rule |
| `-Remove <list>` | Also removes these: `Database`, `Configuration`, `Files`, `Logs`, `MySql`, `Backups`, `Certificates`, `Directory`. `Files` are the own language files |
| `-RemoveAll` | Removes everything in the table |
| `-ConfirmDatabaseName <name>` | Must be exactly the name of the database. Otherwise nothing is removed |
| `-BackupPath <folder>` | Folder for the backup. It must not be in a folder that is removed |
| `-SkipBackup` | Deletes the database without a backup |
| `-WhatIf` | Only shows what would happen |

With `-Unattended` and no selection, all data stays, because nobody can confirm. `KeepFirewall` in the list keeps the firewall rule.

The MSI alone, without pages, removes only the program, the service and the firewall rule. Properties allow more:

```text
msiexec /x {ProductCode} /qn REMOVE_DATABASE=1 REMOVE_CONFIG=1 BACKUP_PATH="D:\Backup"
```

| Property | Effect with `1` |
|---|---|
| `REMOVE_DATABASE`, `REMOVE_CONFIG`, `REMOVE_FILES`, `REMOVE_LOGS`, `REMOVE_BACKUPS`, `REMOVE_CERTIFICATES`, `REMOVE_DIRECTORY` | Removes this component. For the database, the property is the confirmation, so no name is asked |
| `REMOVE_MYSQL` | Works only for MySQL from the ZIP archive. MySQL with its own MSI stays; use `install.ps1` for it |
| `SKIP_BACKUP` | Deletes the database without a backup |
| `BACKUP_PATH=<folder>` | Folder for the backup |

The product code is in the registry, in `HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\SurrwerkTickets`, value `QuietUninstallString`. If the
database cannot be deleted, `msiexec` ends with 1603 and nothing was changed.

## Problems

| Message | Solution |
|---|---|
| The administrator access to MySQL is missing or no longer works | Enter the password of the MySQL user `root`. It is used once and not stored |
| The database cannot be deleted: the MySQL service does not run | Start the service and choose `retry`, or `continue` to keep the database |
| It is on another server | Delete it there yourself, and choose `continue` |
| The wizard ended prematurely | Choose **Continue in PowerShell**. The window shows the reason |
| MySQL Server stays: it also contains … | Another program uses MySQL. Remove that program first, or keep MySQL |

## By hand, in an emergency

Use this only if neither the MSI nor `install.ps1` works any more. Create a backup first: [admin.md](admin.md#restore) shows the command. In an elevated PowerShell:

```powershell
# 1. The service and the program
Stop-Service SurrwerkTickets
sc.exe delete SurrwerkTickets
Remove-Item 'C:\Program Files\SurrwerkTickets' -Recurse
Remove-NetFirewallRule -Name SurrwerkTickets

# 2. The database. The names are in config.toml. It asks nothing and cannot be undone.
$mysql = 'C:\Program Files\MySQL\MySQL Server 8.4\bin\mysql.exe'
& $mysql "--defaults-extra-file=C:\ProgramData\SurrwerkTickets\mysql-root.cnf" -e "DROP DATABASE surrwerk; DROP USER 'surrwerk_app'@'127.0.0.1';"

# 3. Configuration and logs. Without mysql-root.cnf, nobody can administer the MySQL server any more: keep that file if MySQL stays.
Remove-Item 'C:\ProgramData\SurrwerkTickets' -Recurse
```

What the installer has created besides that, such as certificates, groups and the service account, is listed in `install-state.json` in the data folder. Look at it before step 3.
An entry in "Installed apps" that no longer works is removed by the
[troubleshooter of Microsoft](https://support.microsoft.com/topic/cca7d1b6-65a9-3d98-426b-e9f927e1eb4d).

## Install again

A new installation finds the data that you kept and asks whether to use it again. If you kept the database but not the configuration, enter the
passwords for Active Directory and email again: the key that decrypts them is gone. To bring back a deleted database, see [Restore](admin.md#restore).
