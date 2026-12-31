# Deinstallation

Sie wählen, was entfernt wird. Konten von Mitarbeitenden im Active Directory werden nie gelöscht. Verbindlich ist die
[englische Fassung](../uninstall.md).

Starten Sie auf einem dieser Wege. Alle öffnen dieselben Seiten, und diese sind auf Englisch:

- Windows-Einstellungen → **Apps → Installierte Apps** → Surrwerk Tickets → **Deinstallieren**, oder die klassischen «Programme und Features»
- Startmenü → **Uninstall Surrwerk Tickets**
- Doppelklick auf das MSI der installierten Version → **Remove**

| Seite | Was sie tut |
|---|---|
| 1. What should be removed? | Die Teile aus der Tabelle unten. **Keep my data** schaltet Datenbank, Konfiguration, Sprachdateien, Protokolle, MySQL und frühere Sicherungen aus. **Remove everything** wählt die ganze Liste. Darunter die Sicherung der Datenbank und ihr Ordner |
| Access to MySQL | Erscheint nur, wenn das Installationsprogramm das Passwort des MySQL-Benutzers `root` nicht kennt. Es wird einmal verwendet und weder gespeichert noch protokolliert |
| 2. Is this right? | Was entfernt wird und was bleibt. Mit der Datenbank geht **Uninstall** erst, wenn **Delete the database permanently** angekreuzt ist |
| 3. Fortschritt | Jeder Schritt mit Namen. Abbrechen geht nicht mehr |
| 4. Ergebnis | Was entfernt wurde, was noch wo liegt, und der Pfad der Sicherung |

Bis Sie auf Seite 2 **Uninstall** drücken, ändert sich nichts. Ist die Datenbank danach nicht erreichbar, bietet eine Meldung **Retry** (nochmals versuchen), **Ignore**
(Datenbank behalten und fortfahren) und **Cancel** (das Programm bleibt) an.

Dasselbe geht als Text in PowerShell:

```powershell
& 'C:\Program Files\SurrwerkTickets\install.ps1' -Action Uninstall
```

Das Skript zeigt eine Liste. Eine Nummer schaltet einen Teil ein oder aus, `k` behält alle Daten, `a` wählt alles, Enter fährt fort.

| Teil | Zu Beginn gewählt | Erscheint, wenn |
|---|---|---|
| Programm und Windows-Dienst | ja, immer | immer |
| Firewallregel | ja | das Installationsprogramm sie erstellt hat |
| **Datenbank und ihr Benutzer**, mit allen Vorgängen, Konten und Profilbildern | **ja** | immer |
| Konfigurationsdateien, mit dem Schlüssel für die gespeicherten Passwörter | ja | immer |
| Eigene Sprachdateien | ja | es welche gibt |
| Protokolldateien | ja | immer |
| MySQL Server und sein Datenordner | nein | das Installationsprogramm ihn installiert hat |
| Sicherungen der Konfiguration, und der Datenbank vor Updates | nein | es welche gibt |
| Zertifikate | nein | das Installationsprogramm sie erstellt hat |
| Dienstkonto, Gruppen und OU im Active Directory | nein | das Installationsprogramm sie erstellt hat |

Auch in PowerShell ändert sich vor der Bestätigung nichts. Ist die Datenbank gewählt, geben Sie ihren Namen ein.

## Was in welcher Reihenfolge geschieht

1. Der Dienst stoppt.
2. Die Datenbank wird in `C:\ProgramData\SurrwerkTickets-backup` oder einem Ordner Ihrer Wahl gesichert, und die Datei wird geprüft. Misslingt das, wird
   nichts gelöscht, und der Dienst startet wieder. Daneben liegt eine Kopie von `config.toml`, weil deren Schlüssel die gespeicherten Passwörter entschlüsselt.
   **Beide Dateien enthalten Personendaten und Geheimnisse.** Nur Administratoren können sie lesen. Löschen Sie sie, wenn Sie sie nicht mehr brauchen.
