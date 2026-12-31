# REST-API und Tokens

Alle Endpunkte mit Beispielen für PowerShell und `curl` zeigt das Programm unter `/api/docs`. Die OpenAPI-Datei steht unter
`/api/openapi.json`. Verbindlich ist die [englische Fassung](../api.md).

## Ausprobieren

Lesen können `/api/docs` alle. Wer angemeldet ist, kann dort auch Anfragen senden:

1. **Test-Token erstellen** wählen. Die Seite verwendet das Token sofort und zeigt es ein einziges Mal, mit einer Schaltfläche zum Kopieren.
2. Einen Endpunkt öffnen, **Try it out** wählen, die Felder ausfüllen und **Anfrage senden** wählen. Die Antwort erscheint mit Status und Dauer.
3. Am Schluss **Test-Token widerrufen** wählen. Sonst endet es nach einer Stunde.

Die Anfragen sind echt und ändern echte Daten. Vor jeder Anfrage, die nicht nur liest, fragt die Seite nach. Im Demo-Modus kann nichts
kaputtgehen. Ein Test-Token hat die Rechte seines Besitzers, aber nicht `iban:read`. Nur die offene Seite kennt es: Nach dem Neuladen
braucht es ein neues. Wie jedes andere Token steht es unter **API-Tokens**.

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
| `cases:create` | Eintritte und Austritte starten, die Felder dafür anzeigen |
| `cases:read` | Vorgänge mit Verlauf, Kommentaren und Nachweis auflisten und anzeigen |
| `cases:manage` | Vorgänge abbrechen, Zeitereignisse anzeigen und auslösen (Administration) |
| `tickets:read` | Tickets auflisten und anzeigen |
| `tickets:complete` | Tickets abschliessen, übernehmen, zurückgeben und zuweisen, fehlgeschlagene Schritte wiederholen |
| `comments:write` | Alles kommentieren, was die Besitzerin oder der Besitzer sieht, eigene Kommentare ändern und löschen. Bei neuen persönlichen Tokens angekreuzt |
| `iban:read` | Die ganze IBAN dort zeigen, wo die Oberfläche sie zeigt (nur für HR, Finanzen und Administration) |
| `role-profiles:read` | Rollenprofile auflisten |
| `profile:read`, `profile:write` | Eigenes Profil, Bild, Sitzungen und Passwort (persönliche Tokens) |
| `tokens:write` | Tokens erstellen und widerrufen. Ein neues Token hat nie mehr Rechte, andere Netze oder eine längere Gültigkeit als das erstellende |
| `master-data:read`, `master-data:write` | Abteilungen, Standorte, Kostenstellen, Rollenprofile, Geräte, Feiertage (Administration) |
| `users:read`, `users:write` | Konten, Rollen, fremde Sitzungen, Suche im Verzeichnis, Liste der Tokens (Administration) |
| `settings:read`, `settings:write` | Einstellungen, Vorschau, Verbindungstests (Administration) |
| `operations:read`, `operations:write` | Änderungsprotokoll und Postausgang, nochmals senden, Beispieldaten (Administration) |
| `metrics:read` | `GET /metrics` (Administration) |

Fehlt eine Berechtigung, lautet die Antwort `403` und nennt sie. Nur wählen, was das Skript braucht.

`users:write` und `tokens:write` sind mächtig: Wer Benutzer ändern kann, kann auch eine Administratorin erstellen.

Ohne die passende Leseberechtigung, etwa `tickets:read`, ist die Antwort auf eine Änderung leer (`204`). Tokens aus früheren
Versionen mit `tickets:complete` können über `/api/v1/tickets/{ticketNumber}/comments` weiterhin kommentieren.

Ein Dienst-Token erfährt nur mit `tickets:complete` oder `iban:read`, ob eine IBAN falsch ist, weil es dann auch für die Finanzen
arbeitet. Überall sonst sind IBANs maskiert. Geheimnisse wie das LDAP-Passwort lassen sich setzen, aber nie lesen, und ein
Initialpasswort gibt die API nie aus.

## Regeln für alle Endpunkte

Alles, was in der Oberfläche geht, geht auch hier; [die Tabelle](../api-coverage.md) (englisch) zeigt, wo.

| Thema | Regel |
|---|---|
| Listen | `page` und `pageSize` (höchstens 500), `sort` (`-name` kehrt um), `search` und Filter wie `status=open`. Die Antwort enthält `total` |
| Fehler | `application/problem+json` nach RFC 9457, mit `code` für Programme, `detail` für Menschen und dem betroffenen `field`. Das Objekt `error` früherer Versionen ist weiterhin dabei |
| Nichts doppelt erstellen | Einen beliebigen eindeutigen Text im Header `Idempotency-Key` senden. Dieselbe Anfrage mit demselben Schlüssel erhält 24 Stunden lang die erste Antwort |
| Gleichzeitige Änderungen | Benutzer, Einstellungen und Stammdaten haben eine Version im Header `ETag`. Sie gehört bei der Änderung in `If-Match`. War jemand schneller, lautet die Antwort `412`, ohne den Header `428` |
| Begrenzung | 600 Anfragen pro Minute und Token (Administration → API). Danach lautet die Antwort `429`, und `Retry-After` nennt die Wartezeit in Sekunden |

## Kommentare

```http
POST /api/v1/comments/add

{ "ticket": "EIN-2027-0001-03", "text": "Der Laptop ist bereit." }
```

Statt `ticket` geht auch `"case": "EIN-2027-0001"`. Autor ist immer, wem das Token gehört. Alle können ihre eigenen Kommentare
ändern und löschen; der Verlauf des Vorgangs hält das fest.

Metriken für Prometheus haben eine [eigene Seite](metriken.md).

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
