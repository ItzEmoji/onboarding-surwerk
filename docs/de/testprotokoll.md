# Testprotokoll

> Deutsche Fassung. Verbindlich ist die [englische Fassung](../test-report.md).

Es stehen nur Ergebnisse hier, die wirklich beobachtet wurden. Umgebung: Windows 11 Pro (Entwicklungsrechner ohne Domäne),
Go 1.27.5, PowerShell 7.7.1. MySQL: 8.4.13 für die Ergebnisse vom 25.12.2026, 8.4.7 für jene vom 30.12.2026.

## Automatische Tests

| Prüfung | Erwartet | Beobachtet | Datum |
|---|---|---|---|
| `go test ./...` mit MySQL | alle bestanden | alle bestanden | 25.12.2026 |
| `golangci-lint run` | keine Meldung | 0 Meldungen | 25.12.2026 |
| Tests mit Race Detector und MySQL (GitHub Actions, Linux) | bestanden | bestanden (Pull Request 13) | 25.12.2026 |
| Vergleich mit dem BPMN-Modell | Definition und Modell gleich | gleich | 25.12.2026 |
| Beide Prozesse nur über die REST-API | bis zum Ende | bis zum Ende | 25.12.2026 |
| Release-Archiv aus einem sauberen Checkout | ZIP und Prüfsumme | beide erstellt, Inhalt vollständig | 25.12.2026 |
| Englische Fassung: `go test ./...`, Linter | alle bestanden, keine Meldung | alle bestanden, 0 Meldungen | 30.12.2026 |
| Speichertests mit MySQL 8.4.7, mit Umwandlung deutscher Daten | Codes und Platzhalter umgewandelt, Verlauf unverändert | wie erwartet | 30.12.2026 |
| Pester-Tests (Pester 5.9.2, PowerShell 7.7.1) | alle bestanden | 47 von 47 bestanden | 30.12.2026 |
| Konten, Tokens, Single Sign-on, SCIM und Forms: `go test ./...`, Linter | alle bestanden, keine Meldung | alle bestanden, 0 Meldungen | 30.12.2026 |
| Speichertests mit MySQL 8.4.7 nach der letzten Migration | alle bestanden | 13 von 13 bestanden | 30.12.2026 |
| Pester-Tests mit dem Import aus Forms | alle bestanden | 68 von 68 bestanden | 30.12.2026 |
| Anfragen aus der SCIM-Dokumentation von Microsoft | Konto erstellt, geändert, geschlossen und wieder geöffnet | wie erwartet, gegen das Programm im Test | 30.12.2026 |
| Deutsche Oberfläche: `go test ./...` (jede Seite als jeder Demo-Benutzer), Linter, Pester, Speichertests mit MySQL 8.4.7 | alle bestanden, keine Meldung | alle bestanden, 0 Meldungen, 68 von 68, 13 von 13 | 30.12.2026 |
| Installationsprogramm mit simulierten Systemaufrufen (Pester 5), in Windows PowerShell 5.1 und PowerShell 7 | alle bestanden | alle bestanden | 31.12.2026 |
| MSI auf einem Windows Server 2025 von GitHub: stille Installation, Reparatur, Aktualisierung, ältere Version, Deinstallation | Dienst läuft jedes Mal, Daten bleiben, ältere Version abgelehnt | wie erwartet | 31.12.2026 |
| `install.ps1` auf einem Windows Server 2025 von GitHub, ohne Domäne und ohne Fragen: Plan, Installation mit MySQL 8.4.11, Einrichtung über die Webseiten, zweiter Lauf, Reparatur nach absichtlichem Schaden, Aktualisierung mit Sicherung, Deinstallation des Programms, erneute Installation, vollständige Deinstallation | jeder Zustand wie in [installation.md](installation.md) beschrieben; keine Geheimnisse in Protokollen; nur eigene Teile entfernt | wie erwartet. Das MySQL des Images wurde vorher entfernt; die Dateien kamen aus einem Ordner, beide Downloads wurden separat geprüft | 31.12.2026 |
| Seiten des MSI für die Deinstallation, auf demselben Server von einem Skript angeklickt, mit Bildern: Abbrechen, abgelehnter Ordner, «Keep my data», nicht erreichbare Datenbank (abbrechen und wiederholen), «Remove everything» mit dem PowerShell-Fenster für MySQL | Vor der Bestätigung ändert sich nichts; danach sind Datenbank, Benutzer und MySQL weg, die Sicherung ist vollständig | wie erwartet, nach Korrekturen: Zwei Texte waren zuerst abgeschnitten |
| Aktualisierung des MSI von der veröffentlichten Version 0.5.1, und `msiexec /x /qn` mit und ohne `REMOVE_DATABASE=1` | Daten bleiben nach der Aktualisierung, ein sichtbarer Eintrag; die Datenbank geht nur mit der Eigenschaft; kein Passwort im Protokoll | wie erwartet |
| About-Fenster in Edge: Öffnen, Register, Tastatur, drei Arten zu schliessen, englisch hell 1280 px und deutsch dunkel 768 px | Fokus kehrt zurück, gleiche Seite | wie erwartet | 31.12.2026 |

