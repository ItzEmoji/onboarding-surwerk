# User guide

After you sign in, **My tickets** shows the open tasks of your team, the most urgent first. **Cases** shows every
onboarding and offboarding. A case number such as `EIN-2027-0001` stands for a whole onboarding, `EIN-2027-0001-03` for one
ticket in it. `EIN` is an onboarding, `AUS` an offboarding.

![Ticket list of IT](images/my-tickets.png)

The administrators choose English or German for everybody. German titles of tickets are the labels of the BPMN model.

## Work on a ticket

1. Open the ticket. The left side says what to do, the right side shows the details of the person.
2. Select **Take** if you want to. The team then sees that you are working on it. **Release** undoes this.
3. Do the work, fill in the fields and select **Complete ticket**. The case continues automatically.

Questions and notes belong into the **comments**, on a ticket or on the whole case. Everybody who can read it may comment, also from another team. Completed tickets cannot be changed any more.

A task only appears as a ticket when it is its turn. Until then, the case shows it as "Planned".

## Follow the workflow

The page of a case shows all steps as a graph. Green is done, orange is open, red has failed, and dashed is not needed.

- **Move:** drag with the mouse, scroll or use the arrow keys. Swipe on a tablet.
- **Zoom:** use "+" and "−", or `Ctrl` and the mouse wheel.
- **Open a ticket:** select its box. You can view the tickets of other teams, but not change them.
- **Animation:** when the page opens, the path of the case plays once from the beginning.

## My profile

Select your name at the top right. There you can switch between **Light**, **Dark** and **System** and open **My profile**:

- **Overview:** your data and where it comes from.
- **Picture:** your initials, your own PNG or JPEG file, or Gravatar if an administrator allows it. Zoom and move your own picture with the three sliders.
- **Appearance:** light or dark, and the animations of the workflow. Both apply to this browser. The language of your pages and emails applies to your account.
- **Security:** change the password of a local account, see where you are signed in, and sign out all other sessions.
- **API tokens:** for your own scripts. A token never has more rights than you. See [Create a token](api.md#create-a-token).

## HR

- **Start an onboarding:** select "New onboarding" and enter all master data. It is entered only here. The IBAN may be missing.
- **Start an offboarding:** select "New offboarding", then the person, the exit date and the last working day. The last working day can be before the exit date because of holidays.
- If a script starts a case with missing information, you receive the ticket "Enter master data once".
- **Start with a form**, if IT has [set it up](power-automate.md): fill in the Microsoft form. A few minutes later, you receive a ticket with your answers. Nothing happens to any account before you complete it. If the form was not accepted, you get an email.
- "Invalid IBAN – please check" means that Finance has a ticket to correct it. Everything else continues.

## Department (supervisor)

- **Choose role profile:** it determines rights, software and access. Ten working days before the start date, you receive a reminder with a copy to HR.
- Profiles with access to the workshop or to high voltage can only be chosen for Development.
- **Choose onboarding buddy:** this person receives the ticket for the welcome on the first working day.

## Development

- **Non-disclosure agreement:** enter the date of the signature.
- **High-voltage safety training:** confirm it only after it has taken place. Without it, there is neither badge access nor an AD group for the workshop and high voltage.

## IT

- **Accounts and rights** are created by the system. If that fails, you receive a ticket with the cause. Remove the cause, then select **Try again**.
- **Delivery arrived:** enter the model and serial number of every device as printed on it.
- **Personalise devices:** "Show the initial password once" shows the password **exactly once**. If it gets lost, set a new one in AD.
- **Offboarding:** the system locks the account on the last working day at 17:00. After that, take back the listed devices.

There is no Exchange server. "Mailbox" only means that the email address is entered in AD.

## Facility services

- **Program badge:** the ticket appears in the next time window (working day, 07:00–09:30). Enter exactly this access by hand on the badge computer.
- **Coffee credit and workplace:** enter the workplace.
- **Offboarding:** first set the expiry date of the badge. On the last working day, collect the badge and release the workplace.

## Finance

- **Assign cost centre** and **Approve budget**. The order follows automatically after the approval.
- **IBAN received:** the IBAN is missing or wrong. Clarify the number and enter it. The check finds typing errors, but not whether the account exists.
- **Salary and expense account:** open them in the ERP and confirm it here.
- **Offboarding:** prepare the final settlement and close the expense account.

## Audit record

After an offboarding, the case shows the link "Open audit record". It proves when the account was locked, which groups were
removed and what AD contained afterwards. **Print** creates a paper copy or a PDF.

![Audit record](images/audit-record.png)
