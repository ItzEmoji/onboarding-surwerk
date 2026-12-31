# Berechtigungen der API

Was ein API-Token darf, besteht aus einzelnen Berechtigungen wie `comments:create`. Vor dem Doppelpunkt steht die Ressource, danach die
Aktion. [`api.md`](api.md) erklärt Tokens allgemein. Verbindlich ist die [englische Fassung](../api-permissions.md).

- **Stufen** sind eine Kurzform. *Lesen* enthält alle lesenden Aktionen einer Ressource, *Schreiben* zusätzlich alle schreibenden. Eine
  andere Auswahl erscheint als *Angepasst*.
- **Heikle** Aktionen gehören zu keiner Stufe. Man wählt sie einzeln, weil sie Arbeit abschliessen, andere Personen betreffen oder weitere Rechte öffnen.
- **Ein persönliches Token kann nie mehr als die Person dahinter im Moment darf.** Das Programm prüft das bei jeder Anfrage. Ein
  Dienst-Token gehört zu keinem Team; seine Berechtigungen hat eine Administratorin oder ein Administrator gewählt.
- **Jeder Endpunkt braucht genau eine Berechtigung.** Die Gruppen der Einstellungen haben eigene. Fehlt sie, lautet die Antwort `403` und nennt sie.
- Einzelne Teile einer Antwort haben eine eigene Berechtigung, etwa der Verlauf eines Vorgangs. Ohne sie sind sie leer, und `withheld` nennt sie.
- Einige Felder eines Benutzers sind heikel: `password` braucht `users:set-password`, `active` braucht `users:deactivate`, `roles` und `linkedTo` brauchen `users:change-roles`.

Die Definition steht in [`internal/model/permissions.go`](../../internal/model/permissions.go). Fehlt einem Endpunkt eine Berechtigung
daraus, startet das Programm nicht. Die Tabellen unten schreibt `go test ./internal/web -run TestDocs_Permissions -update`.

## Einschränkungen

Einschränkungen sagen, wo, von wo und wann ein Token tun darf, was seine Berechtigungen erlauben.

| Einschränkung | In der API | Wirkung |
|---|---|---|
| Art des Vorgangs | `caseType` | Nur Eintritte oder nur Austritte |
| Abteilungen | `departments` | Nur Vorgänge von Personen aus diesen Abteilungen. Nur für sie kann das Token Vorgänge starten |
| Lanes | `lanes` | Nur Tickets dieser Teams |
| Eigene Tickets | `onlyAssigned` | Nur Tickets, die der Person hinter dem Token zugewiesen sind. Nicht für Dienst-Tokens |
| Adressen | `addresses.allow`, `addresses.deny` | Einzelne Adressen oder Netze, IPv4 oder IPv6. Eine ausgeschlossene Adresse geht einer erlaubten vor |
| Anfragen | `requestsPerMinute` | Höchstens die Grenze aus den Einstellungen |
| Gültigkeit | `validFrom`, `validUntil` | Höchstens 365 Tage. Tokens ohne Ende kann die Administration unter **Administration → API** erlauben |

- **Was ausserhalb liegt, gibt es nicht.** Die Antwort ist `404` wie bei einer unbekannten Nummer. In Listen, Suchen, Summen, Kommentaren und im Verlauf fehlt es.
- **Mit Lanes oder eigenen Tickets sieht ein Token nur einen Teil eines Vorgangs:** seine Tickets mit ihren Schritten und ihrem Verlauf.
  Zeitereignisse, Kommentare zum Vorgang und der Audit-Nachweis gehören zum ganzen Vorgang und fehlen. Abbrechen kann es ihn nicht.
- **Einige Berechtigungen zeigen alle Vorgänge** und passen nicht zu Einschränkungen auf Vorgänge oder Tickets: `metrics:view`,
  `audit-log:list`, `notifications:list-outbox`, `notifications:send` und `settings:load-samples`.
- **Ein Token, das nicht gilt, erhält `401` ohne Grund:** unbekannt, abgelaufen, noch nicht gültig, widerrufen oder von einer falschen
  Adresse. Den Grund nennt das Protokoll, je Token und Grund höchstens einmal in zehn Minuten.