Welcher Test welches Element abdeckt, steht in [prozess.md](prozess.md).

## Von Hand geprüft

| Nr. | Testfall | Erwartet | Beobachtet | Datum |
|---|---|---|---|---|
| 1 | Eintritt im Browser (Edge), jedes Team mit eigener Anmeldung | endet mit «Erledigt» | erledigt, keine Fehler im Browser | 25.12.2026 |
| 2 | Start mit falscher IBAN-Prüfziffer | Hinweis, andere Pfade laufen weiter, Finanzen erhält ein Ticket | wie erwartet, nach der Korrektur weiter | 25.12.2026 |
| 3 | Initialpasswort | wird der IT im Ticket angezeigt | angezeigt | 25.12.2026 |
| 4 | Austritt derselben Person im Browser | Konto gesperrt, Gruppen entfernt, Nachweis | GG_Buero und GG_Drucker entfernt, zurückgelesen: deaktiviert, keine Gruppen (Simulation) | 25.12.2026 |
| 5 | Neustart mit MySQL und offenen Vorgängen; drei Fristen laufen während des Stillstands ab | Tickets unverändert, Fristen lösen je einmal aus | Tickets unverändert, drei Erinnerungen im Postausgang | 25.12.2026 |
| 6 | `Initialize-Database.ps1` zweimal | zweiter Lauf ändert die Konfiguration nicht | unverändert; Programm startet mit dem eingeschränkten Benutzer. Ohne Administratorprüfung und mit ersetztem `icacls` | 25.12.2026 |
| 7 | Sicherung und Wiederherstellung in eine zweite Datenbank | alle Tabellen vorhanden | 21 von 21 Tabellen | 25.12.2026 |
| 8 | `New-Onboarding.ps1`: einzelne Person, CSV, `-WhatIf`, doppelte Person, Server aus | Vorgang oder verständliche Meldung | wie erwartet | 25.12.2026 |
| 9 | `Start-Offboarding.ps1`: vorhandene und unbekannte Person | Vorgang oder verständliche Meldung | wie erwartet | 25.12.2026 |
| 10 | `Test-Iban` gegen die gemeinsame Liste | gleiches Ergebnis wie der Server | keine Abweichung | 25.12.2026 |
| 11 | `Test-Prerequisites.ps1` | Liste ohne Änderungen | Liste vollständig | 25.12.2026 |
| 12 | Befehle aus README und demo.md im entpackten Release-Archiv, Demo-Modus | Vorgänge starten | gestartet; Austritt vor abgeschlossenem Eintritt richtig abgelehnt | 25.12.2026 |
| 13 | Englische Seiten im Demo-Modus, hell und dunkel: Ticketliste, Board, Vorgang, Ticket, Audit-Nachweis, Einstellungen für Active Directory | kein Deutsch ausser der BPMN-Bezeichnung | wie erwartet | 30.12.2026 |
| 14 | Daten mit Version 0.2.0 in MySQL erstellt (9 Benutzer, 8 Vorgänge, 45 Tickets, 170 Verlaufszeilen), dann Start der aktuellen Version | gleiche Zahlen, altes Passwort gilt, Vorgang lässt sich öffnen | wie erwartet | 30.12.2026 |
| 15 | `Import-FormsRequests.ps1` gegen den Demo-Server, SharePoint-Liste simuliert: neue Anfrage, Duplikat, unbekannte Person, Server aus | Vorgang, bestehende Nummer, verständlicher Fehler, Anfrage wartet | wie erwartet | 30.12.2026 |
| 16 | Seiten für Anmeldung, About, Single Sign-on und SCIM im Demo-Modus | vollständig und lesbar | wie erwartet | 30.12.2026 |
| 17 | Deutsche Seiten im Demo-Modus: Sprache, Benutzer, Vorgang und Ticket hell, Ticketliste und Board dunkel, Anmeldung | deutsch, nichts abgeschnitten | wie erwartet | 30.12.2026 |
| 18 | Programm mit MySQL und `config.toml`: `language` ist `de`, fehlt, `fr`; danach `en` mit Deutsch als Wahl in der Datenbank | deutsch, englisch, mit Begründung abgelehnt; deutsch | wie erwartet | 30.12.2026 |
| 19 | Demo mit einer künstlichen Zusatzsprache, deren Texte etwa um die Hälfte länger sind, 1280 und 768 px; `locale new` und `locale check` | nichts abgeschnitten oder überlagert; leere Datei: alle Texte fehlen, keiner fehlerhaft | Aufgabenspalte im Vorgang war zu schmal, korrigiert; sonst wie erwartet | 31.12.2026 |

