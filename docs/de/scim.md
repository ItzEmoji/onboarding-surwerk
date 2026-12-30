# Bereitstellung mit SCIM 2.0

> Deutsche Fassung von [scim.md](../scim.md). Verbindlich ist die englische Fassung. Beschriftungen stehen so da, wie sie die deutsche Oberfläche zeigt.

Mit SCIM erstellt, ändert und schliesst ein Identitätssystem wie Microsoft Entra ID die **SSO-Konten** dieser Anwendung selbst.
Single Sign-on geht auch ohne SCIM: Ein Konto entsteht dann bei der ersten Anmeldung.

> **Nicht mit einem echten Tenant getestet.** Die automatischen Tests senden die Anfragen aus der Dokumentation von Microsoft
> (Dezember 2026). Nach dem Einrichten die Checkliste am Schluss durchgehen.

## Was SCIM nicht ist

SCIM verwaltet, wer **diese Anwendung** benutzen darf. Es startet keinen Eintritt, erstellt nichts im Active Directory und berührt nie
Vorgänge, lokale Konten oder Domänenkonten. Einen Eintritt startet HR oder ein Skript über die [REST-API](api.md).

## Anwendung einrichten

1. Zuerst [Single Sign-on](entra-id.md) einrichten. SCIM verwendet dessen Issuer und Rollenzuordnung.
2. **Administration** → **SCIM**: einschalten und speichern.
3. **SCIM-Token erstellen** wählen und das Token kopieren. Es wird einmal angezeigt, gilt ein Jahr und nur für SCIM. Tokens der REST-API
   funktionieren nicht für SCIM und umgekehrt. Zum Ersetzen ein neues erstellen, in Entra ID eintragen und danach das alte unter
   **API-Tokens** widerrufen.
4. Die Adresse kopieren, zum Beispiel `https://tickets.surrwerk.local/scim/v2`.

## Entra ID mit einem Server ohne Internetzugang verbinden

Entra ID erreicht einen Server im lokalen Netz nicht. Dafür nicht die Firewall öffnen, sondern den Provisioning Agent von Microsoft
verwenden: Er läuft im lokalen Netz und baut nur ausgehende Verbindungen auf.

**Nötig:** Entra ID P1 oder P2; Windows Server 2016 oder neuer mit 3 GB Arbeitsspeicher für den Agent; für die Installation ein Hybrid Identity
Administrator. Der Agent muss dem Zertifikat dieser Anwendung vertrauen, darum das Zertifikat der eigenen CA auf seinem Computer installieren.

**Welcher Computer?** Die Dokumentation zur Bereitstellung für Anwendungen sagt nichts zu Domänencontrollern. Nur jene zu Cloud Sync mit
demselben Agent erlaubt sie. Ein eigener Mitgliedsserver ist darum die sicherere Wahl. Server Core wird für Cloud Sync nicht unterstützt.

1. [Microsoft Entra Admin Center](https://entra.microsoft.com/) → **Entra ID** → **Enterprise apps** → die Anwendung
   **On-premises SCIM app** erstellen. Sie ist getrennt von der App-Registrierung für Single Sign-on.
2. **Provisioning** → **Automatic** → **On-premises Connectivity**: den Agent herunterladen und installieren. Als Erweiterung
   **On-premises application provisioning** wählen.
3. Den Agent der Anwendung zuweisen, dann 10 Minuten warten oder den Dienst des Agents neu starten.
4. Die Adresse als **Tenant URL** und das Token als **Secret Token** eintragen. **Test Connection**, dann speichern.
5. **Die Attributzuordnung für Benutzer ändern.** Dieser Schritt ist entscheidend:

   | Attribut in Entra | Attribut hier | |
   |---|---|---|
   | `objectId` | `externalId` | **Entra ID schlägt `mailNickname` vor. Ersetzen** und als Matching-Attribut mit Rang 1 verwenden |
   | `userPrincipalName` | `userName` | Eindeutig |
   | `Switch([IsSoftDeleted], , "False", "True", "True", "False")` | `active` | Vorgeschlagen |
   | `displayName`, `givenName`, `surname`, `mail`, `department` | `displayName`, `name.givenName`, `name.familyName`, `emails[type eq "work"].value`, Enterprise `department` | Alle anderen entfernen |

6. Unter **Users and groups** zuweisen, wer ein Konto erhält. Mit **Provision on demand** eine Person ausprobieren, dann starten.

Bei einer Anmeldung sendet Entra ID die Objekt-ID als `oid`. Nur wenn SCIM dieselbe ID gesendet hat, finden beide dasselbe Konto. Die
Anwendung lehnt darum jede andere `externalId` mit einer Meldung ab, die die Zuordnung nennt.

## Rollen

Eine SCIM-Gruppe gibt ihren Mitgliedern eine Rolle, wenn ihr Name unter **Administration** → **Single Sign-on** → **App-Rollen und
Gruppen zu Rollen** steht, zum Beispiel `Tickets-IT=it`. Eine Änderung gilt ab dem nächsten Klick. Rollen aus App-Rollen kommen bei der
Anmeldung dazu. Ein Konto ohne Rolle lässt sich nicht benutzen.

## Was mit einem Konto geschieht

| Im Identitätssystem | Hier |
|---|---|
| Person zugewiesen | SSO-Konto erstellt oder das bestehende der gleichen Person weitergeführt |
| Person gesperrt oder nicht mehr zugewiesen (`active: false`) | Sofort geschlossen: Sitzungen enden, persönliche API-Tokens sind widerrufen. `active: true` öffnet es wieder, die Tokens bleiben widerrufen |
| Person gelöscht | Ebenfalls geschlossen. SCIM findet das Konto nicht mehr, der Datensatz bleibt für den Verlauf der Tickets |
| Gruppe geändert oder gelöscht | Die Rollen der Mitglieder ändern sich sofort |

Ein Konto, das die Administration oder `T2_Sperren` deaktiviert hat, bleibt geschlossen, was immer SCIM sendet. Das Protokoll zeigt
alle Änderungen mit dem Akteur «SCIM».

Wird SCIM ausgeschaltet, enden die Rollen aus Gruppen. Von SCIM geschlossene Konten bleiben geschlossen.

## Unterstützt

`Users`, `Groups`, `ServiceProviderConfig`, `ResourceTypes` und `Schemas` unter `/scim/v2`. Erstellen, lesen, ersetzen, `PATCH` und löschen. Filter
mit `eq` und `and` für `userName`, `externalId`, `id`, `displayName`, `active`, die Geschäftsadresse und `members`. Seiten mit
`startIndex` und `count`, höchstens 200 Einträge. Nicht unterstützt: Sammelanfragen, Sortierung, ETags, Passwörter, Gruppen in
Gruppen. Andere Attribute werden angenommen und ignoriert.

## Checkliste für einen echten Tenant

- [ ] **Test Connection** ist erfolgreich
- [ ] **Provision on demand** erstellt eine Person mit der Objekt-ID als `externalId`
- [ ] Die Person meldet sich an, und die Benutzerliste zeigt weiterhin nur ein Konto
- [ ] Eine Gruppe gibt die Rolle, das Entfernen nimmt sie weg
- [ ] Das Aufheben der Zuweisung schliesst das Konto und beendet die Sitzung