- **Ein Token, das ein anderes Token erstellt,** erhält dessen Einschränkungen. Sie können nur enger werden.

## Vorlagen

`GET /api/v1/tokens/templates` liefert Ausgangspunkte für ein neues Token. Vor dem Erstellen lässt sich alles anpassen.

| Vorlage | Berechtigungen |
|---|---|
| Nur lesen | *Lesen* für Vorgänge, Tickets, Kommentare und Stammdaten |
| Microsoft Forms und Power Automate | Nur `cases:create`, mit Bestätigung durch HR |
| Eintritte mit PowerShell | `cases:create` sowie *Lesen* für Vorgänge, Rollenprofile und Abteilungen |
| Kommentar-Bot | *Lesen* für Tickets und `comments:create` |
| Überwachung | Nur `metrics:view` und `status:view` |
| Anbindung der Finanzen | *Lesen* für Tickets und `tickets:complete`, nur die Lane `finance`, ohne ganze IBANs |

## Beispiele

Ein Token für die Finanzen, das ein Quartal lang aus einem Netz funktioniert. `permissions` ist eine Liste wie `["tickets:list"]` oder ein
Objekt mit einer Stufe oder einer Liste von Aktionen je Ressource. Heikle Aktionen stehen immer mit Namen da, etwa in `actions`.

```json
{
  "name": "Anbindung Finanzen",
  "permissions": { "tickets": "read", "comments": ["list", "create"], "actions": ["tickets:complete"] },
  "restrictions": {
    "lanes": ["finance"],
    "addresses": { "allow": ["192.168.10.0/24"], "deny": ["192.168.10.99/32"] },
    "validFrom": "2027-01-04T00:00:00Z",
    "validUntil": "2027-03-31T22:00:00Z"
  }
}
```

Unbekannte Berechtigungen, Ressourcen und Felder lehnt die API mit `422` ab und nennt sie. Was darf ein Token im Moment? Das kann es selbst fragen:

```powershell
Invoke-RestMethod -Authentication Bearer -Token $token -Uri "$server/api/v1/tokens/verify"
```

<!-- generated -->

## Prozess

### Vorgänge

| Berechtigung | Stufe | Erlaubt | Wer | Endpunkte |
|---|---|---|---|---|
| `cases:list` | Lesen | Vorgänge auflisten | Alle | `GET cases` |
| `cases:view` | Lesen | Einen Vorgang anzeigen | Alle | `GET cases/{caseNumber}` |
| `cases:create` | Schreiben | Vorgänge starten | HR, Administrator | `POST onboardings`, `GET onboardings/fields`, `POST offboardings`, `GET offboardings/fields` |
| `cases:cancel` | **Heikel** | Vorgänge abbrechen | Administrator | `POST cases/{caseNumber}/cancel` |

### Verlauf und Fortschritt

| Berechtigung | Stufe | Erlaubt | Wer | Endpunkte |
|---|---|---|---|---|
| `case-history:view` | Lesen | Schritte und Verlauf anzeigen | Alle |  |

### Audit-Nachweise

| Berechtigung | Stufe | Erlaubt | Wer | Endpunkte |
|---|---|---|---|---|
| `audit-records:view` | Lesen | Audit-Nachweis eines Austritts anzeigen | Alle | `GET cases/{caseNumber}/audit` |

### Zeitereignisse

| Berechtigung | Stufe | Erlaubt | Wer | Endpunkte |
|---|---|---|---|---|
| `timers:list` | Lesen | Wartende Zeitereignisse auflisten | Administrator | `GET timers` |
| `timers:fire` | **Heikel** | Zeitereignisse sofort auslösen | Administrator | `POST cases/{caseNumber}/timers/{id}/fire` |

## Tickets

### Tickets