## Noch offen

Diese Punkte sind **nicht geprüft**. Sie brauchen den Server oder zusätzliche Software.

| Prüfung | Vorgehen |
|---|---|
| Skripte auf PowerShell 7.0 | Testfälle 8 bis 11 mit `pwsh` 7.0 wiederholen |
| Echtes Active Directory über LDAPS | Schritte 4 und 6 der Checkliste unten, dann `TestRealAD` |
| Microsoft Entra ID: Anmeldung | Schritte in [entra-id.md](entra-id.md) mit einem Test-Tenant |
| Microsoft Entra ID: SCIM mit Provisioning Agent | Checkliste in [scim.md](scim.md) |
| Microsoft Forms, Power Automate, SharePoint, Datengateway | Checkliste in [power-automate.md](power-automate.md) |
| HTTPS von einem anderen Computer | Schritt 5 der Checkliste unten |
| Versand über einen echten SMTP-Server | Administration → Notifications → Test message |
| Ganzer Durchlauf auf einem neuen Windows Server 2025, der Domänencontroller ist | die Checkliste unten |
| Seiten des MSI und «Continue setup» am Ende | Schritt 10 der Checkliste unten |
| Neustart des Servers | Schritt 7 der Checkliste unten |

## Checkliste für einen neuen Server

Für einen neuen Windows Server 2025, der Domänencontroller ist und auf dem sonst nichts installiert ist. Etwa eine Stunde einplanen. In
die Tabelle oben nur eintragen, was beobachtet wurde, mit Datum.

