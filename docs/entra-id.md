# Single sign-on with Microsoft Entra ID

People sign in at an OpenID Connect provider. The application never sees their password; multi-factor authentication is the job
of the provider. Any provider that supports OpenID Connect works. This guide shows Microsoft Entra ID.

> **Not tested with a real tenant.** The automatic tests use a provider of their own. The steps follow the documentation of
> Microsoft from December 2026. Go through the checklist at the end after the setup.

## Before you start

- The application must run with HTTPS. Entra ID accepts `http://` only for `localhost`, not for `127.0.0.1`.
- The server needs outgoing HTTPS connections to `login.microsoftonline.com`.
- In Entra ID, you need at least the role Cloud Application Administrator.

## Set up Entra ID

1. Open the application with the address that everybody will use, and go to **Administration** → **Single sign-on**. Copy the
   redirect address, for example `https://tickets.surrwerk.local/login/sso/callback`.
2. In the [Microsoft Entra admin center](https://entra.microsoft.com/), open **Entra ID** → **App registrations** → **New registration**.
   Choose accounts in this organizational directory only. As redirect URI, select **Web** and paste the address.
3. Note the **Application (client) ID** and the **Directory (tenant) ID**.
4. **Certificates & secrets** → **New client secret**. Copy the value at once and note when it expires.
5. **App roles** → **Create app role**, one for each team. Allowed member types: users and groups. The value must not contain
   spaces, for example `Tickets.IT`.
6. **Entra ID** → **Enterprise apps** → the application → **Users and groups**: assign people or groups to the roles.
   Assigning groups needs a paid edition of Entra ID. Nested groups do not count.
7. To keep everybody else out at the provider as well, set **Properties** → **Assignment required** to **Yes**.

## Set up the application

| Setting | Value |
|---|---|
| Issuer | `https://login.microsoftonline.com/<tenant ID>/v2.0`. `common` and `organizations` are refused, because they would admit every tenant |
| Client ID, Client secret | From steps 3 and 4. The secret is stored encrypted and never shown again |
| Scopes | `openid profile email`. Without `profile`, Entra ID leaves out the object ID, and the sign-in fails |
| App roles and groups to roles | One line per role, for example `Tickets.IT=it`. Codes: `hr`, `department`, `it`, `facility`, `finance`, `development`, `administrator` |
| Offer to sign out at the provider | Shows a link after signing out here. Register `https://…/login` as another redirect URI, so that Entra ID leads back |

Save, then choose **Test connection**. It checks the issuer. Client ID and secret are only checked when somebody signs in.

**App roles or groups?** Both work, but prefer app roles. For groups, Entra ID sends object IDs instead of names, and for people
in more than 200 groups it sends none. The application then shows a message that explains this.

## How accounts work

- An account belongs to tenant ID and object ID (`tid` and `oid`), with other providers to issuer and subject. Name and email
  address are only shown. An SSO account is **never** connected with another account because the address is the same.
- Without a mapped role, nobody gets an account. Roles are read again at every sign-in.
- **Linking:** if a person has a domain account and an SSO account, open the SSO account under **Users and roles** and choose
  the domain account. The SSO account can then complete tickets that are addressed to the domain account, and `T2_Sperren`
  closes both. The audit log records the link.
- An SSO account that is not linked stays open when the person leaves. The audit record only reports it if the user name before
  the `@` is the same as the AD login.

> **Limit:** the application asks the provider only at a sign-in. If somebody is disabled in Entra ID, an open session ends after
> 12 hours at the latest, but a personal API token keeps working until it expires. Deactivate the account here as well, or use
> [SCIM](scim.md), which closes it by itself.

## Security

Authorization code flow with PKCE, `state` and `nonce`. The library [go-oidc](https://github.com/coreos/go-oidc) checks signature,
issuer, audience and expiry of the ID token. The state of a sign-in is kept in an encrypted cookie for 10 minutes. After the sign-in,
only pages of this application open. Local accounts keep working if the provider fails.

## Checklist for a real tenant

- [ ] **Test connection** succeeds
- [ ] A person with an app role signs in and has the right role under **My profile**
- [ ] A person without a role is refused with a clear message
- [ ] A person from another tenant is refused
- [ ] After a role was removed in Entra ID, it is gone at the next sign-in
- [ ] The link for signing out at the provider works, if it is switched on

## Problems

The sign-in page shows only a general message. The reason is in the log of the program.

| Message | Cause |
|---|---|
| `AADSTS50011` at Microsoft | The redirect address is not registered exactly like this |
| “Sign-in through the provider failed”, log: `invalid_client` | The client secret is wrong or has expired |
| The same, log: `issuer did not match` | The issuer is not exactly the address that the provider uses |
| “The sign-in took too long or was started in another window” | More than 10 minutes, blocked cookies, or another address than at the start |
