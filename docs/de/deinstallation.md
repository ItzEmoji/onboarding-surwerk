# Deinstallation

Sie wählen, was entfernt wird. Konten von Mitarbeitenden im Active Directory werden nie gelöscht. Verbindlich ist die
[englische Fassung](../uninstall.md).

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

Vor der Bestätigung ändert sich nichts. Ist die Datenbank gewählt, bestätigen Sie mit ihrem Namen.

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

## Was Ihre Daten schützt

- **Datenbank:** Sie wird nur gelöscht, wenn `config.toml` sie nennt, sie auf diesem Server liegt und sie die Tabellen dieses Programms und
  keine anderen enthält. Ihr Benutzer wird nur gelöscht, wenn er keine Rechte für andere Datenbanken hat.
- **MySQL** bleibt, wenn es eine andere Datenbank enthält. Das wird unmittelbar vor dem Entfernen nochmals geprüft, und das Ergebnis nennt sie.
- **Active Directory:** Eine Gruppe mit Mitgliedern und eine OU mit Objekten bleiben.
- **Dateien:** Nur Ordner dieser Installation sind betroffen. Ein Link darin wird entfernt, aber nicht verfolgt.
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

Mit `-Unattended` und ohne Auswahl bleiben alle Daten, weil niemand bestätigen kann.

## Probleme

| Meldung | Lösung |
|---|---|
| The administrator access to MySQL is missing or no longer works | Das Passwort des MySQL-Benutzers `root` eingeben. Es wird einmal verwendet und nicht gespeichert |
| The database cannot be deleted: the MySQL service does not run | Den Dienst starten und `retry` wählen, oder mit `continue` die Datenbank behalten |
| It is on another server | Die Datenbank dort selbst löschen und `continue` wählen |
| MySQL Server stays: it also contains … | Ein anderes Programm verwendet MySQL. Zuerst dieses entfernen oder MySQL behalten |

## Wieder installieren

Eine neue Installation findet die behaltenen Daten und fragt, ob sie wieder verwendet werden sollen. Wer die Datenbank, aber nicht die Konfiguration behalten hat, gibt die
Passwörter für Active Directory und E-Mail neu ein: Ihr Schlüssel ist weg. Eine gelöschte Datenbank bringt die
[Wiederherstellung](admin.md#wiederherstellung) zurück.
