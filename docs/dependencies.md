# Dependencies

All licences are compatible with GPLv3.

## Included in the program

| Module | Version | Licence | Purpose |
|---|---|---|---|
| github.com/go-sql-driver/mysql | 1.11.0 | MPL-2.0 | Database driver |
| filippo.io/edwards25519 | 1.2.0 | BSD-3-Clause | Needed by the database driver |
| github.com/BurntSushi/toml | 1.6.0 | MIT | Configuration file |
| github.com/go-ldap/ldap/v3 | 3.4.15 | MIT | Active Directory over LDAPS |
| github.com/go-asn1-ber/asn1-ber | 1.5.8 | MIT | Needed by go-ldap |
| github.com/Azure/go-ntlmssp | 0.1.1 | MIT | Needed by go-ldap |
| github.com/google/uuid | 1.6.0 | BSD-3-Clause | Needed by go-ldap |
| github.com/coreos/go-oidc/v3 | 3.22.0 | Apache-2.0 | Single sign-on: discovery and ID tokens |
| github.com/go-jose/go-jose/v4 | 4.1.8 | Apache-2.0 | Needed by go-oidc |
| golang.org/x/oauth2 | 0.38.0 | BSD-3-Clause | Single sign-on: authorization code flow |
| golang.org/x/crypto | 0.62.0 | BSD-3-Clause | bcrypt for passwords |
| golang.org/x/sys | 0.51.0 | BSD-3-Clause | Windows service |
| golang.org/x/text | 0.45.0 | BSD-3-Clause | Umlauts and accents in login names, language tags and numbers |
| github.com/nicksnyder/go-i18n/v2 | 2.7.0 | MIT | Language files with plural forms |
| github.com/prometheus/client_golang | 1.25.0 | Apache-2.0 | Metrics in the format of Prometheus |
| github.com/prometheus/client_model | 0.6.3 | Apache-2.0 | Needed by client_golang |
| github.com/prometheus/common | 0.72.0 | Apache-2.0 | Needed by client_golang |
| github.com/beorn7/perks | 1.0.1 | MIT | Needed by client_golang |
| github.com/cespare/xxhash/v2 | 2.3.0 | MIT | Needed by client_golang |
| github.com/munnerz/goautoneg | 2019-10-10 | BSD-3-Clause | Needed by client_golang |
| google.golang.org/protobuf | 1.36.12 | BSD-3-Clause | Needed by client_golang |

The font [Barlow](https://github.com/jpt/barlow) in `internal/web/static/fonts` has the SIL Open Font License 1.1
([OFL.txt](../internal/web/static/fonts/OFL.txt)). The icons were drawn for this project.

[Swagger UI](https://github.com/swagger-api/swagger-ui) 5.36.0 in `internal/web/static/swagger-ui-5.36.0` shows `/api/docs`. It has the
Apache License 2.0, which fits GPLv3. The [README](../internal/web/static/swagger-ui-5.36.0/README.md) there says what was changed and
how to update it.

## Only for tests

| Module | Version | Licence | Purpose |
|---|---|---|---|
| github.com/getkin/kin-openapi | 0.154.0 | MIT | Checks the API description |
| github.com/go-openapi/jsonpointer | 0.22.5 | Apache-2.0 | Needed by kin-openapi |
| github.com/go-openapi/swag/jsonname | 0.25.5 | Apache-2.0 | Needed by kin-openapi |
| github.com/santhosh-tekuri/jsonschema/v6 | 6.0.3 | Apache-2.0 | Needed by kin-openapi |
| go.yaml.in/yaml/v4 | 4.0.0 | Apache-2.0 | Needed by kin-openapi |

## Only for the release

`tools/dist` runs [goversioninfo](https://github.com/josephspurrier/goversioninfo) 1.7.0 (MIT) for the file properties of the `.exe`.
It is not part of the program and not in `go.mod`.

[WiX Toolset](https://wixtoolset.org) 7.0.1 (MS-RL) builds the MSI. Its releases need the acceptance of the Open Source Maintenance Fee agreement, which the
project file states with `AcceptEula`. The owner accepted it on 31 December 2026; the project has no revenue, so no fee is due.
Its library DTF (MS-RL) is inside the MSI, as part of the custom action for uninstalling. It is not installed.

## Downloaded by the installer

They are not in the release. `installer/dependencies.json` has the version, the official address and the checksum of each file.

| Program | Version | Licence | Purpose |
|---|---|---|---|
| [MySQL Community Server](https://dev.mysql.com/downloads/mysql/8.4.html) | 8.4.11 (LTS) | GPL-2.0 | Database |
| Microsoft Visual C++ Redistributable | 14.52.37029 | Microsoft Software License Terms | Needed by MySQL |

For a new version, change all fields of the entry. The job `installer (server)` downloads both files and checks the checksum and the signature.

## After a changed dependency

Run `go generate ./internal/about`. It collects the modules of the program with their licence texts for the About page and the
release archive. A test fails if the list is out of date, and the tool stops at a licence that it does not know. Then update this page.
