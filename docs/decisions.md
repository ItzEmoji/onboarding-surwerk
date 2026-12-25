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

## Möglichkeiten

Ideen ausserhalb des Auftrags, nicht umgesetzt.
