# Metriken für Prometheus

`GET /metrics` antwortet im Textformat von [Prometheus](https://prometheus.io/). Wie überall braucht es ein Token, hier nur mit
der Berechtigung `metrics:view`. Die Administration vergibt sie einem Dienst-Token unter **Administration → API-Tokens**.
Die Einstellungen der API gelten auch hier: Ist sie ausgeschaltet oder auf Adressen beschränkt, gilt das auch für die Metriken.

Keine Metrik enthält Namen, E-Mail-Adressen, Vorgangsnummern oder andere Personendaten. Jedes Label hat nur wenige feste Werte.

## Was gemessen wird

| Metrik | Labels | Bedeutung |
|---|---|---|
| `surrwerk_tickets_open` | `lane`, `status` | Tickets, die nicht geschlossen sind |
| `surrwerk_tickets_overdue` | `lane` | davon überfällige |
| `surrwerk_failed_steps` | | fehlgeschlagene automatische Schritte, die auf die IT warten |
| `surrwerk_cases` | `type`, `status` | laufende, abgeschlossene und abgebrochene Vorgänge |
| `surrwerk_timers_waiting` | | Schritte, die auf einen Zeitpunkt warten |
| `surrwerk_case_duration_seconds` | `type` | Histogramm: Dauer abgeschlossener Vorgänge |
| `surrwerk_ticket_duration_seconds` | `lane` | Histogramm: Dauer erledigter Tickets |
| `surrwerk_http_requests_total` | `area`, `method`, `status` | Anfragen. `area` ist page, api, scim, static, metrics oder health |
| `surrwerk_http_request_duration_seconds` | `area`, `method` | Histogramm: Dauer der Anfragen |
| `surrwerk_ldap_errors_total` | `operation` | fehlgeschlagene Aufrufe von Active Directory. Ein falsches Passwort zählt nicht |
| `surrwerk_database_errors_total` | | fehlgeschlagene Transaktionen |
| `surrwerk_database_up` | | 1, wenn die Datenbank diese Anfrage beantwortet hat |
| `surrwerk_sign_ins_total` | `type`, `result` | Anmeldeversuche mit lokalem, Domänen- oder SSO-Konto |
| `surrwerk_ad_last_sync_timestamp_seconds` | | letzter vollständiger Abgleich. Fehlt bis zum ersten seit dem Start und beim simulierten Verzeichnis |
| `surrwerk_build_info` | `version`, `goversion` | immer 1 |

Die üblichen Metriken von Go (`go_…`) und des Prozesses (`process_…`) sind dabei. Der Stand des Ablaufs kommt bei jeder Anfrage aus
der Datenbank und stimmt deshalb auch nach einem Neustart. Die Zähler beginnen wieder bei 0; Prometheus erwartet das.

Zuerst wird das Token in der Datenbank geprüft. Ist sie nicht erreichbar, ist die Antwort deshalb meist ein Fehler statt
`surrwerk_database_up 0`; Prometheus meldet das Ziel dann als nicht erreichbar (`up == 0`).

## Konfiguration von Prometheus

Das Token gehört in eine Datei, die nur Prometheus lesen kann, nicht in die Konfiguration. Ein vollständiges Beispiel mit Alarmen
steht in der [englischen Fassung](../metrics.md#configuration-of-prometheus).