| Nr. | Schritt | Erwartet |
|---|---|---|
| 1 | Snapshot erstellen. `install.ps1` des Releases herunterladen, `Unblock-File`, dann `.\install.ps1 -Action Install -WhatIf` | Der Plan erscheint, nichts ändert sich |
| 2 | `.\install.ps1`, Install, Active Directory: **yes** | Domäne und Controller werden gefunden; der Plan nennt OU, sechs Gruppen, Dienstkonto und, falls LDAPS fehlt, ein Zertifikat |
| 3 | Bestätigen | Jeder Schritt endet mit «done»; Unterschiede von `my.ini` und `config.toml` werden gezeigt; der Browser öffnet die Einrichtung mit eingetragenem Code |
| 4 | Einrichtung abschliessen | Active Directory ist «bereits eingerichtet», der Verbindungstest gelingt; man ist als Administrator angemeldet |
| 5 | Adresse auf einem zweiten Computer der Domäne öffnen | Zertifikatswarnung, bis `web.pem` vertrauenswürdig ist, dann die Anmeldeseite. `/setup` wird abgelehnt |
| 6 | Einen Eintritt und einen Austritt vollständig durchführen | Das Konto erscheint in der OU, aktiv und mit Gruppen; am Ende ist es deaktiviert und ohne Gruppen |
| 7 | Weiteren Eintritt starten, Server neu starten | Beide Dienste starten; der offene Vorgang läuft weiter |
| 8 | `install.ps1 -Action Install` nochmals ausführen | «Everything is in order» |
| 9 | Dienst stoppen, `surrwerk-tickets.exe` und Firewall-Regel löschen, dann **Repair** | Die Tabelle nennt den Schaden, danach funktioniert alles, der Vorgang ist noch da |
| 10 | Zum Snapshot zurückkehren und mit dem MSI installieren | Willkommen, Lizenz, Ordner, Zusammenfassung, Fortschritt; die letzte Seite startet `install.ps1` |
| 11 | **Update** auf einen späteren Release, sobald es einen gibt | Sicherung der Datenbank, neue Version unter About, Daten noch da |
| 12 | **Uninstall**, everything, und Active Directory **yes** | Sicherung wird angeboten; der Name der Datenbank muss getippt werden; Konten von Mitarbeitenden und die OU mit ihnen bleiben; die Liste am Schluss stimmt |

### Deinstallieren mit der Maus

**Noch nicht getestet.** CI klickt die Seiten auf einem Windows Server durch, aber noch niemand hat es in den Windows-Einstellungen, mit einer Domäne und als
Mensch getan. Eine VM mit Snapshot verwenden, **nie den echten Domänencontroller**. Nach jedem Block zum Snapshot zurückkehren.

| Nr. | Schritt | Erwartet |
|---|---|---|
| 1 | Einstellungen → Apps → Installierte Apps | Genau ein Eintrag «Surrwerk Tickets» mit Version, Herausgeber und Symbol. Dasselbe in «Programme und Features» |
| 2 | Dort deinstallieren | Die Seite «What should be removed?» öffnet sich. Programm, Firewallregel, Datenbank, Konfiguration und Protokolle sind angekreuzt, der Rest nicht |
| 3 | Abbrechen, dann über das Startmenü öffnen, und per Doppelklick auf das MSI und **Remove** | Jedes Mal dieselbe Seite. Nach dem Abbrechen funktioniert die Weboberfläche noch |
| 4 | **Keep my data**, Next, Uninstall | Windows fragt nach Administratorrechten; das Ergebnis nennt, was bleibt. Der Eintrag verschwindet |
| 5 | Dieselbe Version mit `install.ps1` wieder installieren | Die Daten werden gefunden und angeboten; alte Vorgänge sind da |
| 6 | Mit den vorgegebenen Kreuzen und einem Ordner für die Sicherung deinstallieren | **Uninstall** ist grau, bis «Delete the database permanently» angekreuzt ist. Der Fortschritt zeigt die Sicherung, dann das Löschen. Das Ergebnis nennt die Sicherungsdatei |
| 7 | Snapshot. Dienst `MySQL84` stoppen, dann mit der Datenbank deinstallieren | Eine Meldung sagt, dass der Dienst nicht läuft. Abbrechen: Das Programm ist noch da. **Continue in PowerShell** öffnet ein sichtbares Fenster mit dem Grund |
| 8 | Snapshot. **Remove everything** | Die letzte Seite bietet PowerShell für MySQL an. Das Fenster zeigt jeden Schritt und wartet auf Enter. MySQL, beide Ordner und die Skripte in `C:\Windows\Temp` sind weg |
| 9 | Nach Schritt 8 ins Active Directory schauen | Konten von Mitarbeitenden und die OU mit ihnen sind da. Die leeren Gruppen und das Dienstkonto sind weg |
| 10 | Snapshot. Von Version 0.5.1 per Doppelklick auf das MSI aktualisieren | Ein Eintrag in «Installierte Apps» mit der neuen Version. Daten noch da |
