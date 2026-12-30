# Handbuch für die Administration

> Deutsche Fassung. Verbindlich ist die [englische Fassung](../admin.md). Die Oberfläche ist englisch, darum stehen Beschriftungen hier englisch.

Die Installation steht im [README](README.md#installation-auf-windows-server-2025).

## Einstellungen

Änderungen gelten sofort, ausser bei der Datenbankverbindung. Jede Änderung steht im **Log**, Passwörter nur als «changed».

| Bereich | Inhalt |
|---|---|
| Users and roles (Benutzer und Rollen) | Lokale und Domänenkonten, Teams, Passwörter lokaler Konten. Der letzte aktive lokale Administrator lässt sich nicht entfernen. |
| Sign-in through AD (Anmeldung über AD) | «Domain account» auf der Anmeldeseite anbieten, Zuordnung von AD-Gruppen zu Rollen |
| Role profiles (Rollenprofile) | AD-Gruppen, Software, Stockwerke, Werkstatt, Ladestation, Hochvolt |
| Departments, Locations, Cost centres, Devices (Abteilungen, Standorte, Kostenstellen, Geräte) | Stammdaten und Inventar |
| Process (Prozess) | Erinnerungsfrist, Badge-Zeitfenster, Uhrzeiten beim Austritt, Fälligkeiten |
| Public holidays (Feiertage) | gelten nicht als Arbeitstage. Jedes Jahr ergänzen. |
| Active Directory | Verbindung, Ziel-OU, Muster für Anmeldenamen, Simulationsmodus |
| Search in AD (Suche im AD) | Benutzer und Gruppen nachschlagen, ändert nichts |
| Notifications, Outbox (Benachrichtigungen, Postausgang) | SMTP, Vorlagen, Zustand jeder Nachricht |
| API | ein- und ausschalten, erlaubte Adressen |
| Database (Datenbank) | Verbindung prüfen und ändern, Schema-Version |
| Demo | Beispieldaten laden |

Stammdaten, die ein Vorgang verwendet, werden deaktiviert statt gelöscht. Geänderte Fristen und Feiertage verschieben bereits
laufende Zeitereignisse nicht.

![Einstellungen für das Active Directory](../images/administration.png)

## Konten

| | Lokales Konto | Domänenkonto |
|---|---|---|
| Passwort | hier geprüft und gespeichert (bcrypt) | vom Active Directory geprüft, nie hier gespeichert |
| Name, E-Mail, Abteilung | hier bearbeitet | bei jeder Anmeldung aus dem Active Directory |
| Rollen | hier vergeben | aus zugeordneten AD-Gruppen, zusätzlich hier vergeben |
| Entstehung | hier | automatisch bei der ersten Anmeldung mit zugeordneter Gruppe, oder hier im Voraus |

Beide Typen dürfen denselben Benutzernamen haben. «(by mapping)» kennzeichnet in der Liste Rollen aus einer AD-Gruppe. Ein
Domänenkonto im Voraus erfassen, wenn jemand schon vor der ersten Anmeldung vorgesetzte Person oder Einführungsperson sein soll.

Beim Aktualisieren werden Konten mit Passwort zu lokalen Konten und alle anderen zu Domänenkonten. Waren nur Domänenkonten
Administratoren, ein lokales anlegen: `surrwerk-tickets.exe --create-admin <Name>`.

## Active Directory

1. `Initialize-LabDirectory.ps1` richtet OU, Gruppen und Dienstkonto ein und zeigt die Werte für die Einstellungen.
2. Werte eintragen, bei einem selbst signierten Zertifikat auch die CA-Datei. **Test connection** prüft Anmeldung und Rechte, ohne etwas zu ändern.
3. Simulationsmodus ausschalten.

Das Dienstkonto braucht nur Rechte auf der Ziel-OU und nie Mitgliedschaft in «Domänen-Admins». Das Programm

- ändert nur Objekte in der Ziel-OU, auch wenn das Dienstkonto mehr dürfte,
- löscht nie ein Konto; ein Austritt deaktiviert es und entfernt die Gruppen,
- vergibt nur Gruppen, die ebenfalls in der Ziel-OU liegen.

Vorgänge aus dem Simulationsmodus haben kein echtes Konto. Nach dem Umschalten mit neuen Vorgängen arbeiten.

## Vorgänge

- **Trigger now** auf der Seite eines Vorgangs beendet eine Wartezeit sofort, z. B. für eine Vorführung.
- **Try again** wiederholt einen fehlgeschlagenen Schritt. Es entsteht kein zweites Konto.
- **Cancel case** braucht eine Begründung. Änderungen im AD bleiben bestehen; der Verlauf listet auf, was von Hand aufzuräumen ist.

## Dienst

```powershell
Get-Service SurrwerkTickets
Restart-Service SurrwerkTickets
Get-Content C:\ProgramData\SurrwerkTickets\surrwerk.log -Tail 50 -Wait
```

Der Dienst läuft unter dem eigenen Konto `NT SERVICE\SurrwerkTickets` ohne Administratorrechte und startet nach einem Fehler
neu. Offene Vorgänge und Wartezeiten stehen in der Datenbank und laufen nach einem Neustart weiter. Startfehler stehen in der
Ereignisanzeige unter «Anwendung». Die Protokolldatei wächst; bei gestopptem Dienst darf sie gelöscht werden. IBANs und
Passwörter stehen nie darin.

**Aktualisieren:** Datenbank sichern, dann `Install-TicketService.ps1 -Source <neue surrwerk-tickets.exe>`. Tabellen passt das
Programm beim Start an. Die vorherige Version bleibt als `surrwerk-tickets.alt.exe` liegen.

**Entfernen:** `Uninstall-TicketService.ps1`. Datenbank und Konfiguration bleiben erhalten.

**HTTPS:** In `config.toml` `tls_cert` und `tls_key` auf PEM-Dateien setzen, die das Dienstkonto lesen darf, und den Dienst neu starten.

## Sicherung

Zusammen gehören: die **Datenbank** und **`config.toml`**. Ohne `secret_key` aus dieser Datei lassen sich gespeicherte
Passwörter (AD, SMTP, noch nicht angezeigte Initialpasswörter) nicht entschlüsseln. Beide enthalten Personendaten oder
Geheimnisse: Die Kopien nur für Administratoren lesbar ablegen, getrennt voneinander.

```powershell
$mysql = "$env:ProgramFiles\MySQL\MySQL Server 8.4\bin"
& "$mysql\mysqldump.exe" --host=127.0.0.1 --user=root -p --single-transaction --no-tablespaces `
    --result-file=D:/Sicherung/surrwerk.sql surrwerk
Copy-Item C:\ProgramData\SurrwerkTickets\config.toml E:\Schluessel\
```

`--result-file` ist wichtig: Eine Umleitung mit `>` kann in PowerShell die Umlaute beschädigen.

## Wiederherstellung

Die Sicherung ersetzt die Tabellen in der Zieldatenbank. Vorher den aktuellen Stand sichern.

```powershell
Stop-Service SurrwerkTickets
& "$mysql\mysql.exe" --host=127.0.0.1 --user=root -p surrwerk -e "source D:/Sicherung/surrwerk.sql"
Copy-Item E:\Schluessel\config.toml C:\ProgramData\SurrwerkTickets\
Start-Service SurrwerkTickets
```

Auf einem neuen Server zuerst `config.toml` zurückkopieren und dann `Initialize-Database.ps1` ausführen: Das Skript übernimmt
das Passwort aus der Datei. Zeitereignisse, deren Termin inzwischen vorbei ist, lösen nach dem Start sofort aus.
