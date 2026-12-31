# Uninstall

You choose what is removed. Accounts of employees in Active Directory are never deleted.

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

Nothing changes before you confirm. If the database is selected, you type its name to confirm.

## What happens, in this order

1. The service stops.
2. The database is saved in `C:\ProgramData\SurrwerkTickets-backup` or a folder that you choose. The file is checked. If this fails,
   nothing is deleted and the service starts again. Beside it is a copy of `config.toml`, because its key decrypts the stored passwords. **Both files contain
   personal data and secrets.** Only administrators can read them. Delete them when you no longer need them.
3. The database and its user are deleted, and the script checks that both are gone.
4. MySQL, if selected.
5. Active Directory, certificates, firewall rule, files and the program.

From step 4 on, a failed step does not stop the others. The result names it. Correct the cause and start the uninstall again: it continues with what is left.

## What protects your data

- **Database:** it is deleted only if `config.toml` names it, it is on this server, and it contains the tables of this program and no
  others. Its user is deleted only if it has no rights for other databases.
- **MySQL** stays if it contains another database. This is checked again directly before removing it, and the result names the database.
- **Active Directory:** a group with members and an OU with objects stay.
- **Files:** only folders of this installation are touched. A link in them is removed, but not followed.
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

With `-Unattended` and no selection, all data stays, because nobody can confirm.

## Problems

| Message | Solution |
|---|---|
| The administrator access to MySQL is missing or no longer works | Enter the password of the MySQL user `root`. It is used once and not stored |
| The database cannot be deleted: the MySQL service does not run | Start the service and choose `retry`, or `continue` to keep the database |
| It is on another server | Delete it there yourself, and choose `continue` |
| MySQL Server stays: it also contains … | Another program uses MySQL. Remove that program first, or keep MySQL |

## Install again

A new installation finds the data that you kept and asks whether to use it again. If you kept the database but not the configuration, enter the
passwords for Active Directory and email again: the key that decrypts them is gone. To bring back a deleted database, see [Restore](admin.md#restore).
