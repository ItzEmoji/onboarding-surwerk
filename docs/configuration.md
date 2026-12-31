# Configuration file

German: [de/konfiguration.md](de/konfiguration.md)

`C:\ProgramData\SurrwerkTickets\config.toml` holds what the program needs before it can open the database, and the password
rules. All other settings are in the database and are changed under **Administration**, see [admin.md](admin.md).

The file contains credentials. Only administrators and the service account may read it.

## Changing it

| Way | For |
|---|---|
| **Administration → Database** and **→ Password rules** | The connection and the rules, in the browser |
| `surrwerk-tickets.exe config set KEY VALUE` | Every entry |
| A text editor | Every entry |

The first two show what will change before they save, in the way of `git diff`:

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

- Passwords and keys are never shown, only that they change.
- Only the affected lines change. Comments and the order stay.
- Before each change, the old file is kept next to it, for example as `config.toml.20270201-143005.bak`. **It contains the old
  password too.** Delete old copies that you no longer need.
- A value that the program could not start with is refused.

```powershell
cd 'C:\Program Files\SurrwerkTickets'
.\surrwerk-tickets.exe config set log.level debug --dry-run    # only shows the change
.\surrwerk-tickets.exe config set log.level debug
Read-Host 'Password' -MaskInput | .\surrwerk-tickets.exe config set database.password -
Restart-Service SurrwerkTickets
```

A value of `-` is read from the standard input. Use it for passwords: other programs can read a command line. `-MaskInput`
needs PowerShell 7.1; in older versions use the page in the administration.

`settings import` reads settings of the database as a JSON object from the standard input, such as `{"ldap.simulation": "true"}`.
The installer uses it to pass on its answers.

`config set` takes several pairs of key and value at once. `config get KEY` prints an entry, but no passwords or keys. `config check` tells as JSON whether
the file is valid, the database answers and tables are outdated.

`config diff OLD-FILE NEW-FILE` compares two files in the same way, also the `my.ini` of MySQL.

**Restart the service after a change.** Only password rules that were changed in the administration apply at once.

## Entries

### `[server]`

| Entry | Meaning | Default | Example |
|---|---|---|---|
| `listen` | Address and port. Without HTTPS, only addresses of the server itself are allowed. | `"127.0.0.1:8080"` | `":8443"` |
| `tls_cert` | Certificate as a PEM file | empty | `'C:\ProgramData\SurrwerkTickets\web.pem'` |
| `tls_key` | Its private key as a PEM file. Set both or none. | empty | `'C:\ProgramData\SurrwerkTickets\web.key'` |

### `[database]`

| Entry | Meaning | Default | Example |
|---|---|---|---|
| `host` | Server with MySQL | `"127.0.0.1"` | `"db.surrwerk.ch"` |
| `port` | Port | `3306` | `3307` |
| `name` | Name of the database | `"surrwerk"` | `"surrwerk"` |
| `user` | User of the database, required | none | `"surrwerk_app"` |
| `password` | Its password | empty | |

### `[log]`

| Entry | Meaning | Default | Example |
|---|---|---|---|
| `level` | `debug`, `info`, `warn` or `error` | `"info"` | `"debug"` |
| `path` | File for the log. Without it, the log only goes to the console. | empty | `'C:\ProgramData\SurrwerkTickets\surrwerk.log'` |

### `[security]`

| Entry | Meaning | Default |
|---|---|---|
| `secret_key` | 32 random bytes in Base64, required. Encrypts the passwords in the database. **Without the same key they cannot be read again.** | none |

### `[interface]`

| Entry | Meaning | Default | Example |
|---|---|---|---|
| `language` | Language of the installation: the code of an installed language. A choice in the administration comes first. | `"en"` | `"de"` |

### `[password_policy]`

For the passwords of **local accounts**. New rules apply to the next change of a password; existing passwords stay valid. For
domain accounts, the rules of Active Directory apply.

| Entry | Meaning | Default |
|---|---|---|
| `min_length` | Shortest length, from 8 to 64. The program does not start with less than 8. | `12` |
| `require_uppercase` | A capital letter is needed | `false` |
| `require_lowercase` | A small letter is needed | `false` |
| `require_digit` | A digit is needed | `false` |
| `require_symbol` | A symbol or a space is needed | `false` |
| `block_common` | Refuse passwords that are easy to guess, such as `Password2027!` | `true` |
| `block_username` | Refuse passwords that contain the user name | `true` |

A password can have at most 72 bytes. Length protects better than special characters, so none are required by default.
