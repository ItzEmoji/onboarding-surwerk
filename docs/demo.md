# Presentation in 10 minutes

Runs completely in demo mode, without MySQL, Active Directory and the internet. Every password is `demo`.

## Preparation

```powershell
./surrwerk-tickets.exe --demo
```

Open two browser windows, one of them private, both at <http://127.0.0.1:8080>:

- **Window A:** `admin`. May complete every ticket and trigger timers.
- **Window B:** `beat.huber` (Facility services). Shows the view of one team.

Each window shows the language of its browser, English or German. Your name → Profile → Appearance changes it for one person.

Reset: Administration → Demo → "Reset sample data".

## Part 1: Onboarding (6 minutes)

| Step | In window A | What to say |
|---|---|---|
| 1 | "New onboarding": Lea Müller, start date in about five weeks, function Administrative assistant, department Administration, supervisor Hans Meier, workload 80, Headquarters, IBAN `CH93 0076 2011 6238 5295 8` | All data is entered only once. The last digit of the IBAN is wrong on purpose. |
| 2 | Show the case: three paths, note "Invalid IBAN" | Role, finance and devices run at the same time. The wrong IBAN only stops its own path. |
| 3 | Role profile: first try "Vehicle Engineering", then "Office Standard" | No high-voltage access outside Development, not even for administrators. |
| 4 | Choose Lina Vogt as onboarding buddy | The system now creates the account and groups by itself. |
| 5 | "Next time window" → **Trigger now** (if it is still waiting) | Otherwise it would continue on the next working day at 07:00. The history records the trigger. |
| 6 | **Window B:** "My tickets", complete badge and workplace | Facility services only sees its own tickets, with the exact access. |
| 7 | Assign the cost centre, correct the IBAN to `CH93 0076 2011 6238 5295 7`, confirm the salary account | The note disappears. The IBAN is masked in the history. |
| 8 | Set up the devices, then "Personalise devices": show the initial password, complete | The password appears exactly once. |
| 9 | "First working day" → **Trigger now**, confirm the welcome | The case is done. |

## Part 2: Offboarding (3 minutes)

| Step | In window A | What to say |
|---|---|---|
| 1 | "New offboarding": Lea Müller, two different dates after the start date | The last working day can be before the end of the contract. |
| 2 | Complete the final settlement and the badge expiry date | These tasks start at once. |
| 3 | Both timers "Last working day" → **Trigger now** | At 07:00 Facility services collects the badge, at 17:00 the account is locked. |
| 4 | Take back the devices, collect the badge | The devices are back in the inventory. |
| 5 | "Open audit record" | The state was read back after locking. It says "Simulated" because no real AD is connected. |

## Part 3: PowerShell (1 minute)

At the start, the program prints an API token. Enter it first:

```powershell
$env:SURRWERK_API_TOKEN = '<token>'
./powershell/New-Onboarding.ps1 -FirstName Tim -LastName Weber -EntryDate 2027-03-01 -Function Technician `
    -Department Administration -Supervisor hans.meier -Workload 100 -Location Headquarters -Iban CH9300762011623852957
```

The case appears under "Cases" at once. The whole API is at <http://127.0.0.1:8080/api/docs>.

## If something goes wrong

- **Port in use:** add `--port 8090`, and `-BaseUrl http://localhost:8090` for the script.
- **Script is blocked:** `Get-ChildItem -Recurse *.ps1 | Unblock-File`
- **Program has stopped:** start it again. The sample data is back at once, your own input is gone.
- **Not enough time:** open "Cases". Marco Brunner has a finished offboarding with an audit record, Noah Steiner is waiting for a delivery, and Elif Yilmaz has an invalid IBAN.
