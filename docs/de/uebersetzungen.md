# Eine Sprache hinzufügen

> Deutsche Fassung. Verbindlich ist die [englische Fassung](../translations.md).

Surrwerk Tickets lässt sich ohne Programmieren übersetzen. Es braucht das installierte Programm, einen Texteditor wie den Editor von
Windows und Zeit: Es sind etwa 1000 meist kurze Texte. Sie können jederzeit aufhören. Was noch nicht übersetzt ist, erscheint auf Englisch.

Diese Seite folgt einem Beispiel von Anfang bis Ende: **Französisch** mit dem Code `fr`. Für eine andere Sprache ersetzen Sie `fr`
durch ihren Code, etwa `it` für Italienisch oder `pt-BR` für brasilianisches Portugiesisch.

## 1. Datei erstellen

Öffnen Sie PowerShell in einem Ordner Ihrer Wahl, zum Beispiel `Dokumente`:

```powershell
& "C:\Program Files\Surrwerk Tickets\surrwerk-tickets.exe" locale new fr
```

Im Ordner liegt nun `fr.toml`. Eine vorhandene Datei wird nie überschrieben.

## 2. Anfang der Datei ausfüllen

```toml
[language]
code = "fr"
name = "Français" # the name of the language in the language itself
direction = "ltr" # "rtl" for languages that are written from right to left
author = "Camille Martin"

[format]
date = "{day} {month_name} {year}"
time = "{hour2}:{minute}"
months = ["janv.", "févr.", "mars", "avr.", "mai", "juin", "juil.", "août", "sept.", "oct.", "nov.", "déc."]
```

`name` erscheint in der Liste der Sprachen. Mit diesem `[format]` sieht ein Datum so aus: `1 févr. 2027`. Die Kommentare in der Datei
nennen die Wörter in geschweiften Klammern, die möglich sind.

## 3. Übersetzen

Über jedem Eintrag steht der englische Text. Schreiben Sie die Übersetzung zwischen die Anführungszeichen und ändern Sie sonst nichts:

```toml
[common]
# "Save"
save = "Enregistrer"
```

Vier Dinge sind wichtig:

- **Wörter in geschweiften Klammern füllt das Programm aus.** Sie bleiben genau gleich, dürfen im Satz aber an einer anderen Stelle stehen:

  ```toml
  # "Ticket {{.number}} is done"
  example = "Le ticket {{.number}} est terminé"
  ```

- **Manche Texte haben mehrere Formen**, weil Sprachen verschieden zählen. Füllen Sie alle aus:

  ```toml
  # { one = "{{.count}} case", other = "{{.count}} cases" }
  count = { one = "{{.count}} dossier", other = "{{.count}} dossiers" }
  ```

- **Ein gerades Anführungszeichen im Text** braucht einen umgekehrten Schrägstrich: `\"`. « » und “ ” brauchen keinen.
- **Das Wort IBAN bleibt.** An diesem Wort erkennt das Programm Zeilen über das Bankkonto und verbirgt sie vor anderen Teams.

HTML wirkt nicht: `<b>` erscheint als `<b>`.

Speichern Sie die Datei als UTF-8. Der Editor von Windows macht das von selbst.

## 4. Datei prüfen

Im gleichen Ordner:

```powershell
& "C:\Program Files\Surrwerk Tickets\surrwerk-tickets.exe" locale check fr
```

Die Antwort nennt jedes Problem und endet mit einer Zusammenfassung:

```text
faulty: cases.count needs the placeholders [count], but has [number]
missing: common.save
unknown: common.sav
fr.toml
Français (fr) by Camille Martin: 987 of 989 texts can be used
1 missing, 1 unknown, 1 faulty
```

| Wort | Bedeutung | Was tun? |
|---|---|---|
| missing | noch nicht übersetzt, das Programm zeigt Englisch | übersetzen oder für später stehen lassen |
| unknown | das Programm kennt keinen Text mit diesem Namen | wohl ein Tippfehler im Namen links von `=` |
| faulty | ein Wort in Klammern oder eine Form stimmt nicht, das Programm zeigt Englisch | mit dem englischen Text darüber vergleichen |

Lässt sich die ganze Datei nicht lesen, nennt die Meldung die Zeile. Meist fehlt dort ein Anführungszeichen.

## 5. Installieren

1. Kopieren Sie `fr.toml` nach `C:\ProgramData\SurrwerkTickets\locales`. Erstellen Sie den Ordner, falls er fehlt. Dazu braucht es
   Administratorrechte.
2. Starten Sie den Dienst neu: `Restart-Service SurrwerkTickets`

Eine fehlerhafte Datei kann das Programm nicht aufhalten. Es schreibt das Problem ins Protokoll und startet ohne die Datei.

Ohne Server sehen Sie die Übersetzung im Demo-Modus: `surrwerk-tickets.exe --demo` liest den gleichen Ordner.

## 6. Auswählen

- **Für Sie selbst:** Ihr Name oben rechts → Profil → Darstellung → Sprache.
- **Für alle:** Administration → Sprache oder `language = "fr"` unter `[interface]` in `config.toml`.

Wer nichts wählt, erhält die Sprache des Browsers, falls sie installiert ist, sonst die Sprache der Installation.

Auch einzelne Texte einer mitgelieferten Sprache lassen sich ändern. Dafür reicht eine Datei `de.toml` im Ordner mit den Teilen
`[language]` und `[format]` und nur den geänderten Texten.

## 7. Beitragen

Ist die Übersetzung im Projekt, erhalten sie alle mit der nächsten Version. Es braucht nur einen Browser und ein kostenloses Konto bei
[GitHub](https://github.com/).

1. Öffnen Sie den Ordner [`locales`](https://github.com/ItzEmoji/onboarding-surwerk/tree/main/locales) des Projekts.
2. Wählen Sie **Add file → Upload files**. GitHub bietet eine eigene Kopie des Projekts an («fork»). Nehmen Sie an.
3. Ziehen Sie `fr.toml` auf die Seite.
4. Schreiben Sie `feat(locales): add French` als Titel und wählen Sie **Propose changes**.
5. Wählen Sie **Create pull request**. Schreiben Sie dazu, wer die Sprache spricht und Fragen beantworten kann.

Tests prüfen die Datei wie in Schritt 4. Im Projekt muss eine Sprache **vollständig** sein: Ein fehlender Text ist dort ein Fehler. Ist
eine Prüfung rot, öffnen Sie sie und verbessern die Datei in Ihrer Kopie; die Prüfungen laufen dann erneut. Nimmt der Inhaber den Antrag an, gehört die
Sprache zur nächsten Version. Mit dem Beitrag erhält die Übersetzung die [Lizenz des Projekts](../../LICENSE.md).

Eine neue Version des Programms kann neue Texte bringen. `locale check fr` zeigt sie dann als fehlend an.

## Was nicht übersetzt wird

Protokolldatei, Installationsprogramm, Skripte, Beschreibung der API und ihre Fehlercodes sind immer englisch. Der Verlauf eines Vorgangs und das
Änderungsprotokoll behalten die Sprache, welche die Installation beim Schreiben der Zeile hatte. Namen von Abteilungen, Rollenprofilen und anderen
Stammdaten gehören Ihrer Firma.
