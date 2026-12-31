# Installation

Surrwerk Tickets läuft auf einem Windows Server 2025. Das Installationsprogramm richtet dort alles ein: MySQL, Datenbank,
HTTPS-Zertifikat, Windows-Dienst, Firewall-Regel und auf Wunsch die Objekte im Active Directory. Der Rest geschieht im Browser, in
der [Ersteinrichtung](ersteinrichtung.md).

> **Vorher einen Snapshot der VM erstellen.** Es werden Programme installiert, und das Active Directory kann geändert werden. Alles
> wird vorher angezeigt, aber nur ein Snapshot führt vollständig zurück.

## Zwei Wege mit dem Installationsprogramm

Wer jeden Schritt selbst ausführen möchte: siehe [Manuelle Installation](#manuelle-installation). Beide Wege hier verwenden dasselbe `install.ps1` und enden am selben Ort.

| | Skript | MSI |
|---|---|---|
| Start | `install.ps1` vom [neusten Release](https://github.com/ItzEmoji/onboarding-surwerk/releases/latest) herunterladen und ausführen | `SurrwerkTickets-<Version>.msi` herunterladen und doppelklicken |
| Danach | Es lädt und prüft die übrigen Dateien selbst | Auf der letzten Seite «Continue setup» ausgewählt lassen |

Für das Skript PowerShell im Ordner des Downloads öffnen. Diese Zeile erlaubt diese eine Datei und
startet sie. Sie gilt nur für diesen Start und ändert keine Einstellung von Windows, auch wo Skripte ausgeschaltet sind:

```powershell
powershell -ExecutionPolicy RemoteSigned -Command "Unblock-File .\install.ps1; .\install.ps1"
```

Wer stattdessen das `.zip` entpackt hat, doppelklickt darin `install.cmd`. Es macht dasselbe.

Ohne Parameter erscheint ein Menü. Administratorrechte verlangt es selbst. Windows PowerShell 5.1 genügt und ist auf dem Server vorhanden.

### Ist die Datei echt?

MSI und Skript sind nicht signiert, deshalb meldet Windows einen unbekannten Herausgeber. Vor dem Fortfahren die Prüfsumme vergleichen:
Sie muss gleich sein wie in der Zeile dieser Datei in `SHA256SUMS` desselben Releases.

```powershell
(Get-FileHash .\SurrwerkTickets-0.5.0.msi).Hash.ToLower()
```

Ist sie anders, die Datei löschen. Ist sie gleich, **Weitere Informationen → Trotzdem ausführen** wählen. Keine Sicherheitsfunktion
muss ausgeschaltet werden. `install.ps1` prüft jede heruntergeladene Datei ebenso und bricht bei einer Abweichung ab.

## Fragen

Alle Fragen kommen am Anfang, auf Englisch. Enter übernimmt die Antwort in Klammern. Danach erscheinen der Plan und jede Änderung an einer
Konfigurationsdatei. Vor der Bestätigung geschieht nichts.

| Frage | Standard | Name in der Antwortdatei |
|---|---|---|
| MySQL installieren oder abbrechen und selbst installieren? Nur, wenn keines vorhanden ist | `install` | `mysql`: `install`, `existing` |
| Port für MySQL | 3306 oder der nächste freie | `mysqlPort` |
| Passwort des MySQL-Benutzers root. Nur bei einem Server, der schon da war | | `mysqlRootPassword` |
| Wer darf die Weboberfläche öffnen? `local` heisst: nur dieser Server, ohne HTTPS | `network` | `access`: `network`, `local` |
| Port der Weboberfläche | 8443 oder der nächste freie | `port` |
| Name, unter dem sie geöffnet wird | voller Name des Servers | `name` |
| Mit Active Directory verbinden? Nur auf einem Computer in einer Domäne | `simulation` | `directory`: `yes`, `simulation`, `later` |
| OU, Gruppen und Dienstkonto erstellen? | `yes` | `createDirectoryObjects`: `yes`, `no` |
| Name der OU, direkt unter der Domäne | `Surrwerk` | `ouName` |
| Anmeldename des Dienstkontos | `svc-surrwerk` | `serviceAccount` |
| Passwort des Dienstkontos. Nur, wenn es das Konto schon gab. Es wird sofort geprüft | Leer: Das Konto erhält ein neues zufälliges Passwort. Andere Programme, die es verwenden, brauchen es dann auch | `servicePassword`, auch `""` |

Domäne, Domänencontroller und Base DN findet das Installationsprogramm selbst heraus, Passwörter erzeugt es zufällig.

Ein vorhandener MySQL-Server auf diesem Computer wird so verwendet, wie er ist: Es kommen nur eine Datenbank und ein Benutzer dazu.
MySQL auf einem anderen Computer unterstützt das Installationsprogramm nicht; es lässt sich von Hand in [`config.toml`](konfiguration.md) eintragen.

## Parameter

| Parameter | Wirkung |
|---|---|
| `-Action Install`, `Repair`, `Update`, `Uninstall`, `Status` | überspringt das Menü |
| `-Version 0.5.0` | diese Version statt der neusten |
| `-WhatIf` | zeigt Plan und Unterschiede, ändert nichts |
| `-Offline <Ordner>` | nimmt alle Dateien aus diesem Ordner statt aus dem Internet |
| `-Unattended` | fragt nichts und nimmt die Standardantworten |
| `-AnswerFile <Datei>` | nimmt die Antworten aus dieser Datei. Fragen ohne Antwort werden weiterhin gestellt, ausser mit `-Unattended` |

Der Exitcode ist 0 bei Erfolg, 1 bei einem Fehler und 2, wenn `Status` etwas zu reparieren gefunden hat.

### Ohne Fragen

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

Enthält die Datei ein Passwort, sollten nur Administratoren sie lesen können. Danach löschen.

### Ohne Internet

Diese Dateien auf einem anderen Computer in einen Ordner legen. Die ersten vier gehören zum Release, die Adressen der letzten zwei
stehen in [`dependencies.json`](../../installer/dependencies.json):

- `install.ps1`, `SHA256SUMS`, `SurrwerkTickets-<Version>.msi`, `surrwerk-tickets_v<Version>_windows_amd64.zip`
- das MSI von MySQL Server und `VC_redist.x64.exe` von Microsoft, mit den dort genannten Dateinamen

```powershell
.\install.ps1 -Action Install -Offline D:\Files
```

Fehlt eine Datei, nennt das Installationsprogramm sie und ihre Adresse.

## Was wo entsteht

| Was | Wo |
|---|---|
| Programm, Skripte, `install.ps1` | `C:\Program Files\SurrwerkTickets` |
| Dienst `SurrwerkTickets` | eigenes Konto `NT SERVICE\SurrwerkTickets`, keine Administratorrechte, automatischer Start |
| Konfiguration und ihre Sicherungen | `C:\ProgramData\SurrwerkTickets\config.toml` |
| Zertifikat für HTTPS | `web.pem` und `web.key` im selben Ordner; auf diesem Server vertrauenswürdig |
| Protokolle von Programm und Installation | `surrwerk.log` und `logs\` im selben Ordner, ohne Geheimnisse |
| Passwort des MySQL-Benutzers root | `mysql-root.cnf` im selben Ordner, nur für Administratoren, nicht für den Dienst |
| Liste, was erstellt wurde | `install-state.json` im selben Ordner |
| MySQL 8.4 und sein Dienst `MySQL84` | `C:\Program Files\MySQL`, Daten in `C:\ProgramData\MySQL\MySQL Server 8.4`. Nur auf diesem Server erreichbar |
| Datenbank `surrwerk`, Benutzer `surrwerk_app` | Der Benutzer darf nur diese Datenbank verwenden |
| Firewall-Regel | Port der Weboberfläche, nur im Domänennetzwerk |
| Active Directory, falls gewählt | OU, sechs Gruppen, Dienstkonto mit Rechten nur auf dieser OU, LDAPS-Zertifikat, falls keines da ist |

Nur Administratoren und der Dienst dürfen `C:\ProgramData\SurrwerkTickets` öffnen.

**Danach von Hand:**

- Eine Kopie von `config.toml` ausserhalb des Servers sicher aufbewahren. Der Schlüssel darin entschlüsselt die gespeicherten Passwörter.
- Andere Computer warnen vor dem Zertifikat, bis `web.pem` dort ein vertrauenswürdiges Stammzertifikat ist, zum Beispiel über eine Gruppenrichtlinie.
  Auch ein Zertifikat der eigenen Zertifizierungsstelle ist möglich, siehe [admin.md](admin.md#https).

## Prüfen und reparieren

```powershell
& 'C:\Program Files\SurrwerkTickets\install.ps1' -Action Status
& 'C:\Program Files\SurrwerkTickets\install.ps1' -Action Repair
```

Der Startmenü-Eintrag **Surrwerk Tickets setup and repair** öffnet dasselbe Menü. Status prüft nur. Repair zeigt dieselbe Tabelle und
schlägt dann Korrekturen vor:

- fehlende oder beschädigte Programmdateien, Einstellungen des Dienstes, Ordnerrechte, Firewall-Regel
- gestoppte Dienste, ein fehlender Dienst von MySQL, eine veraltete Datenbank
- ein Zertifikat, das in weniger als 30 Tagen abläuft
- fehlende Werte in `config.toml`

Es löscht nie Daten und setzt nie eine funktionierende Einstellung zurück. Eine beschädigte `config.toml` meldet es mit der Zeile, rät aber
nicht: eine der Sicherungen daneben zurückkopieren. Bei beschädigten Programmdateien das `install.ps1` des Releases starten, weil es
sie mitbringt.

## Aktualisieren

```powershell
& 'C:\Program Files\SurrwerkTickets\install.ps1' -Action Update
```

Es holt den neusten Release, sichert die Datenbank nach `C:\ProgramData\SurrwerkTickets\backups`, installiert die neue Version und wartet,
bis sie antwortet. Die Tabellen passt das Programm beim Start an. Konfiguration und Daten bleiben. Auch das neue MSI allein aktualisiert
das Programm, aber **ohne Sicherung**.

Eine ältere Version wird abgelehnt, weil sie die neueren Tabellen nicht kennt. Zurück geht es mit dem Snapshot, oder indem man das Programm
deinstalliert, die [Sicherung](admin.md#wiederherstellung) einspielt und die ältere Version installiert.

**Von einer manuellen Installation**, auch mit Version 0.4.0 oder älter: Datenbank sichern, `Uninstall-TicketService.ps1` aus dem
Archiv ausführen und dann wie oben installieren. MySQL, Datenbank und `config.toml` werden gefunden und bleiben.

## Deinstallieren

```powershell
& 'C:\Program Files\SurrwerkTickets\install.ps1' -Action Uninstall
```

| Auswahl | Entfernt | Name in der Antwortdatei |
|---|---|---|
| `program` (Standard) | Programm, Dienst, Firewall-Regel. Alle Daten bleiben | `remove` |
| `selection` | fragt für jeden Teil | `remove`, dann `removeProgram`, `removeData`, `removeMySql` |
| `everything` | auch Datenbank, Konfiguration, Bilder, Protokolle und MySQL | `remove` |

- Bevor Daten gelöscht werden, bietet es eine Sicherung in `C:\ProgramData\SurrwerkTickets-backup` an (`backup`), und der Name der Datenbank muss eingetippt werden (`confirmDatabase`).
- Entfernt wird nur, was das Installationsprogramm erstellt hat. Ein MySQL-Server oder Zertifikat, das schon da war, wird nie angefasst, und MySQL
  bleibt, wenn es andere Datenbanken enthält.
- Zum Active Directory gibt es immer eine eigene Frage (`removeDirectory`, Standard `no`). Konten von Mitarbeitenden werden **nie** gelöscht.
  Gruppen mit Mitgliedern und eine OU mit Objekten bleiben.
- Am Schluss zeigt eine Liste, was entfernt wurde und was noch da ist.

**Windows-Einstellungen → Installierte Apps** entfernt Programm und Dienst und behält alles andere. Um den Rest später zu entfernen, `install.ps1` aus einem
Release erneut starten.

## Manuelle Installation

Statt mit dem Installationsprogramm lässt sich jeder Schritt mit kleinen Skripten selbst ausführen. Nötig ist PowerShell 7.0 oder neuer, und
[MySQL 8.4 LTS](https://dev.mysql.com/downloads/mysql/8.4.html) muss vorher selbst installiert werden; in dessen `my.ini` `bind-address=127.0.0.1` setzen.

`surrwerk-tickets_v<Version>_windows_amd64.zip` des Releases herunterladen, [die Prüfsumme vergleichen](#ist-die-datei-echt), entpacken und PowerShell 7
als Administrator im entpackten Ordner öffnen. `Get-Help <Skript> -Full` beschreibt jedes Skript, `-WhatIf` zeigt seine Änderungen.

```powershell
Set-ExecutionPolicy RemoteSigned -Scope Process   # nur für dieses Fenster
Get-ChildItem -Recurse *.ps1 | Unblock-File

# 1. Prüfen, was fehlt. Ändert nichts.
./powershell/setup/Test-Prerequisites.ps1 | Format-Table -Wrap

# 2. Datenbank, Benutzer und config.toml mit zufälligen Passwörtern
./powershell/setup/Initialize-Database.ps1

# 3. HTTPS: Zertifikat, Schlüssel und Einträge in config.toml
./powershell/setup/New-WebCertificate.ps1

# 4. Dienst, Rechte und Firewall-Regel
./powershell/setup/Install-TicketService.ps1
```

Danach `https://<server>:8443/setup` in einem Browser auf dem Server öffnen. Der Code für die [Ersteinrichtung](ersteinrichtung.md) steht in
`C:\ProgramData\SurrwerkTickets\setup-code.txt`.

**Active Directory** (freiwillig, auf dem Domänencontroller): Die ausgegebenen Werte in der Einrichtung oder in der Administration eintragen.

```powershell
./powershell/setup/Initialize-LdapsCertificate.ps1   # nur, falls LDAPS noch fehlt
./powershell/setup/Initialize-LabDirectory.ps1       # OU, Gruppen und Dienstkonto mit Rechten nur auf dieser OU
```

| Später | Befehl |
|---|---|
| Aktualisieren | Datenbank sichern, dann `Install-TicketService.ps1 -Source <neue surrwerk-tickets.exe>` |
| Neues Zertifikat | `New-WebCertificate.ps1 -Force` |
| Deinstallieren | `Uninstall-TicketService.ps1`. Datenbank, Konfiguration und Active Directory bleiben |

Bei einem Weg bleiben: Repair, Update und Uninstall des Installationsprogramms sind für Installationen gedacht, die es selbst erstellt hat. Den Wechsel
beschreibt [Aktualisieren](#aktualisieren).

## Wenn etwas schiefgeht

Nach einem fehlgeschlagenen Schritt nennt das Installationsprogramm die Ursache. Was mit «done» markiert ist, ist vollständig und bleibt.
Ursache beheben und erneut starten: Es fährt beim fehlgeschlagenen Schritt fort. Einzelheiten stehen in `C:\ProgramData\SurrwerkTickets\logs`.

| Problem | Lösung |
|---|---|
| «… nicht digital signiert» oder «Ausführung von Skripts ist deaktiviert» | Die Zeile oben auf dieser Seite verwenden oder `install.cmd` aus dem Archiv |
| Dieselbe Meldung trotzdem | Eine Gruppenrichtlinie entscheidet (`Get-ExecutionPolicy -List`, `MachinePolicy` oder `UserPolicy`). Die zuständige Person fragen, oder das MSI verwenden und den Rest von Hand einrichten |
| «… was changed or is damaged» | Das Archiv neu entpacken. Eine Datei ist nicht die ausgelieferte |
| «The password of … is missing or wrong» | Nochmals eingeben, oder mit Enter dem Konto ein neues geben |
| «The checksum … is wrong» | Erneut herunterladen. Bleibt sie falsch, die Datei nicht verwenden und ein Issue eröffnen |
| «This release has no installer» | Der Release ist älter als das Installationsprogramm. Einen neueren wählen |
| «Port … used by …» | Einen anderen Port wählen oder das genannte Programm stoppen |
| «data of an earlier MySQL server is there» | Den genannten Ordner verschieben oder jenen Server wieder installieren. Er wird nie gelöscht |
| MySQL startet nicht | `C:\ProgramData\MySQL\MySQL Server 8.4\Data\mysql.err` lesen |
| Seite öffnet sich auf dem Server nicht | `Get-Service SurrwerkTickets`, dann `surrwerk.log` und Ereignisanzeige → Anwendung |
| Seite öffnet sich auf einem anderen Computer nicht | Die Firewall-Regel gilt nur im Domänennetzwerk. Das Netzwerkprofil zeigt `Get-NetConnectionProfile` |
| «/setup» wird abgelehnt | Die Einrichtung öffnet sich nur auf dem Server selbst. Der Code steht in `C:\ProgramData\SurrwerkTickets\setup-code.txt` |
| LDAPS schlägt fehl | Der Servername muss im Zertifikat stehen, und die CA-Datei muss es ausgestellt haben |
