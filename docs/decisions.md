# Entscheidungen

Kurz begründete Entscheidungen, neueste Themen am Schluss.

| Nr. | Entscheidung | Begründung |
|---|---|---|
| 1 | Die BPMN-Datei liegt unter `docs/bpmn/`. | So im Auftrag verlangt; der Konformitätstest liest sie von dort. |
| 2 | Die Vorgangsnummer entsteht beim Start, die Personalnummer in `T_Nr`. | Das Ticket `T_Stamm` braucht bei unvollständigen Daten bereits eine Vorgangsnummer. `T_Nr` hält beide Nummern im Verlauf fest. |
| 3 | Die GitHub-Actions `checkout` und `setup-go` laufen mit v7 statt v6. | v7 ist der aktuelle Stand; der Auftrag verlangt aktuelle Versionen. |
| 4 | Die Lizenzdatei heisst weiterhin `LICENSE.md`. | Der Auftrag verbietet, sie zu ändern oder zu verschieben. |

## Möglichkeiten

Ideen ausserhalb des Auftrags, nicht umgesetzt.
