# Vorgänge mit Microsoft Forms und Power Automate starten

> Deutsche Fassung von [power-automate.md](../power-automate.md). Verbindlich ist die englische Fassung. Beschriftungen dieser Anwendung stehen so da, wie sie die deutsche Oberfläche zeigt. Die Formulare und die Microsoft-Produkte sind englisch beschrieben.

HR füllt ein Formular aus, und im Ticketsystem startet ein Eintritt oder Austritt. HR bestätigt die Angaben danach dort. Ein Formular
erstellt oder sperrt also nie selbst ein Konto.

> **Nicht mit einem echten Tenant getestet.** Das Skript wurde mit einer simulierten SharePoint-Liste getestet, die Flows liefen nicht. Bezeichnungen
> bei Microsoft können abweichen. Nach dem Einrichten die [Checkliste](#checkliste-für-einen-echten-tenant) durchgehen.

## Variante wählen

Power Automate läuft in der Cloud und erreicht keinen Server im internen Netz.

```text
A  Formular → Flow → Custom Connector → Datengateway (zweiter Computer) → API
B  Formular → Flow → SharePoint-Liste ← Skript im internen Netz → API
```

| | A: Datengateway | B: Abholung durch Skript (**empfohlen**) |
|---|---|---|
| Zweiter Computer | Ja. Microsoft unterstützt das Gateway nicht auf einem Domänencontroller, und dieser Server ist einer | Nein |
| Eingehende Verbindung aus dem Internet | Nein | Nein |
| Startet den Vorgang | Sofort | Beim nächsten Lauf, zum Beispiel alle 5 Minuten |
| Lizenz | Eine Premium-Lizenz von Power Automate für Custom Connector und Gateway | Nur Standard-Connectors: Forms, SharePoint, Outlook. Aktuelle Bedingungen prüfen |

**Den Server dafür nie zum Internet öffnen.** Er ist der Domänencontroller: Wer ihn übernimmt, kontrolliert alle Konten und Computer der
Domäne. Beide Varianten brauchen nur ausgehende Verbindungen.

## 1. Dienst-Token

**Administration** → **API-Tokens** → **Token erstellen** → Vorlage **Microsoft Forms und Power Automate**. Sie enthält bereits:

- Berechtigung: nur **Vorgänge starten** (`cases:create`)
- **Bestätigung durch HR für neue Vorgänge verlangen: ein.** Sonst könnte ein falsches Formular ein Konto sperren.

Selbst ergänzen:

- Ein Ende, zum Beispiel ein Jahr. Sieben Tage vorher erhält die Administration einen Hinweis.
- Variante B: nur die Adresse des Computers erlauben, der das Skript ausführt (`127.0.0.1` und `::1` auf dem Server selbst)

Das Token wird einmal angezeigt. Es gehört nicht in E-Mails, Chats oder Skripte. Vor dem Ablauf das Token öffnen
und **Neuer Wert** wählen. Der alte Wert kann noch bis zu 24 Stunden gelten, damit Zeit zum Speichern des neuen bleibt.

## 2. Formulare

Beide Formulare in [Microsoft Forms](https://forms.office.com/) **als Gruppenformulare der HR-Gruppe** erstellen, damit sie keiner Einzelperson gehören.
Unter **Einstellungen** **Specific people in my organization** wählen und die HR-Gruppe eintragen. Nie «Anyone can respond» wählen.
**Record name** einschalten.

**Nicht nach der IBAN fragen.** Sie läge sonst unnötig in mehreren Cloud-Diensten. Finanzen erhält ein Ticket und trägt sie ein.

### Formular «New employee»

| Frage | Typ | Pflicht | Erlaubte Werte | API-Feld |
|---|---|---|---|---|
| First name | Text | Ja | | `firstName` |
| Last name | Text | Ja | | `lastName` |
| Start date | Datum | Ja | Ab heute | `entryDate` |
| Function | Text | Ja | | `function` |
| Department | Auswahl | Ja | Die Namen aus Administration → Abteilungen | `department` |
| Login name of the supervisor | Auswahl | Ja | Zum Beispiel `hans.meier`, `petra.wolf` | `supervisor` |
| Workload in per cent | Auswahl | Ja | 100, 80, 60, 50, 40 | `workload` |
| Location | Auswahl | Ja | Die Namen aus Administration → Standorte | `location` |

### Formular «Employee leaves»

| Frage | Typ | Pflicht | Erlaubte Werte | API-Feld |
|---|---|---|---|---|
| Login name of the employee | Text | Ja | Zum Beispiel `lea.mueller` | `login` |
| Exit date | Datum | Ja | Ende des Vertrags | `exitDate` |
| Last working day | Datum | Ja | Nicht nach dem Austrittsdatum | `lastWorkDay` |

Auswahlwerte müssen genau wie in der Administration geschrieben sein. Das Formular anpassen, wenn sich Abteilungen, Standorte oder Vorgesetzte ändern.

## Variante B: Abholung durch Skript

### 3. SharePoint-Liste

Eine SharePoint-Site erstellen, die nur HR öffnen kann, und darin die Liste **HR requests**. Die Spalten genau so benennen, weil das Skript
diese Namen verwendet:

| Spalte | Typ |
|---|---|
| `RequestType` | Auswahl: `Onboarding`, `Offboarding` |
| `Status` | Auswahl: `New`, `Sending`, `Done`, `Exists`, `Error`; Standard `New` |
| `FirstName`, `LastName`, `JobFunction`, `Department`, `Supervisor`, `Workload`, `Location`, `EntryDate` | Eine Textzeile, nicht Pflicht |
| `Login`, `ExitDate`, `LastWorkDay` | Eine Textzeile, nicht Pflicht |
| `CaseNumber` | Eine Textzeile |
| `Result` | Mehrere Textzeilen, **Nur-Text** |

- **Datumsangaben sind absichtlich Text.** Eine Datumsspalte speichert Mitternacht in der Zeitzone der Site, daraus kann der Vortag werden.
- **List settings** → **Indexed columns**: `Status` hinzufügen. Microsoft Graph kann den Filter sonst ablehnen.
- Die Liste enthält Personendaten. Erledigte Einträge regelmässig löschen, zum Beispiel nach 30 Tagen.

### 4. Zwei Flows, die die Liste füllen

In [Power Automate](https://make.powerautomate.com/): **Create** → **Automated cloud flow**. Ein Flow pro Formular:

1. Trigger **When a new response is submitted** (Microsoft Forms). *Form Id*: das Formular. Ein Gruppenformular fehlt in der Liste: **Enter custom value** wählen und den Teil nach `id=` aus seiner Adresse einfügen.
2. Aktion **Get response details** (Microsoft Forms). *Form Id*: gleich. *Response Id*: `Response Id` aus dem Trigger.
3. Aktion **Create item** (SharePoint). *Site Address* und *List Name*: die Liste. Die Spalten mit den Antworten füllen:

   | Spalte | Wert bei «New employee» |
   |---|---|
   | `Title` | Ausdruck `concat(outputs('Get_response_details')?['body/responder'], ' ', utcNow('yyyy-MM-dd HH:mm'))` |
   | `RequestType` | `Onboarding` |
   | `Status` | `New` |
   | `EntryDate` | Ausdruck `formatDateTime(<Antwort Start date>, 'yyyy-MM-dd')` |
   | `Workload` | Die Antwort, ohne Prozentzeichen |
   | Alle anderen | Die passende Antwort |

   Bei «Employee leaves»: `RequestType` = `Offboarding`, `Login` sowie `ExitDate` und `LastWorkDay` mit dem gleichen Datumsausdruck.
   `<Antwort …>` einfügen: bei geöffnetem Ausdruck die Antwort unter **Dynamic content** wählen.

### 5. Ein Flow, der HR informiert

1. Trigger **When an item is created or modified** (SharePoint) auf der Liste.
2. **Condition**: `Status Value` ist gleich `Error` **oder** `Status Value` ist gleich `Exists`.
3. Wenn ja: **Send an email (V2)** (Office 365 Outlook) an das HR-Postfach, mit `Result`, `CaseNumber` und `Link to item`.

Ein zweiter Flow findet Anfragen, die niemand abholt: **Recurrence** jede Stunde → **Get items** mit der Filterabfrage
`Status eq 'New' and Created lt '@{addHours(utcNow(), -1)}'` → **Condition** `length(outputs('Get_items')?['body/value'])` ist grösser als `0` →
**Send an email (V2)** an HR und IT.

### 6. App-Registrierung für das Skript

Das Skript meldet sich mit einem Zertifikat an und erhält Zugriff **nur auf diese eine Site**.

1. Auf dem Computer, der das Skript ausführt, als Administrator:

   ```powershell
   $certificate = New-SelfSignedCertificate -Subject 'CN=Surrwerk Forms import' -CertStoreLocation Cert:\LocalMachine\My `
       -KeyExportPolicy NonExportable -NotAfter (Get-Date).AddYears(1)
   Export-Certificate -Cert $certificate -FilePath .\forms-import.cer
   $certificate.Thumbprint
   Install-Module Microsoft.Graph.Authentication -Scope AllUsers
   ```

2. [Microsoft Entra Admin Center](https://entra.microsoft.com/) → **App registrations** → **New registration**, ein Mandant, keine Umleitungsadresse.
   Anwendungs-ID und Mandanten-ID notieren.
3. **Certificates & secrets** → **Certificates** → `forms-import.cer` hochladen. Kein Client Secret erstellen.
4. **API permissions** → **Microsoft Graph** → **Application permissions** → `Sites.Selected` → **Grant admin consent**. Das allein öffnet noch keine Site.
5. Ein Administrator gibt der App Zugriff auf die Site. Dafür braucht die Person, nicht die App, einmalig `Sites.FullControl.All`:

   ```powershell
   Connect-MgGraph -Scopes Sites.FullControl.All
   $site = Invoke-MgGraphRequest -Uri 'v1.0/sites/<Tenant>.sharepoint.com:/sites/<Name der Site>'
   $site.id
   $body = @{ roles = @('write'); grantedToIdentities = @(@{ application = @{ id = '<Anwendungs-ID>'; displayName = 'Surrwerk Forms import' } }) }
   Invoke-MgGraphRequest -Method POST -Uri "v1.0/sites/$($site.id)/permissions" -Body ($body | ConvertTo-Json -Depth 5) -ContentType 'application/json'
   ```

### 7. Geplante Aufgabe

Das Skript läuft auf dem Server oder auf einem anderen Computer der Domäne. Ein eigenes Konto **ohne Administratorrechte** verwenden, hier
`SURRWERK\svc-forms`. Es braucht das Recht **Log on as a batch job**, das gewöhnliche Konten auf einem Domänencontroller nicht haben, und Lesezugriff
auf den privaten Schlüssel: `certlm.msc` → das Zertifikat → **All Tasks** → **Manage Private Keys**.

Als Administrator im Ordner mit den Skripten:

```powershell
$file = 'C:\ProgramData\SurrwerkForms\token.bin'
./Import-FormsRequests.ps1 -SaveToken -TokenPath $file -Account SURRWERK\svc-forms

# Zuerst ansehen, was geschehen würde:
$options = @{ TenantId = '<Mandanten-ID>'; ClientId = '<Anwendungs-ID>'; CertificateThumbprint = '<Fingerabdruck>'
    SiteId = '<ID der Site>'; TokenPath = $file; BaseUrl = 'https://srv01.surrwerk.local:8443' }
./Import-FormsRequests.ps1 @options -WhatIf
```

Die Token-Datei ist für diesen Computer verschlüsselt, und nur Administratoren und das Konto können sie lesen. Danach die Aufgabe erstellen:

```powershell
$arguments = "-NoProfile -File `"$PWD\Import-FormsRequests.ps1`" " + (($options.GetEnumerator() | ForEach-Object { "-$($_.Key) `"$($_.Value)`"" }) -join ' ')
$action = New-ScheduledTaskAction -Execute (Get-Command pwsh).Source -Argument $arguments
$trigger = New-ScheduledTaskTrigger -Once -At (Get-Date) -RepetitionInterval (New-TimeSpan -Minutes 5)
$settings = New-ScheduledTaskSettingsSet -MultipleInstances IgnoreNew -ExecutionTimeLimit (New-TimeSpan -Minutes 4)
$account = Get-Credential SURRWERK\svc-forms
Register-ScheduledTask 'Surrwerk Forms import' -Action $action -Trigger $trigger -Settings $settings `
    -User $account.UserName -Password $account.GetNetworkCredential().Password
```

Der Computer muss dem Zertifikat des Ticketsystems vertrauen, siehe [HTTPS](admin.md#https).

## Variante A: Datengateway

1. Das **On-premises data gateway** (Standardmodus) auf einem zweiten Windows-Computer installieren, der immer läuft, nie auf dem Domänencontroller. Anmelden und
   registrieren. Der Computer muss das Ticketsystem erreichen und dessen Zertifikat vertrauen.
2. Power Automate → **Custom connectors** → **New custom connector** → **Import an OpenAPI file** →
   [`connector.swagger.json`](../connector.swagger.json). Power Automate nimmt nur OpenAPI 2.0 an, darum wird diese Datei aus der Beschreibung der API erzeugt.
   Ein Test prüft, ob beide übereinstimmen. Die IBAN fehlt darin.
3. **General**: **Connect via on-premises data gateway** einschalten und als Host den eigenen Server eintragen, z. B. `srv01.surrwerk.local:8443`.
   **Sicherheit**: API key, Header `Authorization`.
4. **Create connector** → **Test** → **New connection**: als Schlüssel `Bearer swt_…` eingeben und das Gateway wählen. Das Token liegt in der Verbindung. Diese nicht teilen.
5. Ein Flow pro Formular: Trigger und **Get response details** wie in Schritt 4 von Variante B, danach **Start an onboarding** oder **Start an offboarding** des Connectors:

   | Feld | Wert |
   |---|---|
   | `entryDate`, `exitDate`, `lastWorkDay` | Ausdruck `formatDateTime(<Antwort>, 'yyyy-MM-dd')` |
   | `workload` | Ausdruck `int(<Antwort>)` |
   | Alle anderen | Die passende Antwort |

6. In den **Einstellungen** dieser Aktion **Secure inputs** und **Secure outputs** einschalten. Der Verlauf des Flows zeigt dann keine Personendaten.
7. Danach **Send an email (V2)** an HR anfügen. Unter **Configure run after** **has failed** und **has timed out** wählen. Text: «The request of
   `Responders' Email` was not accepted. Please look at it in the ticket system.» Mit Secure outputs steht die Meldung der API in der E-Mail nicht zur Verfügung.

## Was bei Problemen geschieht

| Fall | Variante B | Variante A |
|---|---|---|
| Eintritt mit fehlendem oder unbekanntem Wert, zum Beispiel der Abteilung | Der Vorgang startet. HR ergänzt den Wert im Ticket | Gleich |
| Kein Name, falsches Format oder unbekannte Person: `400`, `404`, `422` | Status `Error` mit dem Grund. HR korrigiert den Eintrag und setzt den Status auf `New` | E-Mail an HR, die den Vorgang von Hand startet |
| Es läuft schon ein Vorgang, `409` | Status `Exists` mit dessen Nummer. Nichts startet doppelt | E-Mail an HR |
| Token ungültig oder abgelaufen, `401` | Alle Einträge warten. `Result` zeigt den Grund, HR und IT erhalten die stündliche E-Mail | E-Mail an HR für jede Anfrage |
| Server oder Netz nicht erreichbar | Gleich. Der nächste Lauf macht weiter | Power Automate versucht es einige Male, dann E-Mail an HR |
| Skript unterbrochen | Status `Sending`. Der nächste Lauf sendet nochmals und erhält mit `409` die bestehende Nummer | – |

`Exists` kann auch zwei Personen mit gleichem Namen und Startdatum bedeuten. HR startet den zweiten Vorgang dann von Hand.

## Beispiel mit erfundenen Daten

**Formularantwort:** Lea Müller, 1. Februar 2027, Administrative assistant, Finance, `hans.meier`, 80, Headquarters

**Anfrage**

```json
{"firstName": "Lea", "lastName": "Müller", "entryDate": "2027-02-01", "function": "Administrative assistant",
 "department": "Finance", "supervisor": "hans.meier", "workload": 80, "location": "Headquarters"}
```

**Antwort**, Status `201`

```json
{"caseNumber": "EIN-2027-0001", "personnelNumber": "", "status": "running",
 "url": "https://srv01.surrwerk.local:8443/cases/EIN-2027-0001", "warnings": ["HR must confirm the data before the case continues"]}
```

**Ergebnis:** Vorgang `EIN-2027-0001` (die Personalnummer folgt nach der Bestätigung) mit dem offenen, bereits ausgefüllten Ticket «Stammdaten einmalig erfassen» für HR. Sobald HR es abschliesst, läuft der Prozess weiter.
Finanzen erhält ein Ticket für die fehlende IBAN.

## Fehlersuche

| Status | Bedeutung | Lösung |
|---|---|---|
| `400` | Die Anfrage hat das falsche Format | Spaltennamen und Datumsformat `yyyy-MM-dd` prüfen |
| `401` | Token fehlt, ist falsch, widerrufen, abgelaufen oder gilt nicht für diese Adresse | Den Grund nennt das Protokoll. Neues Token erstellen und mit `-SaveToken` speichern. Variante A: Der Schlüssel muss mit `Bearer ` beginnen |
| `403` | Dem Token fehlt `cases:create`, oder die Einstellungen der API erlauben die Adresse nicht | Das Token in der Administration mit Schritt 1 vergleichen |
| `404` | Der Login-Name der Person ist unbekannt | Mit dem Vorgang des Eintritts vergleichen |
| `409` | Für diese Person läuft schon ein Vorgang | Den Vorgang mit der Nummer aus der Meldung öffnen |
| `422` | Ein Wert ist falsch oder fehlt | Die Meldung nennt das Feld |

| Problem des Skripts | Lösung |
|---|---|
| «The requests cannot be read … Access denied» | Schritt 6.5 wiederholen. Die Zustimmung zu `Sites.Selected` allein genügt nicht |
| Zertifikat nicht gefunden oder Schlüssel nicht lesbar | Fingerabdruck ohne Leerzeichen; Lesezugriff des Kontos auf den privaten Schlüssel |
| Der Filter wird abgelehnt | Die Spalte `Status` indexieren |
| Von Hand geht es, als Aufgabe nicht | Recht **Log on as a batch job**, Zugriff auf den Skriptordner und das Modul für alle Benutzer installiert |

## Checkliste für einen echten Tenant

- [ ] Wer nicht zur HR-Gruppe gehört, kann die Formulare nicht öffnen
- [ ] Eine Antwort erscheint in der Liste mit Status `New` und richtigem Datum
- [ ] `-WhatIf` zeigt den Eintrag und ändert nichts
- [ ] Nach dem nächsten Lauf ist der Status `Done`, und das Ticket für HR ist offen und ausgefüllt
- [ ] Die gleiche Antwort nochmals ergibt `Exists` mit derselben Nummer
- [ ] Ein unbekannter Login-Name in «Employee leaves» ergibt `Error` und eine E-Mail an HR. Nach Korrektur und `New` startet der Vorgang
- [ ] Bei gestopptem Ticketsystem bleibt der Eintrag auf `New`, und der Vorgang startet nach dem Neustart
- [ ] Die App-Registrierung kann keine andere SharePoint-Site öffnen
- [ ] Ein Austritt aus dem Formular sperrt kein Konto, bevor HR ihn bestätigt hat
- [ ] Nur Variante A: Der Connector nimmt die Datei an, und der Verlauf des Flows zeigt keine Personendaten
