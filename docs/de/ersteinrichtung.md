# Ersteinrichtung

Verbindlich ist die englische Fassung: [first-run-setup.md](../first-run-setup.md)

Solange eine Installation keinen Administrator hat, zeigt das Programm nur diese Anleitung. Sie dauert etwa zehn Minuten.
Ohne Server lässt sie sich mit `surrwerk-tickets.exe --demo --setup` ansehen. Die Bilder zeigen die englische Oberfläche.

- Jeder Schritt wird verschlüsselt in der Datenbank gespeichert. Ein Neustart verliert nichts.
- **Vor dem letzten Schritt wird nichts wirksam.**
- Zurückgehen ist jederzeit möglich. Active Directory, Abteilungen und Benutzer lassen sich überspringen und später in der
  **Administration** nachholen.

## Beginnen

![Einmalcode eingeben](../images/setup/code.png)

Die Anleitung öffnet sich nur in einem Browser **auf dem Server selbst** und verlangt einen Einmalcode. `install.ps1` öffnet
die Seite mit dem ausgefüllten Code. Sonst finden ihn Administratoren des Servers in
`C:\ProgramData\SurrwerkTickets\setup-code.txt`.

Jeder Code gilt einmal, danach steht der nächste in der Datei. Wer den Browser mittendrin schliesst, macht mit dem neuen Code
weiter. Am Schluss löscht das Programm die Datei.

## Schritte

### 1. Willkommen

![Willkommen](../images/setup/welcome.png)

Zeigt, was das Installationsprogramm bereits konfiguriert hat.

### 2. Administrator

![Administrator](../images/setup/administrator.png)

Ein lokales Konto, das auch funktioniert, wenn Active Directory ausfällt. Das Passwort ist endgültig und wird nur einmal
eingegeben: mit **Anzeigen** kontrollieren oder mit **Passwort erzeugen** und **Kopieren** übernehmen. Der Entwurf enthält nur
seinen Hash.

### 3. Passwortregeln

![Passwortregeln](../images/setup/passwords.png)

Für alle lokalen Konten. Sie stehen danach in `config.toml`, siehe [konfiguration.md](konfiguration.md).

### 4. Active Directory

![Active Directory](../images/setup/directory.png)

Verbinden oder nur simulieren. **Verbindung testen** ändert nichts im Verzeichnis. Werte des Installationsprogramms erscheinen
als «Bereits konfiguriert» und lassen sich ändern.

### 5. Abteilungen

![Abteilungen](../images/setup/departments.png)

Die Vorschläge stammen aus dem Prozess. Markieren Sie die Abteilungen, die zur Entwicklung gehören: Ihre neuen Mitarbeitenden
brauchen vor dem Zutritt zur Werkstatt die Hochvolt-Schulung.

### 6. Benutzer und Rollen

![Benutzer und Rollen](../images/setup/people.png)

Mehrere Benutzer auf einmal, von Hand eingegeben oder in Active Directory gesucht. Neue lokale Benutzer erhalten ein
Einmalpasswort.

### 7. Prüfen

![Prüfen](../images/setup/check.png)

Zeigt alles, was eingerichtet wird, die Änderung von `config.toml` und Warnungen, zum Beispiel zu einer Rolle ohne Benutzer.
Erst **Jetzt einrichten** macht alles wirksam.

### 8. Fertig

![Fertig](../images/setup/done.png)

Sie sind angemeldet. Die Einmalpasswörter erscheinen **nur auf dieser Seite**. Drei Links zeigen, wie es weitergeht, und
**Meine Tickets** zeigt fünf kurze Hinweise, bis Sie sie schliessen.

## Anleitung erneut öffnen

**Administration → Ersteinrichtung** zeigt die aktuellen Werte und setzt nichts zurück. Nur Administratoren können sie öffnen. Der
Einrichtungsmodus selbst kommt nie wieder, auch wenn alle Administratoren deaktiviert sind. Dann hilft auf dem Server:

```powershell
& "$env:ProgramFiles\SurrwerkTickets\surrwerk-tickets.exe" --create-admin admin
```

Wer so schon vor der Einrichtung einen Administrator anlegt, beendet damit ebenfalls den Einrichtungsmodus.

## Wenn etwas nicht klappt

| Problem | Lösung |
|---|---|
| «Die Einrichtung ist nur auf dem Server selbst möglich» | Seite in einem Browser auf dem Server öffnen, nicht von einem anderen Computer |
| Der Code wird abgelehnt | Datei nochmals lesen. Darin steht immer der aktuelle Code. |
| «Die Installation ist noch nicht abgeschlossen» | `config.toml` fehlt. `install.ps1` ausführen; danach geht die Seite zur Einrichtung über |
| Die Konfigurationsdatei konnte nicht geschrieben werden | Das Dienstkonto braucht Schreibrechte auf `C:\ProgramData\SurrwerkTickets`. Es wurde nichts eingerichtet; danach nochmals versuchen |
