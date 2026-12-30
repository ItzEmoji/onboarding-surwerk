# REST-API und Tokens

Alle Endpunkte mit kopierbaren Beispielen zeigt das Programm unter `/api/docs`. Die OpenAPI-Datei steht unter
`/api/openapi.json`. Verbindlich ist die [englische Fassung](../api.md).

## Jede Anfrage braucht ein Token

```text
Authorization: Bearer swt_…
```

Ohne gültiges Token lautet die Antwort `401`, auch für Anfragen vom Server selbst. Ein Token in der Adresse und die
Sitzung eines Browsers zählen nicht. Nur `/healthz` ausserhalb der API antwortet ohne Token: `ok`, wenn das Programm läuft.

| | Persönliches Token | Dienst-Token |
|---|---|---|
| Erstellt von | allen, im Benutzermenü unter **API-Tokens** | Administratoren, unter **Administration → API-Tokens** |
| Rechte | die gewählten Berechtigungen, nie mehr als die Person im Moment hat | die gewählten Berechtigungen, für alle Teams |
| Endet, wenn die Person den Zugang verliert | Ja, es wird widerrufen | Nein. Dienst-Tokens prüfen, wenn ein Administrator geht. |
| Für | eigene Skripte | Importe, Power Automate |

Das Programm zeigt ein Token einmal und speichert nur seinen SHA-256-Hash. Ein verlorenes Token lässt sich nicht mehr
anzeigen: widerrufen und ein neues erstellen. Ein Token gilt 90 Tage, wenn nichts anderes gewählt wird, höchstens 365.
Die Liste zeigt die letzte Verwendung auf etwa eine Minute genau.

## Berechtigungen

| Berechtigung | Erlaubt |
|---|---|
| `cases:create` | Eintritte und Austritte starten |
| `cases:read` | Vorgänge mit Verlauf auflisten und anzeigen |
| `tickets:read` | Tickets auflisten und anzeigen |
| `tickets:complete` | Tickets abschliessen und kommentieren |
| `role-profiles:read` | Rollenprofile auflisten |

Fehlt eine Berechtigung, lautet die Antwort `403` und nennt sie. Nur wählen, was das Skript braucht.

Mit `tickets:complete`, aber ohne `tickets:read`, ist die Antwort auf eine Änderung leer (`204`).

Ein Dienst-Token erfährt nur mit `tickets:complete`, ob eine IBAN falsch ist, weil es dann auch für die Finanzen arbeitet.
IBANs sind immer maskiert. Ein Initialpasswort gibt die API nie aus.

## Bestätigung durch HR für neue Vorgänge

Diese Option eines Dienst-Tokens («Bestätigung durch HR für neue Vorgänge verlangen») ist für ungeprüfte Daten gedacht, etwa aus
einem Formular. Das erste Ticket (Stammdaten oder Austrittsdaten) bleibt mit den übermittelten Daten für HR offen. Vorher
wird kein Konto erstellt oder gesperrt. Ein solches Token kann `tickets:complete` nicht haben, sonst könnte es seine
eigenen Vorgänge bestätigen.

## Weitere Einschränkungen

- **Für ein Token:** erlaubte Herkunftsadressen, pro Zeile eine IP-Adresse oder ein Netz.
- **Für die ganze API:** Administration → API → «Nur Anfragen von bestimmten Adressen annehmen». In früheren Versionen galt
  das immer.
- Das Programm verwendet die Adresse der Verbindung und ignoriert Header wie `X-Forwarded-For`.
- Ohne HTTPS ist das Programm nur auf dem Server selbst erreichbar. Siehe [Administration](admin.md).

## Verwendung mit PowerShell

```powershell
$token = Read-Host 'API token' -AsSecureString
./powershell/New-Onboarding.ps1 -CsvPath ./onboardings.csv -Token $token
```

Ohne `-Token` lesen die Skripte die Umgebungsvariable `SURRWERK_API_TOKEN`. Ein Token nie in ein Skript schreiben. Die
Skripte geben es nicht aus, protokollieren es nicht, folgen keinen Weiterleitungen und senden es nicht ohne HTTPS an
einen anderen Rechner.

Eigene Skripte können dieselbe Funktion verwenden:

```powershell
. ./powershell/Invoke-TicketApi.ps1
(Invoke-TicketApi /api/v1/cases -Token $token).cases | Format-Table caseNumber, employee, status
```

## Verwendung mit curl

`curl` liest den Header aus einer Datei, damit das Token weder in der Prozessliste noch im Verlauf der Shell steht. Die Datei
enthält eine Zeile, `Authorization: Bearer swt_…`. Nur Sie sollten sie lesen können; danach löschen.

```shell
curl --header @token.txt https://srv01.surrwerk.local:8443/api/v1/cases
curl --header @token.txt --json @onboarding.json https://srv01.surrwerk.local:8443/api/v1/onboardings
```

Im Demo-Modus erstellt das Programm bei jedem Start ein neues Token und zeigt es an.

## Aus Microsoft Forms verwenden

Siehe [Microsoft Forms und Power Automate](power-automate.md).

## Änderungen gegenüber Version 0.2

- Jedes Skript braucht ein Token.
- Das Feld `actor` entfällt; eine Anfrage damit wird abgelehnt. Der Verlauf zeigt Besitzer und Name des Tokens.
- `/healthz` ersetzt `GET /api/v1/health` und verrät weder die Version noch den Zustand der Datenbank.
- Die Einstellung für zusätzliche Hostnamen entfällt.
- Der Parameter `-Actor` der Skripte entfällt.
