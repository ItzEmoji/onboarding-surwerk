# Konten und Anmeldung

> Deutsche Fassung von [authentication.md](../authentication.md). Verbindlich ist die englische Fassung.

## Kontotypen

Jedes Konto hat genau einen Typ. Ein lokales und ein Domänenkonto dürfen gleich heissen; es bleiben zwei Konten.

| | Lokales Konto | Domänenkonto | SSO-Konto |
|---|---|---|---|
| Passwort geprüft durch | diese Anwendung (bcrypt) | Active Directory über LDAPS, nie hier gespeichert | den Anbieter, hier nie sichtbar |
| Dauerhafte Kennung | interne ID | `objectGUID` | Entra ID: Tenant-ID und Objekt-ID. Andere: Issuer und Subject |
| Name, E-Mail, Abteilung | durch die Administration | aus dem AD, bei jeder Anmeldung und alle 10 Minuten | vom Anbieter, bei jeder Anmeldung oder durch SCIM |
| Rollen | durch die Administration | aus zugeordneten AD-Gruppen, zusätzlich durch die Administration | aus zugeordneten App-Rollen, Gruppen oder SCIM-Gruppen, zusätzlich durch die Administration |
| Entstehung | durch die Administration | bei der ersten Anmeldung mit zugeordneter Gruppe oder im Voraus durch die Administration | bei der ersten Anmeldung mit zugeordneter Rolle oder durch [SCIM](scim.md) |

Einrichtung und Einzelheiten der SSO-Konten: [Single Sign-on mit Microsoft Entra ID](entra-id.md).

E-Mail-Adressen werden nie verglichen, weil sonst jemand ein Konto übernehmen könnte.

## Anmelden

«Domänenkonto» erscheint nur, wenn die Administration es eingeschaltet hat. Den Typ wählt man selbst. Beides nacheinander zu
versuchen, würde lokale Passwörter an das Active Directory senden.

- **Lokale Passwörter** haben mindestens 12 Zeichen. Häufige Passwörter und Abwandlungen wie `Password2027!` werden abgelehnt,
  ebenso der Benutzername. Sonderzeichen sind nicht vorgeschrieben, einen regelmässigen Wechsel gibt es nicht. Die
  Administration ändert diese Regeln unter **Administration → Passwortregeln** oder in der
  [Konfigurationsdatei](konfiguration.md#password_policy). Sie gelten ab der nächsten Änderung.
- **Ein Feld:** Niemand tippt ein neues Passwort zweimal. «Anzeigen» macht es lesbar, «Passwort erzeugen» erstellt ein
  zufälliges zum Kopieren, und die Regeln werden beim Tippen abgehakt. Der Server prüft sie immer nochmals.
- **Einmalpasswort:** Setzt die Administration ein Passwort, muss die Person es bei der nächsten Anmeldung ersetzen. Bis dahin
  öffnet sich keine andere Seite.
- **Zu viele Versuche:** Nach 4 falschen Passwörtern pausiert ein Konto 30 Minuten. Für eine Adresse (IPv6: ein /64-Netz) gilt
  das Fünffache. Ein unbekannter Name verhält sich gleich. Ein Neustart des Programms setzt die Zähler zurück.

> **Wichtig für Domänenkonten:** Die Zahl der Versuche muss **kleiner** sein als die Sperrschwelle der Domäne, die Pause
> **mindestens so lang** wie die Zeit, nach der die Domäne ihren Zähler zurücksetzt. Sonst könnte jemand über die Anmeldeseite
> AD-Konten sperren. Die Werte zeigt `Get-ADDefaultDomainPasswordPolicy`.

## Sitzungen

- Sie enden nach 60 Minuten ohne Aktivität und spätestens nach 12 Stunden; beides ist einstellbar. Ein Neustart des Programms
  beendet alle.
- Ein Passwortwechsel beendet alle anderen Sitzungen, das Deaktivieren alle Sitzungen des Kontos. Geänderte Rollen gelten ab dem nächsten Klick.
- Die Administration beendet Sitzungen unter **Benutzer und Rollen** → Person → **Alle Sitzungen beenden**.
- Das Cookie ist `HttpOnly` und `SameSite=Lax`, mit HTTPS auch `Secure`.

## Austritt

`T2_Sperren` deaktiviert zuerst das Domänenkonto in dieser Anwendung und danach das AD-Konto. Der Zugang bleibt also auch zu,
wenn das AD gerade nicht erreichbar ist. Das Ergebnis steht im Prüfnachweis. Ein verknüpftes SSO-Konto wird
ebenfalls geschlossen. Ein **lokales** Konto oder ein SSO-Konto ohne Verknüpfung wird nur gemeldet, wenn der Name gleich ist, weil es
jemand anderem gehören kann.

Wird ein Konto direkt im AD deaktiviert oder gelöscht, endet der Zugang innert 10 Minuten. Ist das AD nicht erreichbar,
ändert sich nichts.

## Notzugang

Die [Ersteinrichtung](ersteinrichtung.md) legt den ersten lokalen Administrator an.

Der letzte aktive lokale Administrator lässt sich weder deaktivieren noch zurückstufen. Kann sich kein lokaler Administrator
anmelden, hilft auf dem Server:

```powershell
.\surrwerk-tickets.exe --create-admin admin
```

## Protokoll

Erfolgreiche und fehlgeschlagene Anmeldungen stehen mit Typ, Benutzername und Adresse im Protokoll des Programms. Unbekannte
Namen werden nicht festgehalten, weil manche Leute ihr Passwort ins falsche Feld tippen.
