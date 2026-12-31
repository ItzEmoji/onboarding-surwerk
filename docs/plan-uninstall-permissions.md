# Plan: selectable uninstall and fine-grained API permissions

This is the plan for [prompt 5](prompts/5.md). The order follows its section 5; every stage is at least one pull request, and the
application works after each merge.

| Stage | Result |
|---|---|
| 1. Permissions | One table in `internal/model/permissions.go`, one checking function, one permission per endpoint |
| 2. Restrictions, conversion | Limits by case, ticket, address, time and number of requests. Old tokens are converted once |
| 3. Endpoints | `verify`, `permissions`, `templates`, show, change and roll a token |
| 4. Pages | Templates, table of permissions, summary, one page per token, permissions in `/api/docs` |
| 5. Uninstall modules | A component for everything, backup, right order, checks before the first deletion |
| 6. MSI | Selection, confirmation, progress and result, own entry in "Installed apps" |
| 7. PowerShell window | Continues with the choices already made |
| 8. End | Tests on the Windows runner, documents, checklist for a VM |

## Permissions

- A **resource** such as `cases` has **actions** such as `list`. Together they are a permission: `cases:list`. Only these are
  stored. A **level** (`read`, `write`) is a short form for all actions of a resource up to that level.
- Every action is of the kind *read*, *write* or *sensitive*, and names the roles that a person needs for it. Levels never contain
  sensitive actions.
- An endpoint names one permission. For `settings/{group}`, a second table names it for every group, because the groups belong to different resources.
  Some fields need a sensitive permission in addition: `password`, `roles` and `active` of a user.
- `Grant.Allows` is the only checking function. It joins token and owner. The pages of the administration use the same table.
- The answer for a case lists what was left out in `withheld`, instead of silently showing an empty list.

### Differences from the table in the prompt

The prompt asks to adapt its table to the endpoints that exist:

| In the prompt | Here | Reason |
|---|---|---|
| Tickets: Write | Only Read, and sensitive actions | Everything that changes a ticket is completing, retrying or assigning |
| Ticket assignment: Read | Only Write | The assignee is part of the ticket |
| User roles | Sensitive action `users:change-roles` | There is no endpoint only for roles |
| Sign-in and AD settings: Write | Preview and test; changing is sensitive | The prompt lists the change as sensitive |

### Old tokens

A column says which scheme a token uses. The program converts old tokens once, before it answers the first request. The
mapping is a table in the code, and a test compares every old permission with the endpoints that it opened before.

## Restrictions

The service `tickets` applies them where it reads cases and tickets, so lists, search, single objects, comments, history and counts
have no way around them. A token that is limited to lanes sees only the parts of a case that belong to its tickets. Metrics count
everything, so a limited token cannot have them.

## Uninstall

- The pages of an MSI run without administrator rights and cannot read `C:\ProgramData\SurrwerkTickets`. The installer therefore writes what
  the pages need, without secrets, to `HKLM\SOFTWARE\SurrwerkTickets`: names and which components exist.
- A small custom action in C# (DTF, part of WiX) starts the existing modules. It passes the choices and a password through the standard input,
  never on a command line, and turns every step into a line on the progress page.
- It runs after `StopServices` and before the files are removed, only with `REMOVE="ALL" AND NOT UPGRADINGPRODUCTCODE`.
- It checks everything that can fail first. If it fails, Windows Installer restores the program, and nothing was deleted.
- The scripts for the PowerShell window are copied to a folder that only administrators can use.

## What this computer cannot test

There is no Windows Server, no domain controller and no MySQL here. CI has MySQL and a throwaway Windows server. Clicking through "Installed
apps" stays a manual check in a VM. The report says what was not tested.