3. Die Datenbank und ihr Benutzer werden gelöscht. Das Skript prüft, ob beide weg sind.
4. MySQL, falls gewählt.
5. Active Directory, Zertifikate, Firewallregel, Dateien und das Programm.

Ab Schritt 4 hält ein Fehler die übrigen Schritte nicht auf. Das Ergebnis nennt ihn. Beheben Sie die Ursache und starten Sie die Deinstallation
nochmals: Sie macht mit dem Rest weiter.

## Wann PowerShell weitermacht

Manches geht im MSI nicht. Die letzte Seite bietet dann an, in PowerShell weiterzumachen. Windows fragt nochmals nach Administratorrechten, und ein sichtbares
Fenster übernimmt Ihre Auswahl, zeigt jeden Schritt und bleibt offen, bis Sie Enter drücken.

- **MySQL Server:** Windows kann nicht zwei MSI gleichzeitig ausführen. MySQL wird deshalb entfernt, wenn unseres fertig ist. Seine Datenbank ist dann schon weg.
- **Ein Schritt ist misslungen:** Das Fenster versucht ihn nochmals. Ist die ganze Deinstallation misslungen, ist das Programm noch da, und das Fenster beginnt von vorne.

Die Skripte dafür liegen in einem Ordner in `C:\Windows\Temp`, den nur Administratoren ändern können. Er entfernt sich am Schluss selbst. Wer nicht weitermacht,
startet später `install.ps1` von der [Release-Seite](https://github.com/ItzEmoji/onboarding-surwerk/releases) und wählt Uninstall.

## Was Ihre Daten schützt

- **Datenbank:** Sie wird nur gelöscht, wenn `config.toml` sie nennt, sie auf diesem Server liegt und sie die Tabellen dieses Programms und
  keine anderen enthält. Ihr Benutzer wird nur gelöscht, wenn er keine Rechte für andere Datenbanken hat.
- **MySQL** bleibt, wenn es eine andere Datenbank enthält. Das wird unmittelbar vor dem Entfernen nochmals geprüft, und das Ergebnis nennt sie.
- **Active Directory:** Eine Gruppe mit Mitgliedern und eine OU mit Objekten bleiben.
- **Dateien:** Nur Ordner dieser Installation sind betroffen. Ein Link darin wird entfernt, aber nicht verfolgt.
- **Aktualisierungen** entfernen intern die alte Version, aber nie Daten.
- **Was vorher da war**, bleibt: ein MySQL-Server, ein Zertifikat, eine Gruppe.

## Ohne Fragen

```powershell
.\install.ps1 -Action Uninstall -KeepData
.\install.ps1 -Action Uninstall -Remove Database,Configuration,Logs -BackupPath D:\Backup -ConfirmDatabaseName surrwerk
.\install.ps1 -Action Uninstall -RemoveAll -ConfirmDatabaseName surrwerk -WhatIf
```

| Parameter | Wirkung |
|---|---|
| `-KeepData` | entfernt nur Programm, Dienst und Firewallregel |
| `-Remove <Liste>` | entfernt zusätzlich diese Teile: `Database`, `Configuration`, `Files`, `Logs`, `MySql`, `Backups`, `Certificates`, `Directory`. `Files` sind die eigenen Sprachdateien |
| `-RemoveAll` | entfernt alles aus der Tabelle |
| `-ConfirmDatabaseName <Name>` | muss genau der Name der Datenbank sein. Sonst wird nichts entfernt |
| `-BackupPath <Ordner>` | Ordner für die Sicherung. Er darf nicht in einem Ordner liegen, der entfernt wird |
| `-SkipBackup` | löscht die Datenbank ohne Sicherung |
| `-WhatIf` | zeigt nur, was geschehen würde |

Mit `-Unattended` und ohne Auswahl bleiben alle Daten, weil niemand bestätigen kann. `KeepFirewall` in der Liste behält die Firewallregel.

Das MSI allein, ohne Seiten, entfernt nur Programm, Dienst und Firewallregel. Eigenschaften erlauben mehr:

```text
msiexec /x {ProductCode} /qn REMOVE_DATABASE=1 REMOVE_CONFIG=1 BACKUP_PATH="D:\Backup"
```

| Eigenschaft | Wirkung mit `1` |
|---|---|
| `REMOVE_DATABASE`, `REMOVE_CONFIG`, `REMOVE_FILES`, `REMOVE_LOGS`, `REMOVE_BACKUPS`, `REMOVE_CERTIFICATES`, `REMOVE_DIRECTORY` | entfernt diesen Teil. Bei der Datenbank ist die Eigenschaft die Bestätigung, deshalb wird kein Name verlangt |
| `REMOVE_MYSQL` | geht nur bei MySQL aus dem ZIP-Archiv. MySQL mit eigenem MSI bleibt; dafür ist `install.ps1` da |
| `SKIP_BACKUP` | löscht die Datenbank ohne Sicherung |
| `BACKUP_PATH=<Ordner>` | Ordner für die Sicherung |

Der Produktcode steht in der Registry unter `HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\SurrwerkTickets`, Wert `QuietUninstallString`. Kann die
Datenbank nicht gelöscht werden, endet `msiexec` mit 1603, und nichts wurde geändert.

## Probleme

| Meldung | Lösung |
|---|---|
| The administrator access to MySQL is missing or no longer works | Das Passwort des MySQL-Benutzers `root` eingeben. Es wird einmal verwendet und nicht gespeichert |
| The database cannot be deleted: the MySQL service does not run | Den Dienst starten und `retry` wählen, oder mit `continue` die Datenbank behalten |
| It is on another server | Die Datenbank dort selbst löschen und `continue` wählen |
| The wizard ended prematurely | **Continue in PowerShell** wählen. Das Fenster zeigt den Grund |
| MySQL Server stays: it also contains … | Ein anderes Programm verwendet MySQL. Zuerst dieses entfernen oder MySQL behalten |

## Von Hand, im Notfall

Nur, wenn weder das MSI noch `install.ps1` mehr funktionieren. Zuerst eine Sicherung erstellen: [admin.md](admin.md#wiederherstellung) zeigt den Befehl. In einer PowerShell als Administrator:

```powershell
# 1. Dienst und Programm
Stop-Service SurrwerkTickets
sc.exe delete SurrwerkTickets
Remove-Item 'C:\Program Files\SurrwerkTickets' -Recurse
Remove-NetFirewallRule -Name SurrwerkTickets

# 2. Datenbank. Die Namen stehen in config.toml. Es fragt nicht nach und lässt sich nicht rückgängig machen.
$mysql = 'C:\Program Files\MySQL\MySQL Server 8.4\bin\mysql.exe'
& $mysql "--defaults-extra-file=C:\ProgramData\SurrwerkTickets\mysql-root.cnf" -e "DROP DATABASE surrwerk; DROP USER 'surrwerk_app'@'127.0.0.1';"

# 3. Konfiguration und Protokolle. Ohne mysql-root.cnf kann niemand mehr den MySQL-Server verwalten: Die Datei behalten, wenn MySQL bleibt.
Remove-Item 'C:\ProgramData\SurrwerkTickets' -Recurse
```

Was das Installationsprogramm sonst noch erstellt hat, etwa Zertifikate, Gruppen und das Dienstkonto, steht in `install-state.json` im Datenordner. Vor Schritt 3 ansehen.
Einen Eintrag in «Installierte Apps», der nicht mehr funktioniert, entfernt die
[Problembehandlung von Microsoft](https://support.microsoft.com/topic/cca7d1b6-65a9-3d98-426b-e9f927e1eb4d).

## Wieder installieren

Eine neue Installation findet die behaltenen Daten und fragt, ob sie wieder verwendet werden sollen. Wer die Datenbank, aber nicht die Konfiguration behalten hat, gibt die
Passwörter für Active Directory und E-Mail neu ein: Ihr Schlüssel ist weg. Eine gelöschte Datenbank bringt die
[Wiederherstellung](admin.md#wiederherstellung) zurück.
