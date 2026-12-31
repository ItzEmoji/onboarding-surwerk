# Surrwerk Tickets

[Source code](https://github.com/itzemoji/onboarding-surwerk) · Built by [itzemoji](https://github.com/itzemoji) · [GNU General Public License v3.0](../../LICENSE.md)

> Deutsche Fassung. Verbindlich ist die [englische Fassung](../../README.md). Beschriftungen stehen so da, wie sie die deutsche Oberfläche zeigt.

Ticketsystem für den Ein- und Austrittsprozess der fiktiven Surrwerk AG. Es setzt das BPMN-Modell der Firma um: Jede
Aufgabe wird zum richtigen Zeitpunkt ein Ticket für das zuständige Team, Konten und Rechte entstehen automatisch im
Active Directory, und jeder Austritt endet mit einem Nachweis.

> Schulprojekt für das Modul M431, **nicht für den produktiven Einsatz bestimmt**.

![Ein laufender Eintritt, helle Darstellung](../images/case.png)

![Derselbe Eintritt, dunkle Darstellung](../images/case-dark.png)

| Hell | Dunkel |
|---|---|
| ![Ticketliste, hell](../images/my-tickets.png) | ![Ticketliste, dunkel](../images/my-tickets-dark.png) |

## Installation

Auf einem Windows Server 2025. **Vorher einen Snapshot der VM erstellen.** Alles andere, etwa MySQL und das Zertifikat, wird installiert.

**Mit dem Skript**

1. `install.ps1` vom [neusten Release](https://github.com/ItzEmoji/onboarding-surwerk/releases/latest) herunterladen.
2. PowerShell in diesem Ordner öffnen und `powershell -ExecutionPolicy RemoteSigned -Command "Unblock-File .\install.ps1; .\install.ps1"` ausführen.
3. **Install** wählen und die Fragen beantworten. Enter übernimmt den Vorschlag.
4. Den Plan lesen und bestätigen.
5. Der Browser öffnet sich. Der [Ersteinrichtung](ersteinrichtung.md) folgen.

**Mit dem MSI**

1. `SurrwerkTickets-<Version>.msi` vom [neusten Release](https://github.com/ItzEmoji/onboarding-surwerk/releases/latest) herunterladen und [die Prüfsumme vergleichen](installation.md#ist-die-datei-echt).
2. Doppelklicken und den Seiten folgen. Am Ende **Continue setup** ausgewählt lassen.
3. Oben bei Schritt 3 weiterfahren.

**Von Hand:** Das Archiv enthält ein Skript für jeden Schritt, siehe [Manuelle Installation](installation.md#manuelle-installation).

Das Installationsprogramm prüft, repariert, aktualisiert und deinstalliert. [installation.md](installation.md) beschreibt jede Frage, die
Installation ohne Internet oder ohne Fragen und was wo entsteht.

## In einer Minute ausprobieren

Der Demo-Modus braucht weder MySQL noch Active Directory noch eine Konfiguration:

```powershell
./surrwerk-tickets.exe --demo
```

Dann <http://127.0.0.1:8080> öffnen und als `admin` mit dem Passwort `demo` anmelden. Beim Start zeigt das Programm die
Benutzer der anderen Teams. Beim Beenden gehen alle Daten verloren. Das Drehbuch für eine Vorführung steht in
[demo.md](demo.md).

## Funktionen

- Eintritt und Austritt genau nach BPMN-Modell, mit parallelen Pfaden, Fristen und Schleifen
- Ablauf jedes Vorgangs als bewegliche Grafik: Grün ist erledigt, Orange ist offen
- Helle und dunkle Darstellung
- Eigene Ticketliste für HR, Fachabteilung, Entwicklung, IT, Hausdienst und Finanzen
- AD-Konto, Gruppen und Sperrung über LDAPS, oder als Simulation (Standard)
- IBAN-Prüfung, Geräteinventar, Badge-Zeitfenster, Erinnerungen
- Audit-Nachweis mit dem Zustand, der nach der Sperrung aus dem AD zurückgelesen wurde
- REST-API mit Beschreibung unter `/api/docs` und Skripte für PowerShell 7.0

## Aufbau

```mermaid
flowchart LR
    Browser --> Web
    PS[PowerShell-Skripte] -->|REST-API| Web
    subgraph Programm[surrwerk-tickets.exe]
        Web[Weboberfläche und API] --> Fach[Vorgänge und Tickets]
        Fach --> Prozess[Prozess-Engine]
        Arbeit[Hintergrundarbeit] --> Fach
        Fach --> Speicher{{Speicher}}
        Arbeit --> Verzeichnis{{Verzeichnis}}
        Arbeit --> Mail[Postausgang]
    end
    Speicher --> MySQL[(MySQL)]
    Speicher -.Demo.-> RAM[Arbeitsspeicher]
    Verzeichnis -->|LDAPS| AD[(Active Directory)]
    Verzeichnis -.Standard.-> Sim[Simulation]
    Mail --> SMTP
```

Die Ordner sind in [plan.md](plan.md) beschrieben, die wichtigen Entscheidungen in
[entscheidungen.md](entscheidungen.md).

## Konfiguration

`C:\ProgramData\SurrwerkTickets\config.toml` enthält nur, was das Programm zum Start braucht: Adresse, Datenbank,
Protokoll, Schlüssel und Sprache. Vorlage ist [config.example.toml](../../config.example.toml). Alles andere steht in der Administration.

Seiten erscheinen in der Sprache des Browsers, deutsch oder englisch, oder wie im Profil gewählt. [Weitere Sprachen](uebersetzungen.md)
brauchen keine Programmierung. [Mehr](admin.md#sprache)

| Option | Wirkung |
|---|---|
| `--config <Pfad>` | andere Konfigurationsdatei |
| `--demo` | Demo-Modus, nur auf diesem Computer erreichbar |
| `--port <Port>` | Port für den Demo-Modus, Standard 8080 |
| `--assets <Ordner>` | nur mit `--demo`, für die Entwicklung: Vorlagen und Stile bei jedem Aufruf aus einem Ordner lesen, z. B. `internal/web` |
| `--setup` | nur mit `--demo`: Ersteinrichtung einer leeren Installation zeigen |
| `--create-admin <Name>` | Administrator einrichten oder sein Passwort zurücksetzen |
| `--version` | Version anzeigen |

## Skripte und REST-API

Jede Anfrage an die API braucht ein Token. Es wird im Benutzermenü unter **API-Tokens** erstellt und einmal pro Fenster
eingegeben:

```powershell
$env:SURRWERK_API_TOKEN = Read-Host 'API token' -MaskInput
```

```powershell
./powershell/New-Onboarding.ps1 -FirstName Lea -LastName Müller -EntryDate 2027-02-01 -Function 'Administrative assistant' `
    -Department Finance -Supervisor hans.meier -Workload 80 -Location Headquarters -Iban 'CH93 0076 2011 6238 5295 7'

./powershell/New-Onboarding.ps1 -CsvPath ./onboardings.csv -WhatIf

./powershell/Start-Offboarding.ps1 -Person lea.mueller -ExitDate 2027-06-30 -LastWorkDay 2027-06-25
```

Ein Austritt ist nur für Personen möglich, deren Eintritt im System abgeschlossen ist.

Der ganze Prozess lässt sich auch ohne Weboberfläche steuern:

```powershell
. ./powershell/Invoke-TicketApi.ps1
(Invoke-TicketApi /api/v1/cases).cases | Format-Table caseNumber, employee, status
```

Alle Endpunkte mit kopierbaren Beispielen zeigt das Programm unter `/api/docs`. Tokens,
Berechtigungen und Einschränkungen: [api.md](api.md).

## Entwicklung

Es braucht nur Go in der Version aus [go.mod](../../go.mod).

| Zweck | Mit `make` | Ohne `make` (Windows) |
|---|---|---|
| Tests | `make test` | `go test ./...` |
| API-Beschreibung prüfen | `make check-api` | `go test -count=1 -run TestOpenAPI ./internal/web` |
| Programm bauen | `make build` | `go build -o out/surrwerk-tickets.exe ./cmd/surrwerk-tickets` |
| Release-Archiv bauen | `make dist-all` | `go run ./tools/dist` |
| Skripte und Installationsprogramm prüfen | | `Invoke-Pester powershell/tests, installer/tests` (Pester 5) |

`make test` sucht zusätzlich nach gleichzeitigen Zugriffen. Das braucht einen C-Compiler und läuft deshalb vor allem in CI.
Zwei Gruppen von Tests sind ohne Umgebungsvariablen ausgeschaltet:

- **MySQL:** `SURRWERK_TEST_DSN`, z. B. `root:passwort@tcp(127.0.0.1:3306)/surrwerk_test?parseTime=true`. Nur eine leere Testdatenbank verwenden.
- **Echtes AD:** `SURRWERK_TEST_AD=yes` und die Variablen aus [realad_test.go](../../internal/directory/realad_test.go). Der Test hinterlässt ein deaktiviertes Konto in der Labor-OU.

**Ablauf:** ein Branch pro Teilaufgabe, signierte Commits nach [Conventional Commits](https://www.conventionalcommits.org/de/),
Pull Request, Merge-Commit nach grünen Prüfungen. Daraus pflegt release-please einen Pull Request mit Version und
Änderungsliste. Wird er gemergt, entsteht das Release mit MSI, `install.ps1`, Archiv und Prüfsummen.
Die Prüfungen installieren das Programm wirklich, auf einem Wegwerf-Server von GitHub mit MySQL, aber ohne Active Directory.

- In den Einstellungen des Repositorys muss unter Actions → General «Allow GitHub Actions to create and approve pull requests» eingeschaltet sein.
- Der Workflow verwendet das eingebaute `GITHUB_TOKEN`. Auf dem Release-Pull-Request starten die Prüfungen deshalb möglicherweise nicht von selbst.

## Fehlerbehebung

| Problem | Lösung |
|---|---|
| Dienst startet nicht | Ereignisanzeige → Windows-Protokolle → Anwendung, Quelle `SurrwerkTickets`; danach `surrwerk.log`. Oft läuft MySQL noch nicht; Windows versucht es erneut. |
| `… reachable from the network without HTTPS` | Mit `surrwerk-tickets.exe certificate <Ordner> <Name>` ein Zertifikat erstellen und beide Dateien in `config.toml` eintragen, oder mit `listen = "127.0.0.1:8080"` nur auf dem Server verwenden. |
| `port … is in use` | Demo: `--port 8090`. Dienst: `listen` in `config.toml` ändern und Dienst neu starten. |
| Skript ist blockiert | `Get-ChildItem -Recurse *.ps1 \| Unblock-File` |
| Skript meldet 403 | Aufruf von einem anderen Computer: Adresse unter Administration → API freigeben. |
| LDAPS schlägt fehl | Der Servername muss genau so im Zertifikat stehen, und die CA-Datei muss es ausgestellt haben. |
| Schritt ist fehlgeschlagen | Das Ticket der IT nennt die Ursache. Beheben, dann «Erneut versuchen». |
| Passwort des Administrators vergessen | `--create-admin admin` setzt ein neues. |

## Grenzen

- Kein Exchange: «Mailbox» bedeutet nur, dass die E-Mail-Adresse im AD steht.
- ERP, Lieferant und Badge-System sind nicht angebunden. Die IBAN wird berechnet, nicht mit einer Überweisung getestet.
- Neue Mitarbeitende erhalten keine Nachrichten.
- Keine Mehrfaktor-Anmeldung.
- Was noch nicht auf einem echten Server geprüft ist, steht im [Testprotokoll](testprotokoll.md).

## Dokumente

| Dokument | Inhalt |
|---|---|
| [installation.md](installation.md) | Installieren, aktualisieren, reparieren, deinstallieren, Fehlerbehebung |
| [deinstallation.md](deinstallation.md) | Was eine Deinstallation entfernt, Sicherung, Parameter |
| [prozess.md](prozess.md) | jedes BPMN-Element mit Umsetzung und Test, Vereinfachungen |
| [benutzerhandbuch.md](benutzerhandbuch.md) | Anleitung für jede Rolle |
| [api.md](api.md) | API-Tokens, Berechtigungen, Verwendung in Skripten |
| [api-coverage.md](../api-coverage.md) | Jede Aktion der Oberfläche mit Endpunkt und Berechtigung (englisch) |
| [metriken.md](metriken.md) | Metriken für Prometheus |
| [konfiguration.md](konfiguration.md) | Jeder Eintrag von `config.toml`, Ändern mit Vorschau |
| [anmeldung.md](anmeldung.md) | Kontotypen, Passwortregeln, Sitzungen, Notzugang |
| [entra-id.md](entra-id.md) | Single Sign-on mit Microsoft Entra ID oder einem anderen Anbieter |
| [scim.md](scim.md) | SSO-Konten und Gruppen aus einem Identitätssystem |
| [power-automate.md](power-automate.md) | Vorgänge mit Microsoft Forms starten |
| [admin.md](admin.md) | Einstellungen, Active Directory, Sicherung, Dienst |
| [demo.md](demo.md) | Vorführung in 10 Minuten |
| [testprotokoll.md](testprotokoll.md) | beobachtete Testergebnisse |
| [entscheidungen.md](entscheidungen.md) | Entscheidungen mit Begründung |
| [abhaengigkeiten.md](abhaengigkeiten.md) | verwendete Module und Lizenzen |

## Lizenz

GPLv3, siehe [LICENSE.md](../../LICENSE.md).
