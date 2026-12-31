# Entscheidungen

> Deutsche Fassung. Verbindlich ist die [englische Fassung](../decisions.md).

Kurz begründete Entscheidungen, neueste Themen am Schluss.

| Nr. | Entscheidung | Begründung |
|---|---|---|
| 1 | Die BPMN-Datei liegt unter `docs/bpmn/`. | So im Auftrag verlangt; der Konformitätstest liest sie von dort. |
| 2 | Die Vorgangsnummer entsteht beim Start, die Personalnummer in `T_Nr`. | Das Ticket `T_Stamm` braucht bei unvollständigen Daten bereits eine Vorgangsnummer. `T_Nr` hält beide Nummern im Verlauf fest. |
| 3 | Die GitHub-Actions `checkout` und `setup-go` laufen mit v7 statt v6. | v7 ist der aktuelle Stand; der Auftrag verlangt aktuelle Versionen. |
| 4 | Die Lizenzdatei heisst weiterhin `LICENSE.md`. | Der Auftrag verbietet, sie zu ändern oder zu verschieben. |
| 5 | Abhängigkeiten: `go-sql-driver/mysql` (Datenbanktreiber), `BurntSushi/toml` (Konfiguration), `kin-openapi` (nur in Tests, prüft die API-Beschreibung). | Je eine gepflegte Standardlösung; die Go-Standardbibliothek bietet dafür nichts. |
| 6 | Beide Speicher lesen die Spalten aus den `db`-Tags der Datentypen, statt SQL für jede Tabelle von Hand zu schreiben. | Eine Spalte steht im Go-Code nur an einer Stelle. Ein ORM wäre schwerer zu erklären. |
| 7 | Transaktionen laufen mit `READ COMMITTED`. | Nach dem Warten auf eine Sperre muss eine Transaktion den neuen Stand sehen; der MySQL-Standard zeigt den alten. |
| 8 | Stammdaten werden deaktiviert statt gelöscht. | Alte Vorgänge verweisen weiterhin auf sie. |
| 9 | Werkstattzutritt gilt wie Hochvoltzutritt: Profile mit einem von beiden sind nur für die Entwicklung wählbar. | Beides braucht laut Modell die bestätigte Unterweisung, und die gibt es nur auf dem Pfad der Entwicklung. |
| 10 | `T_Lager` reserviert vorhandene Geräte sofort, auch wenn nur eines der beiden an Lager ist. | Sonst könnte ein anderer Vorgang das Gerät nehmen, während das zweite bestellt wird. |
| 11 | Eine falsche Korrektur der IBAN durchläuft die Schleife `G_Test` → `G_IBANJoin` und erzeugt ein neues Ticket. | So bleibt der Pfad «Nein» des Modells in Gebrauch. |
| 12 | Schlägt ein automatischer Schritt fehl, erhält die IT ein Ticket. Es abzuschliessen bedeutet «Try again». | Der Prozess lässt sich damit ganz über die API steuern, ohne zusätzlichen Endpunkt. |
| 13 | Das Initialpasswort wird genau einmal angezeigt und dabei gelöscht. | Wörtlich nach Auftrag. Geht es verloren, setzt die IT im AD ein neues. |
| 14 | Ein Austritt ist nur für Personen möglich, deren Eintritt im System abgeschlossen ist. | Nur für sie sind `objectGUID`, Geräte und Kostenstelle bekannt. |
| 15 | Titel wie «Geheimhaltungs-vereinbarung» enthalten den Bindestrich aus dem Modell. | Der Auftrag verlangt die genauen Beschriftungen, und die BPMN-Datei hat Vorrang. |
| 16 | Änderungen an Einstellungen und Feiertagen verschieben bereits laufende Zeitereignisse nicht. | Ein einmal berechneter Termin bleibt nachvollziehbar. |
| 17 | Eingaben werden auf Plausibilität geprüft: Seriennummern (5–30 Zeichen, Buchstaben, Ziffern, Bindestrich, mindestens eine Ziffer, gespeichert in Grossbuchstaben), Personennamen ohne Ziffern, Vertragsdaten höchstens 1 Jahr zurück und 2 Jahre voraus, Unterschrifts- und Unterweisungsdaten höchstens 1 Jahr alt und nicht in der Zukunft, letzter Arbeitstag nicht vor dem Eintritt. | Tippfehler fallen sofort auf. Der Server prüft immer, der Browser zusätzlich schon beim Ausfüllen. Eine ungültige IBAN wird wie verlangt nur markiert. |
| 18 | Auch Gruppen müssen in der Ziel-OU liegen, damit das Programm Mitglieder hinzufügt oder entfernt. | Eine Mitgliedschaft wird am Gruppenobjekt gespeichert, und ausserhalb der OU wird nichts verändert. Bleibt beim Austritt eine fremde Gruppe übrig, wird das Konto trotzdem gesperrt; der Schritt meldet die Gruppe und lässt sich nach der Bereinigung von Hand wiederholen. |
| 19 | Bei einer Wiederholung findet `T_AD` das Konto über die Personalnummer. Ein Konto mit anderem Namen oder ein bereits benutztes Konto wird nicht übernommen. | Der Schritt setzt ein neues Passwort. Das darf nie das Konto einer anderen Person treffen, etwa wenn eine neue Datenbank wieder bei derselben Nummer beginnt. |
| 20 | Der Standort steht im AD im Attribut `physicalDeliveryOfficeName` («Büro»). | Der Standort bezeichnet ein Gebäude und keine Adresse. |
| 21 | (Seit 41 freiwillig) Die API antwortet nur dem Server selbst und freigegebenen Adressen. Als «Server selbst» gelten Loopback und alle eigenen Adressen des Rechners. | Ein Skript auf dem Server, das den Rechnernamen verwendet, kommt mit der Netzwerkadresse des Servers an. |
| 22 | Die Beschreibung unter `/api/docs` ist ohne Einschränkung lesbar. | Sie enthält keine Daten und steht auch im öffentlichen Quellcode. |
| 23 | (Ersetzt durch 41) `GET /api/v1/health` prüft das Active Directory höchstens einmal pro Minute. | Eine Überwachung mit falschem Passwort könnte sonst das Dienstkonto sperren. |
| 24 | Zustände heissen in der API englisch (`open`, `done` …). | Texte der Oberfläche können sich ändern, ohne dass Skripte brechen. |
| 25 | Der Dienst läuft unter dem virtuellen Konto `NT SERVICE\SurrwerkTickets`. | Es hat kein Passwort, das jemand verwalten muss, und keine Administratorrechte. Die Alternative LocalSystem dürfte auf einem Domänencontroller alles. |
| 26 | Das Dienstkonto für LDAPS liegt ausserhalb der Ziel-OU und erhält nur einzelne Rechte darauf. | Es kann seine eigenen Rechte nicht ändern und nichts löschen. |
| 27 | Das LDAPS-Zertifikat im Labor ist selbst signiert. | Eine eigene Zertifizierungsstelle wäre für ein Labor zu viel. Geprüft wird das Zertifikat trotzdem, über die CA-Datei. |
| 28 | Alle angemeldeten Personen dürfen alle Vorgänge und Tickets lesen. Ändern und kommentieren darf nur das zuständige Team. «My tickets» zeigt weiterhin nur die eigenen. | So sehen alle, wo ein Vorgang steht. Die IBAN mit Prüfergebnis und den Kommentaren dazu sehen weiterhin nur HR, Finanzen und Administratoren, das Initialpasswort nur das zuständige Team und Administratoren. |
| 29 | Zustände, Rollen und Gerätearten werden als Codes gespeichert (`in_progress`, `facility`); `Label()` liefert den englischen Text. Migration `0002` wandelt vorhandene Zeilen um. Protokoll, Audit-Nachweise und Kommentare behalten ihren Wortlaut. | Ein geänderter Text darf die Daten nicht berühren. Der Verlauf ist ein Beleg und wird nur ergänzt. |
| 30 | (Teilweise ersetzt durch 61) Die ganze Anwendung ist englisch. Texte aus Go stehen in `internal/texts`, Texte einer Seite in ihrer Vorlage. Es gibt keine Sprachumschaltung. Alte deutsche Adressen wie `/vorgaenge` leiten dauerhaft weiter. Migration `0003` benennt die Platzhalter um, lässt die Texte darum herum aber stehen. | Auftrag 3 verlangt Englisch und eine zentrale Stelle. Links in alten E-Mails müssen weiterhin funktionieren. |
| 31 | Die Dokumentation ist englisch; unter `docs/de` steht eine deutsche Fassung. | Verbindlich ist die englische, damit bei Abweichungen klar ist, was gilt. |
| 32 | Jedes Konto hat einen Typ und einen Schlüssel wie `local:7` oder `domain:<objectGUID>`. Der Benutzername darf in einem anderen Typ nochmals vorkommen; teilen ihn zwei Personen, brauchen Formulare und API `domain:hans.meier`. | Name und E-Mail-Adresse können sich ändern oder jemand anderem gehören, der Schlüssel nicht. |
| 33 | Bei der Anmeldung wählt man «Domain account» oder «Local account». | Beides nacheinander zu versuchen, würde lokale Passwörter an das Active Directory senden. |
| 34 | Von Hand vergebene Rollen und Rollen aus einer Gruppenzuordnung sind getrennt gespeichert. Ein bei der Anmeldung entstandenes Konto gilt nur, solange es eine Rolle hat. | Wer die AD-Gruppe verlässt, verliert den Zugang; Entscheide der Administration bleiben erhalten. |
| 35 | Der letzte aktive lokale Administrator lässt sich weder deaktivieren noch zurückstufen. | So kommt man auch hinein, wenn Active Directory oder SSO ausfällt. |
| 36 | Ein Konto, das ein Passwort hatte und sich auch über das AD anmeldete, wird ein lokales Konto. | Das Passwort zeigt, dass es zu dieser Anwendung gehört. Das Domänenkonto lässt sich zusätzlich erfassen. |
| 37 | Sitzungen bleiben im Speicher. Jede merkt sich eine Nummer ihres Benutzers; eine höhere Nummer beendet alle auf einmal. | Keine Sitzungstabelle zum Schützen und Aufräumen. Nach einem Neustart meldet man sich neu an. |
| 38 | Fehlversuche zählen im Speicher, pro Konto und pro Adresse, bevor das Passwort geprüft wird. | Viele gleichzeitige Anfragen kommen nicht an der Grenze vorbei. Sie liegt unter der AD-Sperre, also kann hier niemand AD-Konten sperren. |
| 39 | Der Austritt meldet ein lokales Konto mit demselben Benutzernamen nur. | Ein Name beweist nicht, dass das Konto der Person gehört. |
| 40 | Ohne HTTPS ist das Programm nur auf dem Server selbst erreichbar und lehnt jede andere Adresse ab. | Eine Warnung im Protokoll würde übersehen. Passwörter dürfen nicht lesbar durchs Netz. |
| 41 | Jede Anfrage an die API braucht ein Token, auch vom Server selbst. Die Prüfung des Hostnamens und der Endpunkt `/health` entfallen; `/healthz` sagt nur, dass das Programm läuft. | Die Adresse sagt, welcher Rechner anfragt, nicht wer. Eine fremde Seite im Browser kennt das Token nicht, ein geänderter DNS-Name bringt ihr also nichts. |
| 42 | Tokens werden als SHA-256 ohne Salt gespeichert. | Ein Token hat 256 zufällige Bits und lässt sich nicht erraten. Ein langsamer Passwort-Hash würde nur jede Anfrage bremsen. |
| 43 | Ein Dienst-Token arbeitet für alle Teams und bleibt gültig, wenn die erstellende Person geht. | Seine Berechtigungen begrenzen es, und ein Import soll nicht wegen eines Stellenwechsels stehen bleiben. Die Liste zeigt den Besitzer. |
| 44 | Ein Token mit Bestätigung durch HR kann keine Tickets abschliessen. | Sonst könnte es seine eigenen Vorgänge bestätigen. |
| 45 | Profilbilder stehen als Base64-Text in einer eigenen Tabelle und werden mit einer eigenen kleinen Funktion skaliert. | Benutzer werden auf jeder Seite gelesen, die Bilder nicht. Zwei Dutzend Zeilen ersparen eine weitere Abhängigkeit. |
| 46 | Der Server folgt keiner Weiterleitung des Gravatar-Dienstes. | Sie könnte auf eine Adresse im eigenen Netz zeigen. |
| 47 | Hell, dunkel und Animationen bleiben im Browser statt im Konto. | Die Anmeldeseite braucht sie, bevor jemand angemeldet ist. |
| 48 | Ein Werkzeug sammelt die Lizenzen aller Module, und die Texte sind Teil des Programms. | Eine Liste von Hand veraltet, und MIT und BSD verlangen ihren Text in jeder Kopie. |
| 49 | Die About-Seite zeigt die Version nur angemeldeten Personen. | Fremde könnten bekannte Fehler dieser Version nachschlagen. |
| 50 | Ein SSO-Konto gehört zu Issuer und Subject, bei Entra ID zu Tenant und Objekt-ID. Nur die Administration verknüpft es mit einem Domänenkonto. | Namen und E-Mail-Adressen ändern sich und können neu vergeben werden. |
| 51 | Der Stand einer SSO-Anmeldung liegt in einem verschlüsselten Cookie, nicht auf dem Server. | Sonst könnten Fremde mit vielen Anmeldungen den Speicher füllen. |
| 52 | Das Abmelden beim Anbieter ist ein Link nach dem Abmelden hier. | Die Content Security Policy lässt das Formular nicht auf eine andere Website führen, und sie soll streng bleiben. |
| 53 | Die `externalId` von SCIM ist die Identität eines Kontos und ändert sich nie. | Eine andere ID bedeutet eine andere Person. Ein neu vergebener Benutzername darf das alte Konto nicht öffnen. |
| 54 | SCIM kann ein Konto schliessen, aber keines öffnen, das hier geschlossen wurde. | Entra ID würde sonst `T2_Sperren` beim nächsten Lauf rückgängig machen. |
| 55 | SCIM ist ohne Bibliothek geschrieben. | Es braucht nur wenige Operationen, und jede muss den Regeln für Konten folgen. |
| 56 | Formularantworten warten in einer SharePoint-Liste, und ein Skript holt sie ab. | Der Server ist ein Domänencontroller: keine eingehende Verbindung, und das Datengateway von Microsoft läuft darauf nicht. |
| 57 | In der SharePoint-Liste sind Datumsangaben Text. | Eine Datumsspalte speichert Mitternacht in der Zeitzone der Site und kann zum Vortag werden. |
| 58 | Das Skript verwendet das Modul `Microsoft.Graph.Authentication`. | Es meldet sich mit einem Zertifikat an. Die Anfrage selbst zu signieren wäre eigene Kryptografie. |
| 59 | Die Datei für den Custom Connector enthält die IBAN nicht. | Sie soll nicht durch mehrere Cloud-Dienste laufen. |
| 60 | Andere Teams sehen Wiederholungen der IBAN-Schritte nicht. | Eine zweite Anfrage oder «Transfer arrived? No» würde ihnen verraten, dass die Prüfung fehlgeschlagen ist. |
| 61 | (Ersetzt durch 63) Die Oberfläche ist englisch oder deutsch, immer in einer Sprache für alle. `config.toml` legt die Sprache der Installation fest, eine Wahl in der Administration hat Vorrang. Der englische Text ist der Schlüssel der Übersetzung in `internal/texts/german.go`; ein Test schlägt fehl, wenn eine fehlt. | Der Auftraggeber möchte die deutsche Oberfläche zurück. Eine Sprache pro Person bräuchte jede Nachricht in der Sprache ihres Empfängers. Mit dem englischen Text als Schlüssel bleibt der Code lesbar und braucht keine Bibliothek. |
| 62 | Tickets zeigen ihren Titel in der aktuellen Sprache, Verlauf und Nachrichten behalten die Sprache, in der sie geschrieben wurden. | Ein Titel lässt sich aus der BPMN-ID berechnen. Der Verlauf ist ein Beleg und wird nur ergänzt. |
| 63 | Jeder Text hat einen Schlüssel wie `ticket.closed` und steht in `locales/en.toml` und `de.toml`. Alle lesen in ihrer Sprache: Profil, Browser, Installation. Verlauf, Änderungsprotokoll und API behalten die Sprache der Installation. | Eine neue Sprache muss ohne Programmieren möglich sein. Der Verlauf ist ein gemeinsamer Beleg, und ein Skript darf nicht wegen eines Profils einen anderen Text erhalten. |
| 64 | Die Sprachdateien nutzen `go-i18n` für Mehrzahlformen. Eigener Code wählt die Sprache, prüft die Dateien und weicht auf Englisch aus. | Die Mehrzahlregeln vieler Sprachen sind viele Einzelheiten, die andere bereits pflegen. |
| 65 | Funktionen geben eine `texts.Phrase` statt eines fertigen Texts weiter; übersetzt wird beim Anzeigen oder Speichern. Im Protokoll sind Fehler englisch. | Ein Fehler kann im Dienst entstehen und auf einer Seite, in einer E-Mail oder im Protokoll enden, je in einer anderen Sprache. |
| 66 | `config.toml` wird von einem eigenen kleinen Editor zeilenweise geändert statt neu geschrieben. | Die TOML-Bibliothek kann Kommentare nicht erhalten. Der Editor liest das Ergebnis nochmals und lehnt es ab, wenn sich mehr als die gewünschten Einträge unterscheidet. |
| 67 | Das Programm vergleicht Dateien selbst und zeigt das Ergebnis vor dem Speichern, mit verdeckten Geheimnissen. Die Änderung wartet auf dem Server, nicht im Formular. | Git ist auf dem Server nicht installiert. Ein Formular würde das Datenbankpasswort an den Browser zurücksenden. |
| 68 | Ein neues Passwort hat ein Feld mit «Anzeigen» statt eines zweiten zum Wiederholen. | Wiederholen findet Tippfehler nur durch doppeltes Tippen. Das Passwort zu sehen, hilft besser, und ein erzeugtes lässt sich kopieren. |
| 69 | Die Passwortregeln stehen in `config.toml`, nicht in der Datenbank. | Wer den Server einrichtet, legt sie vor dem ersten Konto fest, und sie sind ohne Datenbank lesbar. |
| 70 | Kommentieren dürfen alle, die das Ticket oder den Vorgang lesen können, ausser beim Ticket zu einer falschen IBAN. | Eine Frage oder ein Hinweis kommt oft aus einem anderen Team. Wer den eigenen Kommentar ändert oder löscht, hinterlässt eine Zeile im Verlauf. |
| 71 | Die API verwendet die Felder und Prüfungen der Formulare in der Administration. `docs/api-coverage.md` listet jede Aktion, und ein Test vergleicht sie mit den Routen. | Ein einziger Satz Regeln kann nicht auseinanderlaufen, und niemand kann ein Formular ergänzen und die API vergessen. |
| 72 | Die Version eines Eintrags (`ETag`) ist ein Hash seiner Werte und wird in der Transaktion verglichen. Eine Änderung ohne `If-Match` wird abgelehnt. | Das erspart eine zusätzliche Spalte in sieben Tabellen. Nur wer den Header verlangt, merkt, dass ein Skript fremde Änderungen übergeht. |
| 73 | Antworten zu einem `Idempotency-Key` werden einen Tag lang verschlüsselt gespeichert, und nur bei Erfolg. | Die Antwort kann ein neues Token enthalten. Eine abgelehnte Anfrage hat nichts geändert und darf mit demselben Schlüssel korrigiert werden. |
| 74 | Fehler folgen RFC 9457 und enthalten zusätzlich das Objekt `error` früherer Versionen. | Bestehende Skripte und der Connector für Power Automate funktionieren weiter. |
| 75 | Die Begrenzung der Anfragen zählt im Speicher, pro Token und Minute. | Sie schützt vor einem Skript, das ausser Kontrolle gerät, nicht vor Angriffen. Ein Neustart darf sie vergessen. |
| 76 | Das Initialpasswort ist das Einzige, was die API nicht zeigen kann. | Es wird einmal einer Person gezeigt, die es übergibt. Ein Skript würde es in ein Protokoll oder eine Datei schreiben. |
| 77 | Metriken zu Vorgängen und Tickets werden bei jeder Anfrage aus der Datenbank berechnet. | Sie stimmen auch nach einem Neustart, und kein Teil des Ablaufs muss ans Zählen denken. |
| 78 | `/api/docs` verwendet Swagger UI, abgelegt im Repository, mit einer kleinen eigenen Erweiterung für das Token, die Rückfrage vor Änderungen und die Beispiele. | Swagger UI wird gepflegt, liest die bestehende Datei, braucht kein Internet und läuft mit der strengen Content Security Policy. Ohne JavaScript zeigt die Seite weiterhin die Liste aller Endpunkte. |
| 79 | Das Test-Token von `/api/docs` ist ein gewöhnliches persönliches Token für eine Stunde, ohne `iban:read`. | Es folgt denselben Regeln und steht in denselben Listen wie jedes andere Token. Zum Ausprobieren braucht es keine ganze IBAN. |
| 80 | Erster Administrator, Abteilungen und Benutzer werden im Browser eingerichtet, nicht vom Installationsprogramm. | Formulare mit Prüfung, Vorschlägen und einem Weg zurück sind einfacher als Fragen in einer Konsole, und dieselbe Anleitung funktioniert auch nach dem MSI allein. |
| 81 | Die Einrichtung bewahrt ihre Antworten als einen verschlüsselten Entwurf auf. Erst der letzte Schritt wendet sie an: zuerst `config.toml`, dann alles andere in einer Transaktion. | Ein Neustart verliert nichts, und eine abgebrochene Einrichtung hinterlässt nichts. Lässt sich die Datei nicht schreiben, wurde nichts geändert. |
| 82 | Die Einrichtung ist nur vom Server aus erreichbar und verlangt einen Einmalcode aus einer geschützten Datei. Eine Markierung in der Datenbank schliesst sie endgültig. | Sonst könnte der erste Besucher im Netzwerk Administrator werden. Der Code beweist den Zugriff auf den Server ohne ein Passwort, das jemand vorher wählen müsste. |
| 83 | Das Installationsprogramm übergibt den Code hinter `#` in der Adresse. | Diesen Teil senden Browser nie an einen Server, er steht also in keinem Protokoll. |

## Möglichkeiten

Ideen ausserhalb des Auftrags, nicht umgesetzt.
