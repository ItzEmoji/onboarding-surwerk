# Decisions

Decisions with short reasons, the newest at the end. Later decisions can replace earlier ones.

| No. | Decision | Reason |
|---|---|---|
| 1 | The BPMN file is in `docs/bpmn/`. | The assignment asks for it; the conformance test reads it from there. |
| 2 | The case number is created at the start, the personnel number in `T_Nr`. | With incomplete data, the ticket `T_Stamm` already needs a case number. `T_Nr` records both numbers in the history. |
| 3 | The GitHub Actions `checkout` and `setup-go` run with v7 instead of v6. | v7 is current, and the assignment asks for current versions. |
| 4 | The licence file is still called `LICENSE.md`. | The assignment forbids changing or moving it. |
| 5 | Dependencies: `go-sql-driver/mysql` (database driver), `BurntSushi/toml` (configuration), `kin-openapi` (only in tests, checks the API description). | One maintained standard solution each; the Go standard library offers nothing for it. |
| 6 | Both stores read the columns from the `db` tags of the data types instead of SQL written by hand for every table. | A column is in only one place in the Go code. An ORM would be harder to explain. |
| 7 | Transactions run with `READ COMMITTED`. | After waiting for a lock, a transaction must see the new state; the default of MySQL shows the old one. |
| 8 | Master data is deactivated, not deleted. | Old cases still refer to it. |
| 9 | Workshop access counts like high-voltage access: profiles with one of them can only be chosen for Development. | According to the model both need the confirmed training, which only exists on the path of Development. |
| 10 | `T_Lager` reserves available devices at once, even if only one of the two is in stock. | Otherwise another case could take the device while the second one is on order. |
| 11 | A wrong correction of the IBAN goes through the loop `G_Test` → `G_IBANJoin` and creates a new ticket. | This keeps the path "No" of the model in use. |
| 12 | If an automatic step fails, IT receives a ticket. Completing it means "Try again". | The process can then be run completely through the API without another endpoint. |
| 13 | The initial password is shown exactly once and deleted at that moment. | Literally from the assignment. If it gets lost, IT sets a new one in AD. |
| 14 | An offboarding is only possible for people whose onboarding is done in the system. | Only for them are `objectGUID`, devices and cost centre known. |
| 15 | German labels such as «Geheimhaltungs-vereinbarung» contain the hyphen from the model. | The assignment asks for the exact labels, and the BPMN file has priority. |
| 16 | Changes of settings and holidays do not move timers that are already running. | A point in time that was calculated once stays comprehensible. |
| 17 | Input is checked for plausibility: serial numbers (5–30 characters, letters, digits, hyphen, at least one digit, stored in upper case), names of people without digits, contract dates at most 1 year back and 2 years ahead, dates of signatures and training at most 1 year old and not in the future, last working day not before the start date. | Typing errors are noticed at once. The server always checks, the browser also while the form is filled in. An invalid IBAN is only flagged, as requested. |
| 18 | Groups must be in the target OU too before the program adds or removes members. | A membership is stored on the group object, and nothing outside the OU is changed. If a foreign group is left at an offboarding, the account is locked anyway; the step names the group and can be repeated after it was removed by hand. |
| 19 | When `T_AD` is repeated, it finds the account by the personnel number. An account with another name or an account that is already in use is not taken over. | The step sets a new password. That must never hit the account of another person, for example when a new database starts again with the same number. |
| 20 | The location is in the AD attribute `physicalDeliveryOfficeName` ("Office"). | The location names a building and not an address. |
| 21 | (Optional since 41) The API only answers the server itself and allowed addresses. "The server itself" means loopback and all own addresses of the computer. | A script on the server that uses the computer name arrives with the network address of the server. |
| 22 | The description at `/api/docs` can be read without restriction. | It contains no data and is also in the public source code. |
| 23 | (Replaced by 41) `GET /api/v1/health` checks Active Directory at most once a minute. | Otherwise monitoring with a wrong password could lock the service account. |
| 24 | States have English names in the API (`open`, `done` …). | Texts of the interface can change without breaking scripts. |
| 25 | The service runs under the virtual account `NT SERVICE\SurrwerkTickets`. | It has no password that somebody must manage, and no administrator rights. The alternative LocalSystem could do anything on a domain controller. |
| 26 | The service account for LDAPS is outside the target OU and only receives single rights on it. | It cannot change its own rights and cannot delete anything. |
| 27 | The LDAPS certificate in the lab is self-signed. | An own certification authority would be too much for a lab. The certificate is still verified, through the CA file. |
| 28 | Everybody who is signed in may read all cases and tickets. Only the responsible team may change and comment on them. "My tickets" still only shows the own ones. | Everybody can see where a case stands. The IBAN with its check result and the comments about it are still only visible to HR, Finance and administrators, the initial password only to the responsible team and administrators. |
| 29 | Statuses, roles and device kinds are stored as codes (`in_progress`, `facility`); `Label()` gives the English text. Migration `0002` converts existing rows. The audit log, audit records and comments keep their original wording. | A change of a text must not touch the data. The history is evidence and is only ever appended to. |
| 30 | (Partly replaced by 61) The whole application is English. Texts from Go code are in `internal/texts`, texts of one page in its template. There is no language switch. Old German addresses such as `/vorgaenge` redirect permanently. Migration `0003` renames the placeholders in stored patterns and email templates, but keeps the texts around them. | Prompt 3 asks for English and one central place. Links in old emails must keep working, and an adapted template belongs to the administrators. |
| 31 | The documents are English; `docs/de` contains a German version. | The English version is binding, so it is clear what counts if the two differ. |
| 32 | Every account has a type and a key such as `local:7` or `domain:<objectGUID>`. The user name can repeat in another type; if two people share it, forms and the API need `domain:hans.meier`. | The name and the email address can change or belong to somebody else. The key cannot. |
| 33 | People choose “Domain account” or “Local account” when they sign in. | Trying one after the other would send local passwords to Active Directory. |
| 34 | Roles given by hand and roles from a group mapping are stored apart. An account that a login created works only while a mapping or an administrator gives it a role. | Leaving the AD group must take away the access, but must not delete what an administrator decided. |
| 35 | The last active local administrator cannot be deactivated or demoted. | It is the way in when Active Directory or the SSO provider fails. |
| 36 | An account that had a password and also signed in through AD becomes a local account. | The password here shows that it belongs to this application. An administrator can add the domain account. |
| 37 | Sessions stay in memory. Each one remembers a number of its user; raising the number ends all sessions at once. | No session table to protect and clean up. After a restart people sign in again. |
| 38 | Failed sign-ins count in memory, per account and per address, before the password is checked. | Many requests at the same moment cannot get past the limit. The limit is below the AD lockout, so nobody can lock AD accounts here. |
| 39 | The offboarding only reports a local account with the same user name. | A name does not prove that the account belongs to the person. |
| 40 | Without HTTPS the program only listens on the server itself, and refuses every other address. | A warning in a log would be overlooked. Passwords must not cross the network readable. |
| 41 | Every request to the API needs a token, also from the server. The checks of the host name and the `/health` endpoint are gone; `/healthz` only says that the program is running. | The caller address says which computer calls, not who. A foreign page in a browser does not know the token, so a changed DNS name gains nothing. |
| 42 | Tokens are stored as SHA-256 without salt. | A token has 256 random bits and cannot be guessed. A slow password hash would only slow down every request. |
| 43 | A service token works for all teams and stays valid when its creator leaves. | Its permissions limit it, and an import must not stop because an administrator changes jobs. The list shows the owner. |
| 44 | A token that needs the confirmation of HR cannot complete tickets. | Otherwise it could confirm its own cases. |
| 45 | Profile pictures are stored as Base64 text in their own table and scaled by our own small function. | Users are read on every page, the pictures are not. Two dozen lines avoid another dependency. |
| 46 | The server never follows a redirect of the Gravatar service. | It could lead to an address inside the own network. |
| 47 | Light, dark and animations stay in the browser instead of the account. | The login page needs them before anybody is signed in. |
| 48 | A tool collects the licences of all modules, and the texts are part of the program. | A list kept by hand gets out of date, and MIT and BSD require their text in every copy. |
| 49 | The About page shows the version only to people who are signed in. | A stranger could look up known problems of that version. |
| 50 | An SSO account belongs to issuer and subject, for Entra ID to tenant and object ID. Only an administrator links it with a domain account. | Names and email addresses change and can be given to somebody else. |
| 51 | The state of an SSO sign-in is kept in an encrypted cookie, not on the server. | Strangers could otherwise fill the memory by starting many sign-ins. |
| 52 | Signing out at the provider is a link after signing out here. | The Content Security Policy does not let the sign-out form lead to another website, and it should stay strict. |
| 53 | `externalId` of SCIM is the identity of an account and can never change. | Another ID means another person. A user name that is given to somebody else must not open the old account. |
| 54 | SCIM can close an account, but not open one that was closed here. | Entra ID would otherwise undo `T2_Sperren` at its next run. |
| 55 | SCIM was written without a library. | Only a few operations are needed, and each one has to follow the rules for accounts. |
| 56 | Form answers wait in a SharePoint list, and a script fetches them. | The server is a domain controller: no inbound connection, and the data gateway of Microsoft cannot run on it. |
| 57 | Dates are text in the SharePoint list. | A date column stores midnight in the time zone of the site and can become the day before. |
| 58 | The script uses the module `Microsoft.Graph.Authentication`. | It signs in with a certificate. Signing the request ourselves would be our own cryptography. |
| 59 | The file for the custom connector leaves out the IBAN. | It must not travel through several cloud services. |
| 60 | Other teams do not see repetitions of the IBAN steps. | A second request or “Transfer arrived? No” would tell them that the check has failed. |
| 61 | (Replaced by 63) The interface is in English or German, one language for everybody. `config.toml` sets the language of the installation, a choice in the administration comes first. The English text is the key of the translation in `internal/texts/german.go`; a test fails if one is missing. | The owner wants the German interface back. A language per person would need every message in the language of its reader. With the English text as the key, the code stays readable and needs no library. |
| 62 | Tickets show their title in the current language, but history and messages keep the language they were written in. | A title can be calculated from the BPMN ID. The history is evidence and is only ever appended to. |
| 63 | Every text has a key such as `ticket.closed` and stands in `locales/en.toml` and `de.toml`. Everybody reads in their own language: profile, browser, installation. History, audit log and API keep the language of the installation. | A new language must work without programming. The history is one shared record, and a script must not get another text because of a person’s profile. |
| 64 | The language files use `go-i18n` for plural forms. Our own code around it chooses the language, checks the files and falls back to English. | Plural rules of many languages are a lot of detail that others maintain already. |
| 65 | Functions pass a `texts.Phrase` instead of a finished text; it is translated when it is shown or stored. Errors are English in the log. | An error can start in the service and end on a page, in an email or in the log, each in another language. |
| 66 | `config.toml` is changed line by line by our own small editor instead of being written anew. | The TOML library cannot keep comments. The editor reads the result again and refuses it if anything but the wanted entries differs. |
| 67 | The program compares files itself and shows the result before saving, with hidden secrets. A confirmed change waits on the server, not in the form. | Git is not installed on the server. A form would send the database password back to the browser. |
| 68 | A new password has one field with “Show” instead of a second one to repeat it. | Repeating catches typing mistakes only by typing twice. Seeing the password does it better, and a generated one can be copied. |
| 69 | The password rules are in `config.toml`, not in the database. | Whoever sets up the server decides them before the first account exists, and they can be read without the database. |
| 70 | Comments are open to everybody who may read the ticket or the case, but not on the ticket about a wrong IBAN. | A question or a hint often comes from another team. Changing or deleting an own comment leaves a line in the history. |
| 71 | The API uses the fields and checks of the forms in the administration. `docs/api-coverage.md` lists every action, and a test compares it with the routes. | One set of rules cannot drift apart, and nobody can add a form and forget the API. |
| 72 | The version of an entry (`ETag`) is a hash of its values, compared inside the transaction. A change without `If-Match` is refused. | No extra column in seven tables. Asking for the header is the only way to notice that a script ignores the changes of others. |
| 73 | Answers for an `Idempotency-Key` are stored encrypted for one day, and only if the request succeeded. | The answer can contain a new token. A refused request changed nothing, so the caller can correct it and use the key again. |
| 74 | Errors follow RFC 9457 and also contain the object `error` of earlier versions. | Existing scripts and the connector for Power Automate keep working. |
| 75 | The limit of requests counts in memory, per token and minute. | It protects against a script that runs wild, not against attackers. A restart may forget it. |
| 76 | The initial password is the one thing that the API cannot show. | It is shown once to a person who hands it over. A script would write it into a log or a file. |
| 77 | Metrics about cases and tickets are calculated from the database at every request. | They are right after a restart, and no part of the process has to remember to count. |
| 78 | `/api/docs` uses Swagger UI, stored in the repository, with a small plugin of our own for the token, the question before a change and the examples. | It is maintained, reads the existing file, needs no internet access and works with the strict Content Security Policy. Without JavaScript, the page still shows the list of all endpoints. |
| 79 | The test token of `/api/docs` is an ordinary personal token for one hour. By default it can call only one endpoint, and sensitive permissions must be ticked. | It follows the same rules and appears in the same lists as every other token. Trying out one request needs one permission. |
| 80 | The first administrator, departments and users are set up in the browser, not by the installer. | Forms with checks, suggestions and a way back are easier than questions in a console, and the same guide works after the MSI alone. |
| 81 | The setup keeps its answers as one encrypted draft. Only the last step applies them: first `config.toml`, then everything else in one transaction. | A restart loses nothing, and an abandoned setup leaves nothing behind. If the file cannot be written, nothing was changed. |
| 82 | The setup is reachable only from the server and needs a one-time code from a protected file. A marker in the database closes it for good. | Otherwise the first visitor in the network could become administrator. The code proves access to the server without a password that must be chosen before. |
| 83 | The installer passes the code behind `#` in the address. | Browsers never send this part to a server, so it is in no log. |
| 84 | The MSI installs only the program and its service. PowerShell modules do everything else, and both ways use the same `install.ps1`. | Windows then knows the program for repair, upgrade and uninstalling. An error with MySQL or Active Directory inside an MSI would be hard to understand and to undo. |
| 85 | The `Test` function of a module describes what is wrong. Plan, status and repair are made from this one list. | What the plan shows and what happens cannot differ, and a second run finds nothing to do. |
| 86 | `install-state.json` records what the installer has created. | Uninstalling removes only that. A database or certificate that was there before stays. |
| 87 | The service runs with its virtual account `NT SERVICE\SurrwerkTickets`. | Windows manages it without a password, and it has no rights outside its folder. The account for Active Directory is another one, stored encrypted in the settings. |
| 88 | MySQL is downloaded with a pinned version and checksum and not included in the MSI. | The release stays small, and the file comes from its official source. An update of MySQL is a change that is reviewed. |
| 89 | Go creates the web certificate, not PowerShell. | Windows PowerShell 5.1 cannot write a private key as a PEM file. |
| 90 | About is a native `<dialog>` that takes its content from the page `/about`. | The browser handles focus and Escape. The content exists once, and the page works without JavaScript. |
| 91 | The single scripts in `powershell/setup` stay beside the installer. | Whoever wants to do or understand every step alone can still install by hand. |
| 92 | One table in `internal/model/permissions.go` defines every permission, its level and its roles. The API, the pages of the administration, `openapi.json` and the documentation use it. | A second list would sooner or later disagree. The program does not start if an endpoint has no permission. |
| 93 | Only single permissions are stored. Read and Write are short forms for them. | A new action in a later version does not silently extend tokens that exist already. |
| 94 | Tokens from version 0.5 are converted at the first start, by the program and not by SQL. | The mapping stands once, in Go, and a test covers every old permission. |
| 95 | Outside a restriction, a token gets `404` and not `403`. | `403` would confirm that the case exists. A list or a total never counts it either. |
| 96 | A token that does not work gets `401` without a reason, also from a wrong address. The reason is in the audit log. | Whoever has found a token should not learn how to make it work. |
| 97 | A token for some lanes sees a case only through its tickets, and it cannot have permissions such as `metrics:view`. | Timers, comments on the case and metrics belong to all teams and would show that other tickets exist. |
| 98 | The history of a token is the audit log, filtered by the token. | One record of who did what. A second table could contradict it. |
| 99 | A token can only change, resume or roll tokens that may do no more than itself. | Otherwise `tokens:roll` would be a way to every right: the answer contains the new value of the other token. |
| 100 | Administrators can stop personal tokens of others, but not change them or give them a new value. | A personal token acts in the name of its owner. Whoever has its value could work under a wrong name. |
| 101 | A right that the roles of a person lack is shown in the form, but disabled with the reason. | People see what exists and whom to ask. The server ignores such a right anyway, because a token never does more than its owner. |
| 102 | The summary before creating a token carries the form in hidden fields and stores nothing. | It works without JavaScript, and an abandoned form leaves nothing behind. The server checks everything again when the token is created. |
| 103 | The database is deleted before everything else, and only then the configuration and the program. | The connection data is needed until then. A failure before this point changes nothing, a failure after it can be repeated. |
| 104 | An uninstall refuses a database with a table that this program does not know. | Its name in `config.toml` does not prove that nobody else uses it. |
| 105 | The state file stays as long as something of the installer is left. | Otherwise a second run could not remove the rest, and nobody would know the password of MySQL. |
| 106 | The MSI hides its entry in "Installed apps" and writes an own one that starts `msiexec /i` with `CHOOSEREMOVE=1`. | Windows starts the entry of an MSI with `/x` and skips every page, so nobody could choose. This way it is the same MSI with its own pages, not a second program. |
| 107 | A custom action starts the modules of `install.ps1` for the removal. This replaces decision 84 for uninstalling only. | There is one uninstall logic, with one set of tests. The action passes on the choice and shows the steps; it deletes nothing itself. |
| 108 | The progress page of the uninstall has no Cancel. | Windows Installer would restore the program, but not the deleted database. Until page 2 is confirmed, cancelling changes nothing. |
| 109 | MySQL with its own MSI is removed in a PowerShell window after ours has finished. | Windows Installer runs only one installation at a time. The scripts are copied to a folder that only administrators can change, because the window runs with their rights. |
| 110 | The installer writes to `HKLM\SOFTWARE\SurrwerkTickets` which components exist and the name of the database. | The pages run without administrator rights and cannot read the data folder. There is nothing secret in it. |
| 111 | Without pages, `REMOVE_DATABASE=1` is enough to delete the database, without its name. | The property is as explicit as a name, and the checks for the right database apply anyway. Without a property, all data stays. |

## Possibilities

Ideas outside the assignment, not implemented.
