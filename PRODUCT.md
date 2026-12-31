# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

Staff of the fictional Surrwerk AG who receive tickets when somebody joins or leaves. Many are not technical, and nobody gets training.

| Role | Job in the product |
|---|---|
| HR | Starts cases, enters master data and exit dates, follows all cases |
| Department (supervisor) | Chooses the role profile and the onboarding buddy for their own new employees |
| Onboarding buddy | Welcomes the new employee on the first day; can be any active user |
| IT | Sets up and hands over devices, records deliveries and returns, retries failed automatic steps |
| Facility services | Programs badges, assigns workplaces; may work on a tablet |
| Finance | Cost centre, budget, IBAN corrections, payroll account, final settlement |
| Development | Non-disclosure agreement and high-voltage training |
| Administrator | Settings, users and all cases |

**Main job:** see which tickets are mine, understand what to do, complete the ticket, move on.

**Second job:** see where a case stands and what it is waiting for.

New employees and suppliers have no login and receive nothing from the system.

**Secondary audience:** the class and teachers of module M431, who see the product on a projector.

## Product Purpose

Surrwerk Tickets runs the onboarding and offboarding processes of Surrwerk AG exactly as modelled in BPMN. Data is entered once. Each team receives its ticket only when the process reaches it, and accounts and rights are created or removed automatically.

Success means that a new employee can work from day one, and that every exit ends with proof that all access was removed.

## Positioning

The process model is the product. A ticket appears because the running BPMN process reached that task, not because somebody remembered to create it. A conformance test compares the implementation with the model.

## Operating Context

- A work tool used every day, on desktop computers and on a tablet.
- Presented live in demo mode, following `docs/demo.md`. **The audience must understand first that the process runs itself:** parallel paths, waiting steps and automatic steps on the case page.
- Badges are programmed by hand on a computer without a network, so Facility services copies the access rights from the ticket.
- The audit record is printed or saved as a PDF.
- The server may have no internet access.

## Capabilities and Constraints

- Pages: My tickets, ticket, Cases, case, New onboarding, New offboarding, audit record, administration, login, `/api/docs`.
- Ticket states: Open, In progress, Done, Failed, Cancelled. Case states: Running, Done, Cancelled. Planned steps are not tickets yet.
- Numbers: `EIN-2027-0001` is a case, `EIN-2027-0001-03` a ticket in it.
- Employee data is entered once and is read-only on every later ticket.
- Only HR, Finance and administrators see the IBAN.
- The initial password is shown exactly once.
- Completed tickets cannot be changed. Mandatory fields are validated on the server.
- Go `html/template`, plain CSS and a little plain JavaScript, embedded in one binary. No Node build step, no CDN. Fonts and icons are local and licensed compatibly with GPLv3.
- Strict Content Security Policy: no inline styles or scripts.
- The interface never changes the process engine, API, database, LDAP code or permissions.

## Brand Commitments

- The name is "Surrwerk Tickets".
- The lightning bolt stays the symbol. It may be redrawn and recoloured. Green is not a commitment.
- Surrwerk AG is a fictional company that develops electric vehicles.
- The interface speaks the language of each person, English or German and any added one, short and direct. Dates look like `1 Feb 2027` or `01.02.2027`. German uses Swiss spelling, «» and “Sie”.
- Ticket titles are English translations of the labels in the BPMN model. The German interface shows the labels themselves. The ticket page always shows the BPMN ID, and in English also the original label.
- The feel may be close to Jira. Its logo, name, icons, illustrations and exact styling must not be copied.

## Evidence on Hand

- Realistic demo data (`--demo`): one user per role and cases at different stages, including an invalid IBAN, a waiting delivery and a finished exit.
- Process model: `docs/bpmn/Onboarding_Surrwerk.bpmn`. User guide: `docs/user-guide.md`.
- There are no real customers, testimonials, usage figures or photos. Do not invent any.

## Product Principles

1. **The next action is obvious.** Every ticket says what to do and has one main action.
2. **The process explains itself.** Anybody can see what is running, what is waiting, for what, and what happened automatically.
3. **Show only what somebody can act on.** Work that cannot start yet is planned, not assigned.
4. **State is written, not only coloured.** Overdue, invalid, failed and simulated are always named.
5. **Clarity and speed before decoration.**

## Accessibility & Inclusion

- WCAG 2.2 AA in light and dark mode, full keyboard operation, visible focus. The workflow graph plays by itself until the person switches animations off; other motion respects the reduced-motion setting.
- Works from 768 px (tablet) to 1920 px (projector) and remains usable on a phone.
- Readable from a distance on a projector.
