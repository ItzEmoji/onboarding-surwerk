# Accounts and sign-in

## Account types

Every account has exactly one type. A local and a domain account may have the same user name; they stay two accounts.

| | Local account | Domain account | SSO account |
|---|---|---|---|
| Password checked by | This application (bcrypt) | Active Directory, over LDAPS. Never stored here | The provider. Never seen here |
| Permanent identifier | Internal ID | `objectGUID` | Entra ID: tenant ID and object ID. Others: issuer and subject |
| Name, email, department | Edited by an administrator | From AD, at every sign-in and every 10 minutes | From the provider, at every sign-in or by SCIM |
| Roles | Given by an administrator | From mapped AD groups, and additionally given by an administrator | From mapped app roles, groups or SCIM groups, and additionally given by an administrator |
| Created | By an administrator | At the first sign-in with a mapped group, or by an administrator in advance | At the first sign-in with a mapped role, or by [SCIM](scim.md) |

Setup and details of SSO accounts: [Single sign-on with Microsoft Entra ID](entra-id.md).

Email addresses are never compared, because somebody could take over an account that way.

## Signing in

The page offers “Domain account” only if an administrator has switched it on. People choose the type themselves. Trying one
after the other would send local passwords to Active Directory.

- **Local passwords** have at least 12 characters. Common ones and variations such as `Password2027!` are refused, and so is the
  user name. Special characters are not required, and there is no regular change. Administrators change these rules under
  **Administration → Password rules** or in the [configuration file](configuration.md#password_policy). They apply to the next change.
- **One field:** nobody types a new password twice. “Show” makes it readable, “Generate password” creates a random one to copy,
  and the rules are ticked off while typing. The server always checks them again.
- **One-time password:** if an administrator sets a password, the person must replace it at the next sign-in. Until then, no
  other page opens.
- **Too many attempts:** after 4 wrong passwords, an account pauses for 30 minutes. For one address (IPv6: one /64 network) the
  limit is five times as high. A name that does not exist behaves the same. A restart of the program clears the counters.

> **Important for domain accounts:** the number of attempts must be **lower** than the lockout threshold of the domain, and the
> pause **at least as long** as the time after which the domain resets its counter. Otherwise somebody could lock AD accounts
> from the sign-in page. Show the values of the domain with `Get-ADDefaultDomainPasswordPolicy`.

## Sessions

- They end after 60 minutes without activity and after 12 hours at the latest. Both values are settings. A restart of the
  program ends them all.
- Changing the password ends all other sessions. Deactivating an account ends all of its sessions. Changed roles count from the next click.
- An administrator can end the sessions of a person: **Users and roles** → the person → **End all sessions**.
- The cookie is `HttpOnly` and `SameSite=Lax`, and `Secure` with HTTPS.

## When somebody leaves

`T2_Sperren` deactivates the domain account in this application first, and then the AD account. The application therefore stays closed even if AD
is not reachable at that moment. The result is in the audit record. An SSO account that an administrator has linked
with the domain account is closed too. A **local** account or an SSO account without a link is only reported if the user name is the
same, because it may belong to somebody else.

If somebody disables or deletes an account directly in AD, the access ends within 10 minutes. If AD cannot be reached,
nothing changes.

## Emergency access

The [first-run setup](first-run-setup.md) creates the first local administrator.

The last active local administrator can neither be deactivated nor demoted. If no local administrator can sign in, run on the server:

```powershell
.\surrwerk-tickets.exe --create-admin admin
```

## Log

Successful and failed sign-ins are in the log of the program, with type, user name and address. Unknown names are not
written down, because some people type their password into the wrong field.