| Berechtigung | Stufe | Erlaubt | Wer | Endpunkte |
|---|---|---|---|---|
| `tickets:list` | Lesen | Tickets auflisten | Alle | `GET tickets` |
| `tickets:view` | Lesen | Ein Ticket anzeigen | Alle | `GET tickets/{ticketNumber}` |
| `tickets:complete` | **Heikel** | Tickets erledigen | Alle | `POST tickets/{ticketNumber}/complete` |
| `tickets:retry` | **Heikel** | Fehlgeschlagene automatische Schritte wiederholen | Alle | `POST tickets/{ticketNumber}/retry` |

### Ticketzuweisung

| Berechtigung | Stufe | Erlaubt | Wer | Endpunkte |
|---|---|---|---|---|
| `ticket-assignment:take` | Schreiben | Tickets übernehmen | Alle | `POST tickets/{ticketNumber}/take` |
| `ticket-assignment:release` | Schreiben | Tickets ans Team zurückgeben | Alle | `POST tickets/{ticketNumber}/release` |
| `ticket-assignment:assign` | Schreiben | Tickets einem Teammitglied zuweisen | Alle | `POST tickets/{ticketNumber}/assign` |

### Kommentare

| Berechtigung | Stufe | Erlaubt | Wer | Endpunkte |
|---|---|---|---|---|
| `comments:list` | Lesen | Kommentare zu Tickets lesen | Alle | `GET tickets/{ticketNumber}/comments` |
| `comments:list-on-cases` | Lesen | Kommentare zu Vorgängen lesen | Alle | `GET cases/{caseNumber}/comments` |
| `comments:create` | Schreiben | Tickets kommentieren | Alle | `POST tickets/{ticketNumber}/comments`, `POST comments/add` |
| `comments:create-on-cases` | Schreiben | Vorgänge kommentieren | Alle | `POST cases/{caseNumber}/comments` |
| `comments:update` | Schreiben | Eigene Kommentare ändern | Alle | `PATCH comments/{id}` |
| `comments:delete` | Schreiben | Eigene Kommentare löschen | Alle | `DELETE comments/{id}` |

### Kontonummern

| Berechtigung | Stufe | Erlaubt | Wer | Endpunkte |
|---|---|---|---|---|
| `iban:view` | **Heikel** | Vollständige IBAN lesen | HR, Finanzen, Administrator |  |

## Stammdaten

### Abteilungen

| Berechtigung | Stufe | Erlaubt | Wer | Endpunkte |
|---|---|---|---|---|
| `departments:list` | Lesen | Einträge auflisten | Administrator | `GET departments` |
| `departments:view` | Lesen | Einen Eintrag anzeigen | Administrator | `GET departments/{id}` |
| `departments:create` | Schreiben | Einträge erstellen | Administrator | `POST departments` |
| `departments:update` | Schreiben | Einträge ändern | Administrator | `PATCH departments/{id}` |

### Standorte

| Berechtigung | Stufe | Erlaubt | Wer | Endpunkte |
|---|---|---|---|---|
| `locations:list` | Lesen | Einträge auflisten | Administrator | `GET locations` |
| `locations:view` | Lesen | Einen Eintrag anzeigen | Administrator | `GET locations/{id}` |
| `locations:create` | Schreiben | Einträge erstellen | Administrator | `POST locations` |
| `locations:update` | Schreiben | Einträge ändern | Administrator | `PATCH locations/{id}` |

### Kostenstellen

| Berechtigung | Stufe | Erlaubt | Wer | Endpunkte |
|---|---|---|---|---|
| `cost-centres:list` | Lesen | Einträge auflisten | Administrator | `GET cost-centres` |
| `cost-centres:view` | Lesen | Einen Eintrag anzeigen | Administrator | `GET cost-centres/{id}` |
| `cost-centres:create` | Schreiben | Einträge erstellen | Administrator | `POST cost-centres` |
| `cost-centres:update` | Schreiben | Einträge ändern | Administrator | `PATCH cost-centres/{id}` |

### Rollenprofile

