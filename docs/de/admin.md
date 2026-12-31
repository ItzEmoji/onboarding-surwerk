# Handbuch für die Administration

> Deutsche Fassung. Verbindlich ist die [englische Fassung](../admin.md). Beschriftungen stehen so da, wie sie die deutsche Oberfläche zeigt. Die Bilder zeigen die englische Oberfläche.

Die Installation steht in [installation.md](installation.md).

## Einstellungen

Änderungen gelten sofort, ausser bei der Datenbankverbindung. Jede Änderung steht im **Protokoll**, Passwörter nur als «geändert».

| Bereich | Inhalt |
|---|---|
| Benutzer und Rollen | Lokale und Domänenkonten, Teams, Passwörter lokaler Konten. Der letzte aktive lokale Administrator lässt sich nicht entfernen. |
| Anmeldung | «Domänenkonto» auf der Anmeldeseite, AD-Gruppen und Rollen, Versuche, Dauer der Sitzungen |
| Rollenprofile | AD-Gruppen, Software, Stockwerke, Werkstatt, Ladestation, Hochvolt |
| Abteilungen, Standorte, Kostenstellen, Geräte | Stammdaten und Inventar |
| Profilbilder | Gravatar erlauben, Adresse des Dienstes |
| Prozess | Erinnerungsfrist, Badge-Zeitfenster, Uhrzeiten beim Austritt, Fälligkeiten |
| Feiertage | gelten nicht als Arbeitstage. Jedes Jahr ergänzen. |
| Sprache | Sprache der Installation, siehe [Sprache](#sprache) |
| Active Directory | Verbindung, Ziel-OU, Muster für Anmeldenamen, Simulationsmodus |
| Suche im AD | Benutzer und Gruppen nachschlagen, ändert nichts |
| Benachrichtigungen, Postausgang | SMTP, Vorlagen, Zustand jeder Nachricht |
| API | ein- und ausschalten, auf bestimmte Adressen beschränken, Tokens ohne Ende erlauben |
| API-Tokens | alle Tokens mit Rechten, Einschränkungen, Status und letzter Verwendung. Dienst-Tokens erstellen, ändern, pausieren, erneuern und widerrufen. Persönliche Tokens anderer lassen sich nur pausieren oder widerrufen. Siehe [REST-API und Tokens](api.md). |
| Passwortregeln | Regeln für die Passwörter lokaler Konten. Zeigt die Änderung der [Konfigurationsdatei](konfiguration.md) vor dem Speichern. |
| Datenbank | Verbindung prüfen und ändern, Schemaversion. Zeigt die Änderung der Datei vor dem Speichern. |
| Demo | Beispieldaten laden |

Stammdaten, die ein Vorgang verwendet, werden deaktiviert statt gelöscht. Geänderte Fristen und Feiertage verschieben bereits
laufende Zeitereignisse nicht.

![Einstellungen für das Active Directory](../images/administration.png)

## Sprache

Englisch und Deutsch gehören zum Programm. Weitere Sprachen brauchen keinen Neubau: [Eine Sprache hinzufügen](uebersetzungen.md).

Die Sprache einer Seite ergibt sich in dieser Reihenfolge: Wahl im Profil, Sprache des Browsers, Sprache der Installation. Eine E-Mail hat die
Sprache aus dem Profil der Empfängerin oder des Empfängers, sonst die der Installation. Die Sprache der Installation steht an zwei Orten:

1. **`config.toml`** legt die Sprache der Installation fest. Nach einer Änderung den Dienst neu starten. Ohne Eintrag gilt Englisch.

   ```toml
   [interface]
   language = "de" # en oder de
   ```

2. **Administration → Sprache** wirkt sofort und hat Vorrang. «Sprache der Installation» übergibt die Wahl wieder an `config.toml`.

Meldungen der API, das Änderungsprotokoll und neue Einträge im Verlauf haben immer die Sprache der Installation. Bereits Geschriebenes bleibt, wie es ist.
Selbst angepasste E-Mail-Vorlagen und Stammdaten übersetzt das Programm nicht. Immer englisch sind die Protokolldatei,
die PowerShell-Skripte und die Beschreibung der API.

## Konten

Kontotypen, Passwortregeln, Sitzungen und Notzugang: [Konten und Anmeldung](anmeldung.md).
Single Sign-on: [Microsoft Entra ID](entra-id.md). Konten aus einem Identitätssystem: [SCIM](scim.md).

«(durch Zuordnung)» kennzeichnet in der Benutzerliste Rollen aus einer AD-Gruppe. Ein Domänenkonto im Voraus erfassen, wenn jemand schon
vor der ersten Anmeldung vorgesetzte Person oder Einführungsperson sein soll. Bei dieser Anmeldung wird es mit der
`objectGUID` verbunden.

Beim Aktualisieren werden Konten mit Passwort zu lokalen Konten und alle anderen zu Domänenkonten. Waren nur Domänenkonten
Administratoren, ein lokales mit `--create-admin` anlegen.

## Profilbilder

Alle haben Initialen und können ein Bild hochladen. Das Programm prüft den Inhalt, schneidet ein Quadrat aus und speichert
es neu mit 256 × 256 Pixeln. Standort und andere Daten des Fotos gehen dabei absichtlich verloren. Ein Bild entfernen:
die Person unter **Benutzer und Rollen** öffnen.

**Gravatar** ist zuerst ausgeschaltet (**Profilbilder**). Ist es erlaubt, können Personen es wählen. Dieser Server sendet
dann den SHA-256-Hash ihrer E-Mail-Adresse an den Dienst und speichert das Bild einen Tag lang. Browser rufen den Dienst nie
auf. Der Hash ist nicht anonym: Wer eine Adresse kennt, kann ihn wiedererkennen. Auch ein kompatibler Dienst ist möglich,
zum Beispiel `https://seccdn.libravatar.org/avatar/`. Nach dem Ausschalten verschwinden die Bilder innert zehn Minuten.

## Active Directory

Das Installationsprogramm kann alles einrichten und trägt die Werte selbst ein. Von Hand:

1. OU, Gruppen der Rollenprofile und ein Dienstkonto mit Rechten nur auf dieser OU erstellen.
2. Werte eintragen, bei einem selbst signierten Zertifikat auch die CA-Datei. **Verbindung testen** prüft Anmeldung und Rechte, ohne etwas zu ändern.
3. Simulationsmodus ausschalten.

Das Dienstkonto braucht nur Rechte auf der Ziel-OU und nie Mitgliedschaft in «Domänen-Admins». Das Programm

- ändert nur Objekte in der Ziel-OU, auch wenn das Dienstkonto mehr dürfte,
- löscht nie ein Konto; ein Austritt deaktiviert es und entfernt die Gruppen,
- vergibt nur Gruppen, die ebenfalls in der Ziel-OU liegen.

Vorgänge aus dem Simulationsmodus haben kein echtes Konto. Nach dem Umschalten mit neuen Vorgängen arbeiten.

## Vorgänge

- **Jetzt auslösen** auf der Seite eines Vorgangs beendet eine Wartezeit sofort, z. B. für eine Vorführung.
- **Erneut versuchen** wiederholt einen fehlgeschlagenen Schritt. Es entsteht kein zweites Konto.
- **Vorgang abbrechen** braucht eine Begründung. Änderungen im AD bleiben bestehen; der Verlauf listet auf, was von Hand aufzuräumen ist.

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

**Aktualisieren, reparieren und entfernen:** siehe [installation.md](installation.md#aktualisieren). Rollenprofile einer früheren Version mit
deutschen Gruppennamen wie `GG_Buero` bleiben gültig: Das Programm benennt nie Gruppen um.

## HTTPS

Das Programm bietet HTTPS selbst an. Ohne Zertifikat nimmt es nur Verbindungen vom Server selbst an; bei jeder anderen
Adresse startet es nicht und nennt die Lösung.

- **Vom Installationsprogramm:** ein selbst signiertes Zertifikat für zwei Jahre. Browser warnen, bis `web.pem` auf den Computern ein
  vertrauenswürdiges Stammzertifikat ist, zum Beispiel über eine Gruppenrichtlinie. **Repair** erneuert es, wenn weniger als 30 Tage bleiben.
- **Selbst signiert, von Hand:** `surrwerk-tickets.exe certificate C:\ProgramData\SurrwerkTickets srv01.surrwerk.local` schreibt `web.pem` und `web.key`.
- **Eigene Zertifizierungsstelle:** `tls_cert` und `tls_key` auf PEM-Dateien setzen, die das Dienstkonto lesen darf, und `listen = ":8443"`.

Nach einer Änderung den Dienst neu starten. Ein Zertifikat einer anderen Stelle ersetzt das Installationsprogramm nie; es meldet nur, wenn es abläuft.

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

Auf einem neuen Server zuerst [installieren](installation.md). Dann die Datenbank wiederherstellen und nur `secret_key` aus der alten `config.toml` in die neue
übernehmen, weil die neue Datenbank ein anderes Passwort hat. Zeitereignisse, deren Termin inzwischen vorbei ist, lösen nach dem Start sofort aus.
