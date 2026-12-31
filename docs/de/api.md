# REST-API und Tokens

Alle Endpunkte mit Beispielen für PowerShell und `curl` zeigt das Programm unter `/api/docs`. Die OpenAPI-Datei steht unter
`/api/openapi.json`. Verbindlich ist die [englische Fassung](../api.md).

## Ausprobieren

Lesen können `/api/docs` alle. Wer angemeldet ist, kann dort auch Anfragen senden:

1. Wählen, was das Token darf: **Nur dieser Endpunkt**, **Nur lesen** oder **Alle meine Rechte**. Heikle Aktionen müssen einzeln angekreuzt
   werden. Danach **Test-Token erstellen** wählen. Die Seite verwendet das Token sofort und zeigt es ein einziges Mal, mit einer Schaltfläche zum Kopieren.
2. Einen Endpunkt öffnen. Er zeigt, welche Berechtigung er braucht und welche Stufe sie hat. **Test-Token für diesen Endpunkt** wählt genau
   diese. Dann **Try it out** wählen, die Felder ausfüllen und **Anfrage senden** wählen. Die Antwort erscheint mit Status und Dauer.
3. Am Schluss **Test-Token widerrufen** wählen. Sonst endet es nach einer Stunde.

Die Anfragen sind echt und ändern echte Daten. Vor jeder Anfrage, die nicht nur liest, fragt die Seite nach. Im Demo-Modus kann nichts
kaputtgehen. Ein Test-Token hat nie mehr Rechte als sein Besitzer. Fehlt ein Recht, nennt die Antwort `403` die Berechtigung. Nur die offene Seite kennt es: Nach dem Neuladen
braucht es ein neues. Wie jedes andere Token steht es unter **API-Tokens**.

## Ein Token erstellen

Eigene Tokens stehen im Profil, Dienst-Tokens unter **Administration** → **API-Tokens**. Beide funktionieren gleich:

1. Mit einer [Vorlage](api-berechtigungen.md#vorlagen) oder einem leeren Formular beginnen.
2. Wählen, was das Token kann. **Lesen** und **Schreiben** gelten für die ganze Zeile, **Angepasst** öffnet die einzelnen Aktionen. Heikle Aktionen
   haben einen eigenen Abschnitt. Rechte, die den eigenen Rollen fehlen, sind mit dem Grund sichtbar, aber nicht wählbar.
3. Einschränkungen und ein Ende wählen. Die Seite schlägt eine Stunde bis ein Jahr vor. Ein Token ohne Ende braucht eine Einstellung und
   zeigt eine Warnung.
4. Die Zusammenfassung lesen. Sie sagt in Sätzen, was das Token kann, nennt die Endpunkte und warnt vor riskanten Kombinationen.
5. Den Wert kopieren. Er erscheint nur einmal, zusammen mit einem Befehl für PowerShell und `curl` zum Testen.

Die Seite eines Tokens beantwortet **Was darf dieses Token?** mit den heutigen Rollen seines Besitzers. Dort stehen auch der Verlauf und
die Schaltflächen zum Bearbeiten, Duplizieren, Pausieren, Erneuern und Widerrufen.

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
anzeigen: ihm einen neuen Wert geben oder ein anderes erstellen. Ein Token gilt 90 Tage, wenn nichts anderes gewählt wird, höchstens 365.
Die Liste zeigt die letzte Verwendung auf etwa eine Minute genau.

## Berechtigungen

Eine Berechtigung besteht aus einer Ressource und einer Aktion, etwa `tickets:complete`. [`api-berechtigungen.md`](api-berechtigungen.md)
listet alle mit ihren Endpunkten, ihrer Stufe (lesen, schreiben oder heikel) und den nötigen Rollen auf. Nur wählen, was das Skript
braucht. Fehlt eine Berechtigung, lautet die Antwort `403` und nennt sie.

Heikle Aktionen wählt man einzeln. Am mächtigsten ist `users:change-roles`: Wer sie hat, kann auch eine Administratorin erstellen.

Ohne die passende Leseberechtigung, etwa `tickets:view`, ist die Antwort auf eine Änderung leer (`204`). Tokens aus
Version 0.5 und früher wurden auf die heutigen Berechtigungen umgestellt und behalten genau ihre Rechte.

Ein Dienst-Token erfährt nur mit `tickets:complete` oder `iban:view`, ob eine IBAN falsch ist, weil es dann auch für die Finanzen
arbeitet. Überall sonst sind IBANs maskiert. Geheimnisse wie das LDAP-Passwort lassen sich setzen, aber nie lesen, und ein
Initialpasswort gibt die API nie aus.

## Tokens verwalten

| Aufgabe | Endpunkt | Was geschieht |
|---|---|---|
| Prüfen | `GET tokens/verify` | Jedes gültige Token erfährt seinen Status, sein Ende, seine Einschränkungen und was es im Moment darf |
| Ansehen | `GET tokens/{id}` | Auch was es mit den heutigen Rollen seines Besitzers darf, und den Verlauf: erstellt, geändert (vorher und nachher), neuer Wert, abgelehnte Anfragen |
| Ändern | `PATCH tokens/{id}` | Rechte, Einschränkungen, Name und Beschreibung. Der Wert bleibt gleich |
| Pausieren | `PATCH tokens/{id}` mit `paused` | Die Antwort ist `401`, bis `paused` wieder `false` ist |
| Neuer Wert | `POST tokens/{id}/roll` | Gleiche Rechte. Der alte Wert endet sofort oder nach `overlapHours` (höchstens 24), damit ein Programm ohne Unterbruch wechseln kann |
| Widerrufen | `DELETE tokens/{id}` | Endgültig, beide Werte |

- Ohne `tokens:list-all` oder `tokens:manage-others` sieht und ändert ein Token nur die persönlichen Tokens seines Besitzers.
- Die Administration kann persönliche Tokens anderer pausieren und widerrufen, aber nicht ändern und ihnen keinen neuen Wert geben, weil
  sie im Namen einer anderen Person handeln.
- **Kein Token kann eines erstellen, ändern, fortsetzen oder ihm einen neuen Wert geben, das mehr darf als es selbst.** Der neue Wert eines
  stärkeren Tokens wäre ein Weg zu dessen Rechten.
- Sieben Tage vor dem Ende eines Tokens erhält sein Besitzer eine Nachricht über den Postausgang, ausser es galt nur sieben Tage oder weniger.

## Regeln für alle Endpunkte

Alles, was in der Oberfläche geht, geht auch hier; [die Tabelle](../api-coverage.md) (englisch) zeigt, wo.

| Thema | Regel |
|---|---|
| Listen | `page` und `pageSize` (höchstens 500), `sort` (`-name` kehrt um), `search` und Filter wie `status=open`. Die Antwort enthält `total` |
| Fehler | `application/problem+json` nach RFC 9457, mit `code` für Programme, `detail` für Menschen und dem betroffenen `field`. Das Objekt `error` früherer Versionen ist weiterhin dabei |
| Nichts doppelt erstellen | Einen beliebigen eindeutigen Text im Header `Idempotency-Key` senden. Dieselbe Anfrage mit demselben Schlüssel erhält 24 Stunden lang die erste Antwort |
| Gleichzeitige Änderungen | Benutzer, Tokens, Einstellungen und Stammdaten haben eine Version im Header `ETag`. Sie gehört bei der Änderung in `If-Match`. War jemand schneller, lautet die Antwort `412`, ohne den Header `428` |
| Begrenzung | 600 Anfragen pro Minute und Token (Administration → API), bei einem Token mit eigener Grenze weniger. Danach lautet die Antwort `429`, und `Retry-After` nennt die Wartezeit in Sekunden |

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

- **Für ein Token:** Vorgänge, Tickets, Adressen, Zeit und Zahl der Anfragen, siehe [Einschränkungen](api-berechtigungen.md#einschränkungen).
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