| Berechtigung | Stufe | Erlaubt | Wer | Endpunkte |
|---|---|---|---|---|
| `role-profiles:list` | Lesen | Einträge auflisten | Alle | `GET role-profiles` |
| `role-profiles:view` | Lesen | Einen Eintrag anzeigen | Administrator | `GET role-profiles/{id}` |
| `role-profiles:create` | Schreiben | Einträge erstellen | Administrator | `POST role-profiles` |
| `role-profiles:update` | Schreiben | Einträge ändern | Administrator | `PATCH role-profiles/{id}` |

### Feiertage

| Berechtigung | Stufe | Erlaubt | Wer | Endpunkte |
|---|---|---|---|---|
| `holidays:list` | Lesen | Einträge auflisten | Administrator | `GET holidays` |
| `holidays:view` | Lesen | Einen Eintrag anzeigen | Administrator | `GET holidays/{id}` |
| `holidays:create` | Schreiben | Einträge erstellen | Administrator | `POST holidays` |
| `holidays:update` | Schreiben | Einträge ändern | Administrator | `PATCH holidays/{id}` |
| `holidays:delete` | Schreiben | Einträge löschen | Administrator | `DELETE holidays/{id}` |

### Geräte

| Berechtigung | Stufe | Erlaubt | Wer | Endpunkte |
|---|---|---|---|---|
| `devices:list` | Lesen | Einträge auflisten | Administrator | `GET devices` |
| `devices:view` | Lesen | Einen Eintrag anzeigen | Administrator | `GET devices/{id}` |
| `devices:create` | Schreiben | Einträge erstellen | Administrator | `POST devices` |
| `devices:update` | Schreiben | Einträge ändern | Administrator | `PATCH devices/{id}` |

## Konten

### Benutzer

| Berechtigung | Stufe | Erlaubt | Wer | Endpunkte |
|---|---|---|---|---|
| `users:list` | Lesen | Benutzer auflisten | Administrator | `GET users` |
| `users:view` | Lesen | Einen Benutzer anzeigen | Administrator | `GET users/{id}` |
| `users:search-directory` | Lesen | Verzeichnis durchsuchen | Administrator | `GET directory` |
| `users:create` | Schreiben | Benutzer erstellen | Administrator | `POST users` |
| `users:update` | Schreiben | Benutzer ändern | Administrator | `PATCH users/{id}` |
| `users:remove-picture` | Schreiben | Profilbilder entfernen | Administrator | `DELETE users/{id}/picture` |
| `users:deactivate` | **Heikel** | Benutzer deaktivieren und reaktivieren | Administrator |  |
| `users:set-password` | **Heikel** | Passwort eines lokalen Benutzers setzen | Administrator |  |
| `users:change-roles` | **Heikel** | Rollen von Benutzern ändern | Administrator |  |

### Sitzungen

| Berechtigung | Stufe | Erlaubt | Wer | Endpunkte |
|---|---|---|---|---|
| `sessions:list` | Lesen | Eigene Sitzungen auflisten | Alle | `GET profile/sessions` |
| `sessions:end-own` | Schreiben | Eigene Sitzungen beenden | Alle | `DELETE profile/sessions` |
| `sessions:end` | Schreiben | Andere Personen abmelden | Administrator | `DELETE users/{id}/sessions` |

### Eigenes Profil

| Berechtigung | Stufe | Erlaubt | Wer | Endpunkte |
|---|---|---|---|---|
| `profile:view` | Lesen | Eigenes Profil anzeigen | Alle | `GET profile` |
| `profile:view-pictures` | Lesen | Profilbilder laden | Alle | `GET pictures/{id}` |
| `profile:update` | Schreiben | Sprache und Bild ändern | Alle | `PATCH profile`, `PUT profile/picture` |
| `profile:change-password` | Schreiben | Eigenes Passwort ändern | Alle | `POST profile/password` |

### API-Tokens

