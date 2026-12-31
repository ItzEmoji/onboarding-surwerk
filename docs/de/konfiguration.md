# Konfigurationsdatei

Englisch und massgebend: [../configuration.md](../configuration.md)

`C:\ProgramData\SurrwerkTickets\config.toml` enthält, was das Programm vor dem Öffnen der Datenbank braucht, und die
Passwortregeln. Alle anderen Einstellungen stehen in der Datenbank und werden unter **Administration** geändert, siehe
[admin.md](admin.md).

Die Datei enthält Zugangsdaten. Nur Administratoren und das Dienstkonto dürfen sie lesen.

## Ändern

| Weg | Wofür |
|---|---|
| **Administration → Datenbank** und **→ Passwortregeln** | Verbindung und Regeln, im Browser |
| `surrwerk-tickets.exe config set EINTRAG WERT` | jeden Eintrag |
| Texteditor | jeden Eintrag |

Die ersten beiden zeigen vor dem Speichern wie `git diff`, was sich ändert:

```diff
--- C:\ProgramData\SurrwerkTickets\config.toml
+++ C:\ProgramData\SurrwerkTickets\config.toml (new)
@@ -14,7 +14,7 @@
 [database]
 host = "127.0.0.1"
 port = 3306
 name = "surrwerk"
 user = "surrwerk_app"
-password = "******"
+password = "****** (changed)"
```

- Passwörter und Schlüssel sind nie sichtbar, nur dass sie sich ändern.
- Nur die betroffenen Zeilen ändern sich. Kommentare und Reihenfolge bleiben.
- Vor jeder Änderung bleibt die alte Datei daneben erhalten, zum Beispiel als `config.toml.20270201-143005.bak`. **Auch sie
  enthält das alte Passwort.** Löschen Sie alte Kopien, die Sie nicht mehr brauchen.
- Ein Wert, mit dem das Programm nicht starten könnte, wird abgelehnt.

```powershell
cd 'C:\Program Files\SurrwerkTickets'
.\surrwerk-tickets.exe config set log.level debug --dry-run    # zeigt die Änderung nur
.\surrwerk-tickets.exe config set log.level debug
Read-Host 'Passwort' -MaskInput | .\surrwerk-tickets.exe config set database.password -
Restart-Service SurrwerkTickets
```

Der Wert `-` wird von der Standardeingabe gelesen. Nehmen Sie das für Passwörter: Andere Programme können eine Befehlszeile
lesen. `-MaskInput` braucht PowerShell 7.1; bei älteren Versionen hilft die Seite in der Administration.

`settings import` liest Einstellungen der Datenbank als JSON-Objekt von der Standardeingabe, etwa
`{"ldap.simulation": "true"}`. Damit übergibt das Installationsprogramm seine Antworten.

`config set` nimmt auch mehrere Paare aus Schlüssel und Wert. `config get SCHLÜSSEL` zeigt einen Eintrag, aber keine Passwörter oder Schlüssel. `config check` meldet als
JSON, ob die Datei gültig ist, die Datenbank antwortet und Tabellen veraltet sind.

`config diff ALTE-DATEI NEUE-DATEI` vergleicht zwei Dateien auf dieselbe Weise, auch die `my.ini` von MySQL.

**Nach einer Änderung den Dienst neu starten.** Nur in der Administration geänderte Passwortregeln gelten sofort.

## Einträge

### `[server]`

| Eintrag | Bedeutung | Standard | Beispiel |
|---|---|---|---|
| `listen` | Adresse und Port. Ohne HTTPS sind nur Adressen des Servers selbst erlaubt. | `"127.0.0.1:8080"` | `":8443"` |
| `tls_cert` | Zertifikat als PEM-Datei | leer | `'C:\ProgramData\SurrwerkTickets\web.pem'` |
| `tls_key` | Privater Schlüssel dazu als PEM-Datei. Beide oder keinen setzen. | leer | `'C:\ProgramData\SurrwerkTickets\web.key'` |

### `[database]`

| Eintrag | Bedeutung | Standard | Beispiel |
|---|---|---|---|
| `host` | Server mit MySQL | `"127.0.0.1"` | `"db.surrwerk.ch"` |
| `port` | Port | `3306` | `3307` |
| `name` | Name der Datenbank | `"surrwerk"` | `"surrwerk"` |
| `user` | Benutzer der Datenbank, nötig | keiner | `"surrwerk_app"` |
| `password` | Sein Passwort | leer | |

### `[log]`

| Eintrag | Bedeutung | Standard | Beispiel |
|---|---|---|---|
| `level` | `debug`, `info`, `warn` oder `error` | `"info"` | `"debug"` |
| `path` | Protokolldatei. Ohne sie geht das Protokoll nur auf die Konsole. | leer | `'C:\ProgramData\SurrwerkTickets\surrwerk.log'` |

### `[security]`

| Eintrag | Bedeutung | Standard |
|---|---|---|
| `secret_key` | 32 Zufallsbytes in Base64, nötig. Verschlüsselt die Passwörter in der Datenbank. **Ohne denselben Schlüssel sind sie nicht mehr lesbar.** | keiner |

### `[interface]`

| Eintrag | Bedeutung | Standard | Beispiel |
|---|---|---|---|
| `language` | Sprache der Installation: der Code einer installierten Sprache. Eine Wahl in der Administration hat Vorrang. | `"en"` | `"de"` |

### `[password_policy]`

Für die Passwörter **lokaler Konten**. Neue Regeln gelten ab der nächsten Passwortänderung; bestehende Passwörter bleiben
gültig. Für Domänenkonten gelten die Regeln von Active Directory.

| Eintrag | Bedeutung | Standard |
|---|---|---|
| `min_length` | Mindestlänge, 8 bis 64. Mit weniger als 8 startet das Programm nicht. | `12` |
| `require_uppercase` | Ein Grossbuchstabe ist nötig | `false` |
| `require_lowercase` | Ein Kleinbuchstabe ist nötig | `false` |
| `require_digit` | Eine Ziffer ist nötig | `false` |
| `require_symbol` | Ein Sonderzeichen oder Leerzeichen ist nötig | `false` |
| `block_common` | Leicht zu erratende Passwörter wie `Password2027!` ablehnen | `true` |
| `block_username` | Passwörter mit dem Benutzernamen ablehnen | `true` |

Ein Passwort hat höchstens 72 Bytes. Länge schützt besser als Sonderzeichen, darum sind keine vorgeschrieben.
