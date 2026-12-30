# Umsetzungsplan

> Deutsche Fassung. Verbindlich ist die [englische Fassung](../plan.md). Die Oberfläche ist englisch, darum stehen Beschriftungen hier englisch.

Grundlage ist [`docs/prompts/1.md`](../prompts/1.md), verbindliches Prozessmodell ist
[`docs/bpmn/Onboarding_Surrwerk.bpmn`](../bpmn/Onboarding_Surrwerk.bpmn).

## Ausgangslage (geprüft am 25.12.2026)

| Punkt | Befund |
|---|---|
| Betriebssystem | Windows 11 Pro, keine Domäne: Entwicklungsrechner, nicht der Zielserver |
| PowerShell | 7.7.1, Ziel ist 7.0 |
| Go | 1.27.5 |
| GPG | Schlüssel `2B69366CC04B4ED3` vorhanden, Git nutzt bereits Gpg4win |
| MySQL, LDAPS (636), Domäne | nicht vorhanden |
| Ports 389, 636, 3306, 8080 | nicht belegt |
| `gh`, `make`, `gcc` | nicht installiert; Pull Requests laufen über die GitHub-Anbindung |
| Pester | nur 3.4.0 (Windows PowerShell) |
| Vorhandene Skripte | keine |

Folge: Alles ausser echtem AD, Windows-Dienst und PowerShell 7.0 lässt sich hier
prüfen. Diese drei Punkte werden auf dem Server nachgeholt und bis dahin im
Testprotokoll als offen geführt.

## Aufbau

| Paket | Aufgabe |
|---|---|
| `internal/model` | Datentypen |
| `internal/store` | Speicher: MySQL und Arbeitsspeicher hinter derselben Schnittstelle |
| `internal/process` | Prozessdefinitionen als Daten und kleine Token-Engine |
| `internal/tickets` | Fachlogik: Vorgänge, Tickets, Rechte, Regeln |
| `internal/directory` | Active Directory: LDAPS und Simulation |
| `internal/notify` | Postausgang und SMTP |
| `internal/web` | Webseiten und REST-API |
| `internal/app` | Verdrahtung, Hintergrundarbeiten, Demo-Daten |

## Reihenfolge

1. Grundlage: Konfiguration, Speicher, Migrationen, CI
2. Prozess-Engine und Konformitätstest
3. Vorgänge und Tickets
4. Weboberfläche
5. Onboarding vollständig, Demo-Modus
6. Offboarding vollständig, Audit-Nachweis
7. Administration
8. Active Directory über LDAPS
9. REST-API, PowerShell, Windows-Dienst
10. End-to-End-Tests und Dokumentation