| Berechtigung | Stufe | Erlaubt | Wer | Endpunkte |
|---|---|---|---|---|
| `tokens:list` | Lesen | Eigene Tokens auflisten | Alle | `GET profile/tokens`, `GET tokens/permissions`, `GET tokens/templates` |
| `tokens:view` | Lesen | Ein eigenes Token anzeigen | Alle | `GET tokens/{id}` |
| `tokens:list-all` | Lesen | Tokens aller Personen auflisten | Administrator | `GET tokens` |
| `tokens:create` | Schreiben | Tokens mit höchstens den gleichen Rechten erstellen | Alle | `POST profile/tokens` |
| `tokens:update` | Schreiben | Eigene Tokens ändern | Alle | `PATCH tokens/{id}` |
| `tokens:roll` | Schreiben | Eigenen Tokens einen neuen Wert geben | Alle | `POST tokens/{id}/roll` |
| `tokens:revoke` | Schreiben | Eigene Tokens widerrufen | Alle | `DELETE profile/tokens/{id}` |
| `tokens:manage-others` | **Heikel** | Dienst-Tokens erstellen und Tokens anderer verwalten | Administrator | `POST tokens`, `DELETE tokens/{id}` |
| `tokens:create-scim` | **Heikel** | SCIM-Tokens erstellen | Administrator | `POST tokens/scim` |

## Administration

### Allgemeine Einstellungen

| Berechtigung | Stufe | Erlaubt | Wer | Endpunkte |
|---|---|---|---|---|
| `settings:list` | Lesen | Gruppen der Einstellungen auflisten | Administrator | `GET settings` |
| `settings:view` | Lesen | Einstellungen anzeigen | Administrator | `GET settings/api`, `GET settings/database`, `GET settings/language`, `GET settings/pictures` |
| `settings:update` | Schreiben | Einstellungen ändern | Administrator | `PATCH settings/api`, `PATCH settings/language`, `PATCH settings/pictures` |
| `settings:preview` | Schreiben | Vorschau und Test von Änderungen | Administrator | `POST settings/api/preview`, `POST settings/database/preview`, `POST settings/language/preview`, `POST settings/pictures/preview`, `POST settings/api/test`, `POST settings/database/test`, `POST settings/language/test`, `POST settings/pictures/test` |
| `settings:change-database` | **Heikel** | Datenbankverbindung ändern | Administrator | `PATCH settings/database` |
| `settings:load-samples` | **Heikel** | Beispieldaten laden oder zurücksetzen | Administrator | `POST demo/load` |

### Anmeldung und Active Directory

| Berechtigung | Stufe | Erlaubt | Wer | Endpunkte |
|---|---|---|---|---|
| `sign-in-settings:view` | Lesen | Einstellungen von Anmeldung und Active Directory anzeigen | Administrator | `GET settings/access`, `GET settings/ldap`, `GET settings/passwords`, `GET settings/scim`, `GET settings/sso` |
| `sign-in-settings:test` | Schreiben | Vorschau und Test von Änderungen | Administrator | `POST settings/access/preview`, `POST settings/ldap/preview`, `POST settings/passwords/preview`, `POST settings/scim/preview`, `POST settings/sso/preview`, `POST settings/access/test`, `POST settings/ldap/test`, `POST settings/passwords/test`, `POST settings/scim/test`, `POST settings/sso/test` |
| `sign-in-settings:change` | **Heikel** | Anmeldung, Single Sign-on, SCIM, Passwortregeln und Active Directory ändern | Administrator | `PATCH settings/access`, `PATCH settings/ldap`, `PATCH settings/passwords`, `PATCH settings/scim`, `PATCH settings/sso` |

### Prozesseinstellungen

| Berechtigung | Stufe | Erlaubt | Wer | Endpunkte |
|---|---|---|---|---|
| `process-settings:view` | Lesen | Fristen und Erinnerungen anzeigen | Administrator | `GET settings/process` |
| `process-settings:update` | Schreiben | Fristen und Erinnerungen ändern | Administrator | `PATCH settings/process` |
| `process-settings:preview` | Schreiben | Vorschau von Änderungen | Administrator | `POST settings/process/preview`, `POST settings/process/test` |

### Benachrichtigungen und Postausgang

