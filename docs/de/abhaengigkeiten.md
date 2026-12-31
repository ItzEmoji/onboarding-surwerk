# Abhängigkeiten

> Deutsche Fassung. Verbindlich ist die [englische Fassung](../dependencies.md).

Alle Lizenzen sind mit GPLv3 vereinbar.

## Im Programm enthalten

| Modul | Version | Lizenz | Zweck |
|---|---|---|---|
| github.com/go-sql-driver/mysql | 1.11.0 | MPL-2.0 | Datenbanktreiber |
| filippo.io/edwards25519 | 1.2.0 | BSD-3-Clause | vom Datenbanktreiber benötigt |
| github.com/BurntSushi/toml | 1.6.0 | MIT | Konfigurationsdatei |
| github.com/go-ldap/ldap/v3 | 3.4.15 | MIT | Active Directory über LDAPS |
| github.com/go-asn1-ber/asn1-ber | 1.5.8 | MIT | von go-ldap benötigt |
| github.com/Azure/go-ntlmssp | 0.1.1 | MIT | von go-ldap benötigt |
| github.com/google/uuid | 1.6.0 | BSD-3-Clause | von go-ldap benötigt |
| github.com/coreos/go-oidc/v3 | 3.22.0 | Apache-2.0 | Single Sign-on: Anbieter und ID-Tokens |
| github.com/go-jose/go-jose/v4 | 4.1.8 | Apache-2.0 | von go-oidc benötigt |
| golang.org/x/oauth2 | 0.38.0 | BSD-3-Clause | Single Sign-on: Authorization Code Flow |
| golang.org/x/crypto | 0.62.0 | BSD-3-Clause | bcrypt für Passwörter |
| golang.org/x/sys | 0.51.0 | BSD-3-Clause | Windows-Dienst |
| golang.org/x/text | 0.45.0 | BSD-3-Clause | Umlaute und Akzente in Anmeldenamen, Sprachcodes und Zahlen |
| github.com/nicksnyder/go-i18n/v2 | 2.7.0 | MIT | Sprachdateien mit Mehrzahlformen |
| github.com/prometheus/client_golang | 1.25.0 | Apache-2.0 | Metriken im Format von Prometheus |
| github.com/prometheus/client_model | 0.6.3 | Apache-2.0 | von client_golang benötigt |
| github.com/prometheus/common | 0.72.0 | Apache-2.0 | von client_golang benötigt |
| github.com/beorn7/perks | 1.0.1 | MIT | von client_golang benötigt |
| github.com/cespare/xxhash/v2 | 2.3.0 | MIT | von client_golang benötigt |
| github.com/munnerz/goautoneg | 2019-10-10 | BSD-3-Clause | von client_golang benötigt |
| google.golang.org/protobuf | 1.36.12 | BSD-3-Clause | von client_golang benötigt |

Dazu kommt die Schrift [Barlow](https://github.com/jpt/barlow) in `internal/web/static/fonts`, Lizenz SIL Open Font License 1.1
([OFL.txt](../../internal/web/static/fonts/OFL.txt)). Die Symbole sind selbst gezeichnet.

[Swagger UI](https://github.com/swagger-api/swagger-ui) 5.36.0 in `internal/web/static/swagger-ui-5.36.0` zeigt `/api/docs`. Die Lizenz
Apache License 2.0 passt zur GPLv3. Das [README](../../internal/web/static/swagger-ui-5.36.0/README.md) dort beschreibt, was geändert
wurde und wie man es aktualisiert.

## Nur für Tests

| Modul | Version | Lizenz | Zweck |
|---|---|---|---|
| github.com/getkin/kin-openapi | 0.154.0 | MIT | prüft die API-Beschreibung |
| github.com/go-openapi/jsonpointer | 0.22.5 | Apache-2.0 | von kin-openapi benötigt |
| github.com/go-openapi/swag/jsonname | 0.25.5 | Apache-2.0 | von kin-openapi benötigt |
| github.com/santhosh-tekuri/jsonschema/v6 | 6.0.3 | Apache-2.0 | von kin-openapi benötigt |
| go.yaml.in/yaml/v4 | 4.0.0 | Apache-2.0 | von kin-openapi benötigt |

## Nur für den Release

`tools/dist` verwendet [goversioninfo](https://github.com/josephspurrier/goversioninfo) 1.7.0 (MIT) für die Dateieigenschaften der
`.exe`. Es ist kein Teil des Programms und steht nicht in `go.mod`.

[WiX Toolset](https://wixtoolset.org) 7.0.1 (MS-RL) baut das MSI. Seine Releases verlangen die Zustimmung zur Vereinbarung über die «Open Source Maintenance Fee»;
die Projektdatei erklärt sie mit `AcceptEula`. Der Eigentümer hat am 31. Dezember 2026 zugestimmt. Das Projekt hat keinen Umsatz, deshalb ist nichts zu bezahlen.
Seine Bibliothek DTF (MS-RL) steckt im MSI, als Teil der Custom Action für die Deinstallation. Installiert wird sie nicht.

## Vom Installationsprogramm heruntergeladen

Sie sind nicht im Release enthalten. `installer/dependencies.json` enthält Version, offizielle Adresse und Prüfsumme jeder Datei.

| Programm | Version | Lizenz | Zweck |
|---|---|---|---|
| [MySQL Community Server](https://dev.mysql.com/downloads/mysql/8.4.html) | 8.4.11 (LTS) | GPL-2.0 | Datenbank |
| Microsoft Visual C++ Redistributable | 14.52.37029 | Microsoft-Software-Lizenzbedingungen | von MySQL benötigt |

Für eine neue Version alle Felder des Eintrags ändern. Der Job `installer (server)` lädt beide Dateien und prüft Prüfsumme und Signatur.

## Nach einer geänderten Abhängigkeit

`go generate ./internal/about` ausführen. Das Werkzeug sammelt die Module des Programms mit ihren Lizenztexten für die
About-Seite und das Release-Archiv. Ein Test schlägt fehl, wenn die Liste veraltet ist, und das Werkzeug hält bei einer
unbekannten Lizenz an. Danach diese Seite nachführen.
