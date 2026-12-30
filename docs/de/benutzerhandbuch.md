# Benutzerhandbuch

> Deutsche Fassung. Verbindlich ist die [englische Fassung](../user-guide.md). Die Oberfläche ist englisch, darum stehen Beschriftungen hier englisch.

Nach der Anmeldung zeigt **My tickets** die offenen Aufgaben Ihres Teams, die dringendsten zuerst.
**Cases** zeigt alle Ein- und Austritte. Eine Vorgangsnummer wie `EIN-2027-0001` steht für einen ganzen Eintritt,
`EIN-2027-0001-03` für ein einzelnes Ticket darin.

![Ticketliste der IT](../images/my-tickets.png)

## Wörter der Oberfläche

| Englisch | Deutsch |
|---|---|
| Case, Ticket | Vorgang, Ticket |
| Onboarding, Offboarding | Eintritt, Austritt |
| Open, In progress, Done, Failed, Cancelled, Planned | Offen, In Bearbeitung, Erledigt, Fehlgeschlagen, Abgebrochen, Geplant |
| Department (supervisor) | Fachabteilung (Vorgesetzte) |
| Facility services, Finance, Development | Hausdienst, Finanzen, Entwicklung |
| Onboarding buddy | Einführungsperson |
| Role profile | Rollenprofil |

Jedes Ticket zeigt klein auch die deutsche Bezeichnung aus dem BPMN-Modell.

## Ein Ticket bearbeiten

1. Ticket öffnen. Links steht, was zu tun ist, rechts stehen die Angaben zur Person.
2. Bei Bedarf **Take** wählen. Das Team sieht dann, dass Sie daran arbeiten. **Release** macht es rückgängig.
3. Die Arbeit ausführen, Felder ausfüllen und **Complete ticket** wählen. Der Vorgang geht automatisch weiter.

Fragen und Hinweise gehören in die **Comments** (Kommentare). Erledigte Tickets lassen sich nicht mehr ändern.

Eine Aufgabe erscheint erst als Ticket, wenn sie an der Reihe ist. Vorher steht sie beim Vorgang als «Planned».

## Den Ablauf ansehen

Die Seite eines Vorgangs zeigt alle Schritte als Grafik. Grün ist erledigt, Orange ist offen, Rot ist fehlgeschlagen,
gestrichelt ist nicht nötig.

- **Bewegen:** mit der Maus ziehen, scrollen oder die Pfeiltasten verwenden. Auf dem Tablet wischen.
- **Vergrössern:** mit «+» und «−» oder mit `Ctrl` und dem Mausrad.
- **Ticket öffnen:** auf das Kästchen klicken. Tickets anderer Teams können Sie ansehen, aber nicht ändern.
- **Animation:** Beim Öffnen läuft der Weg des Vorgangs einmal von Anfang an ab.

## Mein Profil

Wählen Sie oben rechts Ihren Namen. Dort wechseln Sie zwischen **Light**, **Dark** und **System** und öffnen **My profile**:

- **Overview:** Ihre Daten und woher sie stammen.
- **Picture:** Ihre Initialen, eine eigene PNG- oder JPEG-Datei oder Gravatar, falls die Administration es erlaubt. Den Ausschnitt wählen Sie mit den drei Reglern.
- **Appearance:** hell oder dunkel sowie die Animationen im Ablauf. Beides gilt für diesen Browser.
- **Security:** Passwort eines lokalen Kontos ändern, aktive Sitzungen ansehen, alle anderen Sitzungen abmelden.
- **API tokens:** für eigene Skripte, siehe [REST-API und Tokens](api.md).

## HR