| Berechtigung | Stufe | Erlaubt | Wer | Endpunkte |
|---|---|---|---|---|
| `notifications:view-settings` | Lesen | Einstellungen der Benachrichtigungen anzeigen | Administrator | `GET settings/mail` |
| `notifications:list-outbox` | Lesen | Gesendete und wartende Nachrichten auflisten | Administrator | `GET outbox` |
| `notifications:update-settings` | Schreiben | Einstellungen der Benachrichtigungen ändern | Administrator | `PATCH settings/mail` |
| `notifications:test` | Schreiben | Vorschau von Änderungen und Testnachricht senden | Administrator | `POST settings/mail/preview`, `POST settings/mail/test` |
| `notifications:send` | Schreiben | Eine Nachricht erneut senden | Administrator | `POST outbox/{id}/send` |

### Protokoll

| Berechtigung | Stufe | Erlaubt | Wer | Endpunkte |
|---|---|---|---|---|
| `audit-log:list` | Lesen | Protokoll durchsuchen | Administrator | `GET log` |

## Überwachung

### Metriken

| Berechtigung | Stufe | Erlaubt | Wer | Endpunkte |
|---|---|---|---|---|
| `metrics:view` | Lesen | Metriken lesen | Administrator | `GET /metrics` |

### Systemstatus

| Berechtigung | Stufe | Erlaubt | Wer | Endpunkte |
|---|---|---|---|---|
| `status:view` | Lesen | Version und Zustand anzeigen | Alle | `GET status` |

## Tokens aus Version 0.5 und früher

Das Programm stellt sie beim ersten Start einmal um. Sie behalten genau die Rechte, die sie hatten. Das Protokoll nennt jedes umgestellte Token.

| Vorher | Jetzt |
|---|---|
| jedes Token | `status:view` |
| `cases:create` | `cases:create` |
| `cases:read` | `cases:list`, `cases:view`, `case-history:view`, `audit-records:view`, `comments:list-on-cases` |
| `cases:manage` | `cases:cancel`, `timers:list`, `timers:fire` |
| `tickets:read` | `tickets:list`, `tickets:view`, `comments:list` |
| `tickets:complete` | `tickets:complete`, `tickets:retry`, `ticket-assignment:take`, `ticket-assignment:release`, `ticket-assignment:assign`, `comments:create` |
| `comments:write` | `comments:create`, `comments:create-on-cases`, `comments:update`, `comments:delete` |
| `iban:read` | `iban:view` |
| `role-profiles:read` | `role-profiles:list` |
| `profile:read` | `sessions:list`, `profile:view`, `profile:view-pictures`, `tokens:list` |
| `profile:write` | `sessions:end-own`, `profile:update`, `profile:change-password` |
| `tokens:write` | `tokens:create`, `tokens:revoke`, `tokens:manage-others` |
| `master-data:read` | `departments:list`, `departments:view`, `locations:list`, `locations:view`, `cost-centres:list`, `cost-centres:view`, `role-profiles:list`, `role-profiles:view`, `holidays:list`, `holidays:view`, `devices:list`, `devices:view` |
| `master-data:write` | `departments:create`, `departments:update`, `locations:create`, `locations:update`, `cost-centres:create`, `cost-centres:update`, `role-profiles:create`, `role-profiles:update`, `holidays:create`, `holidays:update`, `holidays:delete`, `devices:create`, `devices:update` |
| `users:read` | `users:list`, `users:view`, `users:search-directory`, `tokens:list-all` |
| `users:write` | `users:create`, `users:update`, `users:remove-picture`, `users:deactivate`, `users:set-password`, `users:change-roles`, `sessions:end` |
| `settings:read` | `settings:list`, `settings:view`, `sign-in-settings:view`, `process-settings:view`, `notifications:view-settings` |
| `settings:write` | `settings:update`, `settings:preview`, `settings:change-database`, `sign-in-settings:test`, `sign-in-settings:change`, `process-settings:update`, `process-settings:preview`, `notifications:update-settings`, `notifications:test` |
| `operations:read` | `notifications:list-outbox`, `audit-log:list` |
| `operations:write` | `settings:load-samples`, `notifications:send` |
| `metrics:read` | `metrics:view` |
| `tokens:write` zusammen mit `users:write` | zusätzlich `tokens:create-scim` |
