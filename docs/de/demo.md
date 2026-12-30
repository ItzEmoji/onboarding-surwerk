# Vorführung in 10 Minuten

> Deutsche Fassung. Verbindlich ist die [englische Fassung](../demo.md). Die Oberfläche ist englisch, darum stehen Beschriftungen hier englisch.

Läuft vollständig im Demo-Modus, ohne MySQL, Active Directory und Internet. Alle Passwörter lauten `demo`.

## Vorbereitung

```powershell
./surrwerk-tickets.exe --demo
```

Zwei Browserfenster öffnen, eines davon privat, beide auf <http://127.0.0.1:8080>:

- **Fenster A:** `admin`. Darf jedes Ticket erledigen und Zeitereignisse auslösen.
- **Fenster B:** `beat.huber` (Hausdienst). Zeigt die Sicht eines Teams.

Zurücksetzen: Administration → Demo → «Reset sample data».

## Teil 1: Eintritt (6 Minuten)

| Schritt | In Fenster A | Dazu sagen |
|---|---|---|
| 1 | «New onboarding»: Lea Müller, Eintritt in etwa fünf Wochen, Funktion «Administrative assistant», Abteilung «Administration», vorgesetzte Person Hans Meier, Pensum 80, Standort «Headquarters», IBAN `CH93 0076 2011 6238 5295 8` | Alle Daten nur einmal. Die letzte Ziffer der IBAN ist absichtlich falsch. |
| 2 | Vorgang zeigen: drei Pfade, Hinweis «Invalid IBAN» | Rolle, Finanzen und Geräte laufen gleichzeitig. Die falsche IBAN hält nur ihren Pfad auf. |
| 3 | Rollenprofil: zuerst «Vehicle Engineering» versuchen, dann «Office Standard» | Kein Hochvoltzutritt ausserhalb der Entwicklung, auch nicht für Administratoren. |
| 4 | Einführungsperson Lina Vogt bestimmen | Konto und Gruppen legt das System jetzt selbst an. |
| 5 | «Next time window» → **Trigger now** (falls es noch wartet) | Sonst ginge es am nächsten Arbeitstag um 07:00 weiter. Das Auslösen steht im Verlauf. |
| 6 | **Fenster B:** «My tickets», Badge und Arbeitsplatz erledigen | Der Hausdienst sieht nur seine Tickets, mit den genauen Zutritten. |
| 7 | Kostenstelle zuweisen, IBAN auf `CH93 0076 2011 6238 5295 7` korrigieren, Lohnkonto bestätigen | Der Hinweis verschwindet. Im Verlauf ist die IBAN maskiert. |
| 8 | Geräte aufsetzen, dann «Personalise devices»: Initialpasswort anzeigen, erledigen | Das Passwort erscheint genau einmal. |
| 9 | «First working day» → **Trigger now**, Begrüssung bestätigen | Der Vorgang ist erledigt. |

## Teil 2: Austritt (3 Minuten)

| Schritt | In Fenster A | Dazu sagen |
|---|---|---|
| 1 | «New offboarding»: Lea Müller, zwei verschiedene Daten nach dem Eintritt | Der letzte Arbeitstag kann vor dem Vertragsende liegen. |
| 2 | Schlussabrechnung und Badge-Ablaufdatum erledigen | Diese Aufgaben starten sofort. |
| 3 | Beide Zeitereignisse «Last working day» → **Trigger now** | Um 07:00 zieht der Hausdienst den Badge ein, um 17:00 wird das Konto gesperrt. |
| 4 | Geräte zurücknehmen, Badge einziehen | Die Geräte sind wieder im Inventar. |
| 5 | «Open audit record» | Der Zustand wurde nach der Sperrung zurückgelesen. «Simulated» steht dort, weil kein echtes AD angebunden ist. |

## Teil 3: PowerShell (1 Minute)

Beim Start zeigt das Programm ein API-Token. Es wird zuerst eingegeben:

```powershell
$env:SURRWERK_API_TOKEN = '<token>'
./powershell/New-Onboarding.ps1 -FirstName Tim -LastName Weber -EntryDate 2027-03-01 -Function Technician `
    -Department Administration -Supervisor hans.meier -Workload 100 -Location Headquarters -Iban CH9300762011623852957
```

Der Vorgang erscheint sofort unter «Cases». Die ganze API steht unter <http://127.0.0.1:8080/api/docs>.

## Wenn etwas schiefgeht

- **Port belegt:** `--port 8090` anhängen, beim Skript `-BaseUrl http://localhost:8090`.
- **Skript wird blockiert:** `Get-ChildItem -Recurse *.ps1 | Unblock-File`
- **Programm beendet:** neu starten. Die Beispieldaten sind sofort wieder da, eigene Eingaben sind weg.
- **Zu wenig Zeit:** «Cases» öffnen. Marco Brunner hat einen fertigen Austritt mit Audit-Nachweis, Noah Steiner wartet auf eine Lieferung, Elif Yilmaz hat eine ungültige IBAN.
