# Entscheidungen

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
| 12 | Schlägt ein automatischer Schritt fehl, erhält die IT ein Ticket. Es abzuschliessen bedeutet «Erneut versuchen». | Der Prozess lässt sich damit ganz über die API steuern, ohne zusätzlichen Endpunkt. |
| 13 | Das Initialpasswort wird genau einmal angezeigt und dabei gelöscht. | Wörtlich nach Auftrag. Geht es verloren, setzt die IT im AD ein neues. |
| 14 | Ein Austritt ist nur für Personen möglich, deren Eintritt im System abgeschlossen ist. | Nur für sie sind `objectGUID`, Geräte und Kostenstelle bekannt. |
| 15 | Titel wie «Geheimhaltungs-vereinbarung» enthalten den Bindestrich aus dem Modell. | Der Auftrag verlangt die genauen Beschriftungen, und die BPMN-Datei hat Vorrang. |
| 16 | Änderungen an Einstellungen und Feiertagen verschieben bereits laufende Zeitereignisse nicht. | Ein einmal berechneter Termin bleibt nachvollziehbar. |
| 17 | Eingaben werden auf Plausibilität geprüft: Seriennummern (5–30 Zeichen, Buchstaben, Ziffern, Bindestrich, mindestens eine Ziffer, gespeichert in Grossbuchstaben), Personennamen ohne Ziffern, Vertragsdaten höchstens 1 Jahr zurück und 2 Jahre voraus, Unterschrifts- und Unterweisungsdaten höchstens 1 Jahr alt und nicht in der Zukunft, letzter Arbeitstag nicht vor dem Eintritt. | Tippfehler fallen sofort auf. Der Server prüft immer, der Browser zusätzlich schon beim Ausfüllen. Eine ungültige IBAN wird wie verlangt nur markiert. |
| 18 | Auch Gruppen müssen in der Ziel-OU liegen, damit das Programm Mitglieder hinzufügt oder entfernt. | Eine Mitgliedschaft wird am Gruppenobjekt gespeichert, und ausserhalb der OU wird nichts verändert. Bleibt beim Austritt eine fremde Gruppe übrig, wird das Konto trotzdem gesperrt; der Schritt meldet die Gruppe und lässt sich nach der Bereinigung von Hand wiederholen. |
| 19 | Bei einer Wiederholung findet `T_AD` das Konto über die Personalnummer. Ein Konto mit anderem Namen oder ein bereits benutztes Konto wird nicht übernommen. | Der Schritt setzt ein neues Passwort. Das darf nie das Konto einer anderen Person treffen, etwa wenn eine neue Datenbank wieder bei derselben Nummer beginnt. |
| 20 | Der Standort steht im AD im Attribut `physicalDeliveryOfficeName` («Büro»). | Der Standort bezeichnet ein Gebäude und keine Adresse. |
| 21 | Die API antwortet nur dem Server selbst und freigegebenen Adressen. Als «Server selbst» gelten Loopback und alle eigenen Adressen des Rechners. | Ein Skript auf dem Server, das den Rechnernamen verwendet, kommt mit der Netzwerkadresse des Servers an. |
| 22 | Die Beschreibung unter `/api/docs` ist ohne Einschränkung lesbar. | Sie enthält keine Daten und steht auch im öffentlichen Quellcode. |
| 23 | `GET /api/v1/health` prüft das Active Directory höchstens einmal pro Minute. | Eine Überwachung mit falschem Passwort könnte sonst das Dienstkonto sperren. |
| 24 | Zustände heissen in der API englisch (`open`, `done` …). | Texte der Oberfläche können sich ändern, ohne dass Skripte brechen. |
| 25 | Der Dienst läuft unter dem virtuellen Konto `NT SERVICE\SurrwerkTickets`. | Es hat kein Passwort, das jemand verwalten muss, und keine Administratorrechte. Die Alternative LocalSystem dürfte auf einem Domänencontroller alles. |
| 26 | Das Dienstkonto für LDAPS liegt ausserhalb der Ziel-OU und erhält nur einzelne Rechte darauf. | Es kann seine eigenen Rechte nicht ändern und nichts löschen. |
| 27 | Das LDAPS-Zertifikat im Labor ist selbst signiert. | Eine eigene Zertifizierungsstelle wäre für ein Labor zu viel. Geprüft wird das Zertifikat trotzdem, über die CA-Datei. |
| 28 | Alle angemeldeten Personen dürfen alle Vorgänge und Tickets lesen. Ändern und kommentieren darf nur das zuständige Team. «Meine Tickets» zeigt weiterhin nur die eigenen. | So sehen alle, wo ein Vorgang steht. Die IBAN mit Prüfergebnis und den Kommentaren dazu sehen weiterhin nur HR, Finanzen und Administratoren, das Initialpasswort nur das zuständige Team und Administratoren. |
| 29 | Statuses, roles and device kinds are stored as codes (`in_progress`, `facility`); `Label()` gives the English text. Migration `0002` converts existing rows. The audit log, audit records and comments keep their original wording. | A change of a text must not touch the data. The history is evidence and is only ever appended to. |
| 30 | The whole application is English. Texts from Go code are in `internal/texts`, texts of one page in its template. There is no language switch. Old German addresses such as `/vorgaenge` redirect permanently. Migration `0003` renames the placeholders in stored patterns and email templates, but keeps the texts around them. | Prompt 3 asks for English and one central place. Links in old emails must keep working, and an adapted template belongs to the administrators. |

## Möglichkeiten

Ideen ausserhalb des Auftrags, nicht umgesetzt.
