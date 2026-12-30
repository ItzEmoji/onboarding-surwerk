# Provisioning with SCIM 2.0

With SCIM, an identity system such as Microsoft Entra ID creates, updates and closes the **SSO accounts** of this application by itself.
Without SCIM, single sign-on works too: an account is then created at the first sign-in.

> **Not tested with a real tenant.** The automatic tests send the requests from the documentation of Microsoft (December 2026).
> Go through the checklist at the end after the setup.

## What SCIM is not

SCIM manages who may use **this application**. It does not start an onboarding, creates nothing in Active Directory and never
touches cases, local accounts or domain accounts. HR starts an onboarding, or a script does with the [REST API](api.md).

## Set up the application

1. Set up [single sign-on](entra-id.md) first. SCIM uses its issuer and its mapping to roles.
2. **Administration** → **SCIM**: switch it on and save.
3. **Create SCIM token** and copy it. It is shown once, valid for one year and only for SCIM. Tokens of the REST API do not work for
   SCIM, and the other way round. To replace it, create a new one, enter it in Entra ID, then revoke the old one under **API tokens**.
4. Copy the address, for example `https://tickets.surrwerk.local/scim/v2`.

## Connect Entra ID to a server without internet access

Entra ID cannot reach a server in the local network. Do not open the firewall for it. Use Microsoft's provisioning agent: it runs in
the local network and opens only outgoing connections.

**Needed:** Entra ID P1 or P2; Windows Server 2016 or later with 3 GB of memory for the agent; a Hybrid Identity Administrator for the
installation. The agent must trust the certificate of this application, so install the certificate of your CA on its computer.

**Which computer?** The documentation for provisioning to applications says nothing about domain controllers. Only the one for Cloud
Sync, which uses the same agent, allows them. A separate member server is therefore the safer choice. Server Core is not supported for Cloud Sync.

1. [Microsoft Entra admin center](https://entra.microsoft.com/) → **Entra ID** → **Enterprise apps** → create the application
   **On-premises SCIM app**. It is separate from the app registration for single sign-on.
2. **Provisioning** → **Automatic** → **On-premises Connectivity**: download and install the agent. Choose **On-premises application
   provisioning** as extension.
3. Assign the agent to the application, then wait 10 minutes or restart the service of the agent.
4. Enter the address as **Tenant URL** and the token as **Secret Token**. **Test Connection**, then save.
5. **Change the attribute mapping for users.** This step is essential:

   | Entra attribute | Attribute here | |
   |---|---|---|
   | `objectId` | `externalId` | **Entra ID suggests `mailNickname`. Replace it**, and use it as matching attribute with precedence 1 |
   | `userPrincipalName` | `userName` | Unique |
   | `Switch([IsSoftDeleted], , "False", "True", "True", "False")` | `active` | Suggested |
   | `displayName`, `givenName`, `surname`, `mail`, `department` | `displayName`, `name.givenName`, `name.familyName`, `emails[type eq "work"].value`, enterprise `department` | Remove all others |

6. Under **Users and groups**, assign who gets an account. Try one person with **Provision on demand**, then start the provisioning.

At a sign-in, Entra ID sends the object ID as `oid`. Only if SCIM has sent the same ID, both find the same account. The application
therefore refuses every other `externalId` with a message that names the mapping.

## Roles

A SCIM group gives its members a role if its name is in **Administration** → **Single sign-on** → **App roles and groups to roles**,
for example `Tickets-IT=it`. A change counts from the next click. Roles from app roles are added at the sign-in. An account
without any role cannot be used.

## What happens to an account

| In the identity system | Here |
|---|---|
| User assigned | SSO account created, or the existing one of the same person continued |
| User disabled or no longer assigned (`active: false`) | Closed at once: sessions end, personal API tokens are revoked. `active: true` opens it again, but the tokens stay revoked |
| User deleted | Closed as well. SCIM no longer finds the account, but its record stays for the history of the tickets |
| Group changed or deleted | Roles of its members change at once |

An account that an administrator or `T2_Sperren` has deactivated stays closed, whatever SCIM sends. The log shows all changes
with the actor “SCIM”.

If SCIM is switched off, the roles from groups end. Accounts that it has closed stay closed.

## Supported

`Users`, `Groups`, `ServiceProviderConfig`, `ResourceTypes` and `Schemas` under `/scim/v2`. Create, read, replace, `PATCH` and delete. Filters with
`eq` and `and` for `userName`, `externalId`, `id`, `displayName`, `active`, the work address and `members`. Pages with `startIndex`
and `count`, at most 200 entries. Not supported: bulk requests, sorting, ETags, passwords, groups inside groups.
Other attributes are accepted and ignored.

## Checklist for a real tenant

- [ ] **Test Connection** succeeds
- [ ] **Provision on demand** creates a person, with the object ID as `externalId`
- [ ] The person signs in, and the user list still shows only one account
- [ ] A group gives the role, and removing the person takes it away
- [ ] Removing the assignment closes the account and ends its session
