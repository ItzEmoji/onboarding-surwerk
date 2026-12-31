# Benutzerhandbuch

> Deutsche Fassung. Verbindlich ist die [englische Fassung](../user-guide.md). Beschriftungen stehen so da, wie sie die deutsche Oberfläche zeigt. Die Bilder zeigen die englische Oberfläche.

Nach der Anmeldung zeigt **Meine Tickets** die offenen Aufgaben Ihres Teams, die dringendsten zuerst.
**Vorgänge** zeigt alle Ein- und Austritte. Eine Vorgangsnummer wie `EIN-2027-0001` steht für einen ganzen Eintritt,
`EIN-2027-0001-03` für ein einzelnes Ticket darin.

![Ticketliste der IT](../images/my-tickets.png)

## Wörter der Oberfläche

Ihre Sprache wählen Sie im Profil unter «Darstellung»; sonst gilt die des Browsers. So heissen die wichtigsten Wörter in beiden Sprachen:

| Englisch | Deutsch |
|---|---|
| Case, Ticket | Vorgang, Ticket |
| Onboarding, Offboarding (Eintritt, Austritt) | Onboarding, Offboarding |
| Open, In progress, Done, Failed, Cancelled, Planned | Offen, In Bearbeitung, Erledigt, Fehlgeschlagen, Abgebrochen, Geplant |
| Department (supervisor) | Fachabteilung (Vorgesetzte) |
| Facility services, Finance, Development | Hausdienst, Finanzen, Entwicklung |
| Onboarding buddy | Einführungsperson |
| Role profile | Rollenprofil |

Die deutschen Titel der Tickets sind die Bezeichnungen aus dem BPMN-Modell. In der englischen Oberfläche stehen diese klein unter dem Titel.

## Ein Ticket bearbeiten

1. Ticket öffnen. Links steht, was zu tun ist, rechts stehen die Angaben zur Person.
2. Bei Bedarf **Übernehmen** wählen. Das Team sieht dann, dass Sie daran arbeiten. **Freigeben** macht es rückgängig.
3. Die Arbeit ausführen, Felder ausfüllen und **Ticket erledigen** wählen. Der Vorgang geht automatisch weiter.

Fragen und Hinweise gehören in die **Kommentare**, zu einem Ticket oder zum ganzen Vorgang. Kommentieren dürfen alle, die ihn lesen können, auch aus einem anderen Team. Erledigte Tickets lassen sich nicht mehr ändern.

Eine Aufgabe erscheint erst als Ticket, wenn sie an der Reihe ist. Vorher steht sie beim Vorgang als «Geplant».

## Den Ablauf ansehen

Die Seite eines Vorgangs zeigt alle Schritte als Grafik. Grün ist erledigt, Orange ist offen, Rot ist fehlgeschlagen,
gestrichelt ist nicht nötig.

- **Bewegen:** mit der Maus ziehen, scrollen oder die Pfeiltasten verwenden. Auf dem Tablet wischen.
- **Vergrössern:** mit «+» und «−» oder mit `Ctrl` und dem Mausrad.
- **Ticket öffnen:** auf das Kästchen klicken. Tickets anderer Teams können Sie ansehen, aber nicht ändern.
- **Animation:** Beim Öffnen läuft der Weg des Vorgangs einmal von Anfang an ab.

## Mein Profil

Wählen Sie oben rechts Ihren Namen. Dort wechseln Sie zwischen **Hell**, **Dunkel** und **System** und öffnen **Mein Profil**:

- **Übersicht:** Ihre Daten und woher sie stammen.
- **Bild:** Ihre Initialen, eine eigene PNG- oder JPEG-Datei oder Gravatar, falls die Administration es erlaubt. Den Ausschnitt wählen Sie mit den drei Reglern.
- **Darstellung:** hell oder dunkel sowie die Animationen im Ablauf. Beides gilt für diesen Browser. Die Sprache Ihrer Seiten und E-Mails gilt für Ihr Konto.
- **Sicherheit:** Passwort eines lokalen Kontos ändern, aktive Sitzungen ansehen, alle anderen Sitzungen abmelden.
- **API-Tokens:** für eigene Skripte. Ein Token hat nie mehr Rechte als Sie. Siehe [Ein Token erstellen](api.md#ein-token-erstellen).

## HR

- **Eintritt starten:** «Neues Onboarding» wählen und alle Stammdaten erfassen. Sie werden nur hier eingegeben. Die IBAN darf fehlen.
- **Austritt starten:** «Neues Offboarding» wählen, dann Person, Austrittsdatum und letzten Arbeitstag. Der letzte Arbeitstag kann wegen Ferien vor dem Austrittsdatum liegen.
- Startet ein Skript einen Vorgang mit fehlenden Angaben, erhalten Sie das Ticket «Stammdaten einmalig erfassen».
- **Mit einem Formular starten**, falls die IT es [eingerichtet hat](power-automate.md): das Microsoft-Formular ausfüllen. Einige Minuten später erhalten Sie ein Ticket mit den Antworten. Bevor Sie es abschliessen, geschieht mit keinem Konto etwas. Wurde das Formular nicht angenommen, erhalten Sie eine E-Mail.
- «IBAN ungültig – bitte prüfen» bedeutet: Finanzen hat ein Ticket zur Korrektur. Alles andere läuft weiter.

## Fachabteilung (Vorgesetzte)

- **Rollenprofil wählen**: Es bestimmt Rechte, Software und Zutritte. Zehn Arbeitstage vor dem Eintritt geht eine Erinnerung an Sie, mit HR in Kopie.
- Profile mit Werkstatt- oder Hochvoltzutritt sind nur für die Entwicklung wählbar.
- **Einführungsperson bestimmen**: Diese Person erhält am ersten Arbeitstag das Ticket für die Begrüssung.

## Entwicklung

- **Geheimhaltungsvereinbarung**: Datum der Unterschrift erfassen.
- **Hochvolt-Sicherheitsunterweisung**: erst bestätigen, wenn sie stattgefunden hat. Ohne sie gibt es weder Badge-Zutritt noch AD-Gruppen für Werkstatt und Hochvolt.

## IT

- **Konten und Rechte** legt das System selbst an. Schlägt das fehl, erhalten Sie ein Ticket mit der Ursache. Ursache beheben, dann **Erneut versuchen**.
- **Lieferung eingetroffen**: Modell und Seriennummer jedes Geräts erfassen, wie sie auf dem Gerät stehen.
- **Geräte personalisieren**: «Initialpasswort einmalig anzeigen» zeigt das Passwort **genau einmal**. Geht es verloren, im AD ein neues setzen.
- **Austritt:** Das System sperrt das Konto am letzten Arbeitstag um 17:00. Danach nehmen Sie die aufgeführten Geräte zurück.

Es gibt keinen Exchange-Server. «Mailbox» bedeutet hier nur, dass die E-Mail-Adresse im AD eingetragen ist.

## Hausdienst

- **Badge programmieren**: Das Ticket erscheint im nächsten Zeitfenster (Arbeitstag, 07:00–09:30). Die Zutritte genau so von Hand am Badge-Rechner eingeben.
- **Kaffeeguthaben und Arbeitsplatz**: Arbeitsplatz eintragen.
- **Austritt:** zuerst das Ablaufdatum des Badges setzen, am letzten Arbeitstag Badge einziehen und Arbeitsplatz freigeben.

## Finanzen

- **Kostenstelle zuweisen** und **Budget freigeben**. Nach der Freigabe wird automatisch bestellt.
- **IBAN erhalten**: Die IBAN fehlt oder ist falsch. Nummer klären und eintragen. Die Prüfung erkennt Tippfehler, aber nicht, ob das Konto existiert.
- **Lohn- und Spesenkonto**: im ERP eröffnen und hier bestätigen.
- **Austritt:** Schlussabrechnung erstellen und Spesenkonto schliessen.

## Audit-Nachweis

Nach einem Austritt zeigt der Vorgang den Link «Nachweis öffnen». Er belegt, wann das Konto gesperrt wurde, welche
Gruppen entfernt wurden und was danach im AD stand. **Drucken** erzeugt ein Papier oder PDF.

![Audit-Nachweis](../images/audit-record.png)