- **Eintritt starten:** «New onboarding» wählen und alle Stammdaten erfassen. Sie werden nur hier eingegeben. Die IBAN darf fehlen.
- **Austritt starten:** «New offboarding» wählen, dann Person, Austrittsdatum und letzten Arbeitstag. Der letzte Arbeitstag kann wegen Ferien vor dem Austrittsdatum liegen.
- Startet ein Skript einen Vorgang mit fehlenden Angaben, erhalten Sie das Ticket «Enter master data once».
- **Mit einem Formular starten**, falls die IT es [eingerichtet hat](power-automate.md): das Microsoft-Formular ausfüllen. Einige Minuten später erhalten Sie ein Ticket mit den Antworten. Bevor Sie es abschliessen, geschieht mit keinem Konto etwas. Wurde das Formular nicht angenommen, erhalten Sie eine E-Mail.
- «Invalid IBAN – please check» bedeutet: Finanzen hat ein Ticket zur Korrektur. Alles andere läuft weiter.

## Fachabteilung (Vorgesetzte)

- **Choose role profile** (Rollenprofil wählen): Es bestimmt Rechte, Software und Zutritte. Zehn Arbeitstage vor dem Eintritt geht eine Erinnerung an Sie, mit HR in Kopie.
- Profile mit Werkstatt- oder Hochvoltzutritt sind nur für die Entwicklung wählbar.
- **Choose onboarding buddy** (Einführungsperson bestimmen): Diese Person erhält am ersten Arbeitstag das Ticket für die Begrüssung.

## Entwicklung

- **Non-disclosure agreement** (Geheimhaltungsvereinbarung): Datum der Unterschrift erfassen.
- **High-voltage safety training** (Hochvolt-Sicherheitsunterweisung): erst bestätigen, wenn sie stattgefunden hat. Ohne sie gibt es weder Badge-Zutritt noch AD-Gruppen für Werkstatt und Hochvolt.

## IT

- **Konten und Rechte** legt das System selbst an. Schlägt das fehl, erhalten Sie ein Ticket mit der Ursache. Ursache beheben, dann **Try again**.
- **Delivery arrived** (Lieferung eingetroffen): Modell und Seriennummer jedes Geräts erfassen, wie sie auf dem Gerät stehen.
- **Personalise devices** (Geräte personalisieren): «Show the initial password once» zeigt das Passwort **genau einmal**. Geht es verloren, im AD ein neues setzen.
- **Austritt:** Das System sperrt das Konto am letzten Arbeitstag um 17:00. Danach nehmen Sie die aufgeführten Geräte zurück.

Es gibt keinen Exchange-Server. «Mailbox» bedeutet hier nur, dass die E-Mail-Adresse im AD eingetragen ist.

## Hausdienst

- **Program badge** (Badge programmieren): Das Ticket erscheint im nächsten Zeitfenster (Arbeitstag, 07:00–09:30). Die Zutritte genau so von Hand am Badge-Rechner eingeben.
- **Activate coffee credit** (Kaffeeguthaben und Arbeitsplatz): Arbeitsplatz eintragen.
- **Austritt:** zuerst das Ablaufdatum des Badges setzen, am letzten Arbeitstag Badge einziehen und Arbeitsplatz freigeben.

## Finanzen

- **Assign cost centre** (Kostenstelle zuweisen) und **Approve budget** (Budget freigeben). Nach der Freigabe wird automatisch bestellt.
- **IBAN received** (IBAN erhalten): Die IBAN fehlt oder ist falsch. Nummer klären und eintragen. Die Prüfung erkennt Tippfehler, aber nicht, ob das Konto existiert.
- **Open salary and expense account** (Lohn- und Spesenkonto): im ERP eröffnen und hier bestätigen.
- **Austritt:** Schlussabrechnung erstellen und Spesenkonto schliessen.

## Audit-Nachweis

Nach einem Austritt zeigt der Vorgang den Link «Open audit record». Er belegt, wann das Konto gesperrt wurde, welche
Gruppen entfernt wurden und was danach im AD stand. **Print** erzeugt ein Papier oder PDF.

![Audit-Nachweis](../images/audit-record.png)
