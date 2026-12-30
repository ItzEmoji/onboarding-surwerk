# Single Sign-on mit Microsoft Entra ID

> Deutsche Fassung von [entra-id.md](../entra-id.md). Verbindlich ist die englische Fassung. Beschriftungen stehen so da, wie sie die deutsche Oberfläche zeigt.

Die Anmeldung läuft über einen Anbieter mit OpenID Connect. Die Anwendung sieht das Passwort nie; die Mehr-Faktor-Anmeldung ist
Sache des Anbieters. Jeder Anbieter mit OpenID Connect funktioniert. Diese Anleitung zeigt Microsoft Entra ID.

> **Nicht mit einem echten Tenant getestet.** Die automatischen Tests verwenden einen eigenen Anbieter. Die Schritte folgen der
> Dokumentation von Microsoft vom Dezember 2026. Nach dem Einrichten die Checkliste am Schluss durchgehen.

## Voraussetzungen

- Die Anwendung läuft mit HTTPS. Entra ID erlaubt `http://` nur für `localhost`, nicht für `127.0.0.1`.
- Der Server darf ausgehende HTTPS-Verbindungen zu `login.microsoftonline.com` aufbauen.
- In Entra ID braucht es mindestens die Rolle Cloud Application Administrator.

## Entra ID einrichten

1. Die Anwendung mit der Adresse öffnen, die alle verwenden werden, und zu **Administration** → **Single Sign-on** gehen. Die
   Umleitungsadresse kopieren, zum Beispiel `https://tickets.surrwerk.local/login/sso/callback`.
2. Im [Microsoft Entra Admin Center](https://entra.microsoft.com/) **Entra ID** → **App registrations** → **New registration** öffnen.
   Nur Konten in diesem Organisationsverzeichnis wählen. Als Redirect URI **Web** wählen und die Adresse einfügen.
3. **Application (client) ID** und **Directory (tenant) ID** notieren.
4. **Certificates & secrets** → **New client secret**. Den Wert sofort kopieren und das Ablaufdatum notieren.
5. **App roles** → **Create app role**, eine pro Team. Erlaubte Mitglieder: Benutzer und Gruppen. Der Wert darf keine
   Leerzeichen enthalten, zum Beispiel `Tickets.IT`.
6. **Entra ID** → **Enterprise apps** → die Anwendung → **Users and groups**: Personen oder Gruppen den Rollen zuweisen.
   Für Gruppen braucht es eine kostenpflichtige Edition von Entra ID. Verschachtelte Gruppen zählen nicht.
7. Damit alle anderen schon beim Anbieter scheitern: **Properties** → **Assignment required** auf **Ja** stellen.

## Anwendung einrichten

| Einstellung | Wert |
|---|---|
| Issuer | `https://login.microsoftonline.com/<Tenant-ID>/v2.0`. `common` und `organizations` werden abgelehnt, weil sie jeden Tenant zulassen würden |
| Client ID, Client secret | Aus den Schritten 3 und 4. Das Secret wird verschlüsselt gespeichert und nie mehr angezeigt |
| Scopes | `openid profile email`. Ohne `profile` lässt Entra ID die Objekt-ID weg, und die Anmeldung scheitert |
| App roles and groups to roles | Eine Zeile pro Rolle, zum Beispiel `Tickets.IT=it`. Codes: `hr`, `department`, `it`, `facility`, `finance`, `development`, `administrator` |
| Offer to sign out at the provider | Zeigt nach dem Abmelden einen Link. `https://…/login` als weitere Redirect URI eintragen, damit Entra ID zurückführt |

Speichern, dann **Verbindung testen** wählen. Geprüft wird der Issuer. Client ID und Secret werden erst bei einer Anmeldung geprüft.

**App-Rollen oder Gruppen?** Beides geht, App-Rollen sind besser. Bei Gruppen sendet Entra ID Objekt-IDs statt Namen, und bei
Personen in mehr als 200 Gruppen gar keine. Die Anwendung zeigt dann eine Meldung, die das erklärt.

## So funktionieren die Konten

- Ein Konto gehört zu Tenant-ID und Objekt-ID (`tid` und `oid`), bei anderen Anbietern zu Issuer und Subject. Name und
  E-Mail-Adresse werden nur angezeigt. Ein SSO-Konto wird **nie** wegen der gleichen Adresse mit einem anderen Konto verbunden.
- Ohne zugeordnete Rolle entsteht kein Konto. Die Rollen werden bei jeder Anmeldung neu gelesen.
- **Verknüpfen:** Hat eine Person ein Domänenkonto und ein SSO-Konto, das SSO-Konto unter **Benutzer und Rollen** öffnen und das
  Domänenkonto wählen. Das SSO-Konto kann danach Tickets erledigen, die an das Domänenkonto gerichtet sind, und `T2_Sperren`
  schliesst beide. Das Protokoll hält die Verknüpfung fest.
- Ein nicht verknüpftes SSO-Konto bleibt beim Austritt offen. Der Prüfnachweis meldet es nur, wenn der Benutzername vor dem `@`
  gleich ist wie der AD-Anmeldename.

> **Grenze:** Die Anwendung fragt den Anbieter nur bei einer Anmeldung. Wird jemand in Entra ID gesperrt, endet eine offene Sitzung
> spätestens nach 12 Stunden, ein persönliches API-Token gilt aber bis zu seinem Ablauf. Das Konto darum auch hier deaktivieren
> oder [SCIM](scim.md) verwenden, das es selbst schliesst.

## Sicherheit

Authorization Code Flow mit PKCE, `state` und `nonce`. Die Bibliothek [go-oidc](https://github.com/coreos/go-oidc) prüft Signatur,
Aussteller, Empfänger und Ablauf des ID-Tokens. Der Stand einer Anmeldung liegt 10 Minuten in einem verschlüsselten Cookie. Danach
öffnen sich nur Seiten dieser Anwendung. Lokale Konten funktionieren auch, wenn der Anbieter ausfällt.

## Checkliste für einen echten Tenant

- [ ] **Verbindung testen** ist erfolgreich
- [ ] Eine Person mit App-Rolle meldet sich an und hat unter **Mein Profil** die richtige Rolle
- [ ] Eine Person ohne Rolle wird mit einer klaren Meldung abgelehnt
- [ ] Eine Person aus einem anderen Tenant wird abgelehnt
- [ ] Eine in Entra ID entfernte Rolle fehlt bei der nächsten Anmeldung
- [ ] Der Link zum Abmelden beim Anbieter funktioniert, falls eingeschaltet

## Probleme

Die Anmeldeseite zeigt nur eine allgemeine Meldung. Der Grund steht im Log des Programms.

| Meldung | Ursache |
|---|---|
| `AADSTS50011` bei Microsoft | Die Umleitungsadresse ist nicht genau so eingetragen |
| «Die Anmeldung über den Anbieter ist fehlgeschlagen», Log: `invalid_client` | Das Client Secret ist falsch oder abgelaufen |
| Dasselbe, Log: `issuer did not match` | Der Issuer ist nicht genau die Adresse, die der Anbieter verwendet |
| «Die Anmeldung hat zu lange gedauert oder wurde in einem anderen Fenster begonnen» | Mehr als 10 Minuten, gesperrte Cookies oder eine andere Adresse als beim Start |
