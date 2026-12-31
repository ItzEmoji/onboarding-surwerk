# First-run setup

German: [de/ersteinrichtung.md](de/ersteinrichtung.md)

As long as an installation has no administrator, the program shows only this guide. It takes about ten minutes. To see it
without a server, run `surrwerk-tickets.exe --demo --setup`.

- Every step is saved, encrypted, in the database. A restart loses nothing.
- **Nothing takes effect before the last step.**
- You can go back at any time. Active Directory, departments and users can be skipped and completed later under **Administration**.

## Starting

![Entering the one-time code](images/setup/code.png)

The guide opens only in a browser **on the server itself** and needs a one-time code. `install.ps1` opens the page with the
code already filled in. Otherwise, an administrator of the server finds it in
`C:\ProgramData\SurrwerkTickets\setup-code.txt`.

Each code works once, and the file then contains the next one. If you close the browser in the middle, enter the new code to go on.
At the end the program deletes the file.

## Steps

### 1. Welcome

![Welcome](images/setup/welcome.png)

Shows what the installer has configured already.

### 2. Administrator

![Administrator](images/setup/administrator.png)

A local account that also works when Active Directory fails. The password is final and is entered only once: use **Show** to
check it, or **Generate password** and **Copy**. The draft contains only its hash.

### 3. Password rules

![Password rules](images/setup/passwords.png)

For all local accounts. They are written to `config.toml`, see [configuration.md](configuration.md).

### 4. Active Directory

![Active Directory](images/setup/directory.png)

Connect to it or only simulate it. **Test connection** changes nothing in the directory. Values from the installer are shown
as "Already configured" and can be changed.

### 5. Departments

![Departments](images/setup/departments.png)

The suggestions come from the process. Mark the departments that belong to Development: their new employees need the
high-voltage training before they may enter the workshop.

### 6. Users and roles

![Users and roles](images/setup/people.png)

Several users at once, entered by hand or found in Active Directory. New local users get a one-time password.

### 7. Check

![Check](images/setup/check.png)

Shows everything that will be set up, the change of `config.toml`, and warnings, for example about a role without users.
**Set up now** makes all of it take effect.

### 8. Done

![Done](images/setup/done.png)

You are signed in. The one-time passwords appear **only on this page**. Three links show what to do next, and **My tickets**
shows five short hints until you close them.

## Opening the guide again

**Administration → First-run setup** shows the present values and resets nothing. Only administrators can open it. The setup mode
itself never comes back, even if all administrators are deactivated. In that case, run this on the server:

```powershell
& "$env:ProgramFiles\SurrwerkTickets\surrwerk-tickets.exe" --create-admin admin
```

Creating an administrator this way before the setup also ends the setup mode.

## If something does not work

| Problem | What to do |
|---|---|
| "The setup is only possible on the server itself" | Open the page in a browser on the server, not from another computer |
| The code is refused | Read the file again. It always contains the latest code. |
| "The installation is not complete yet" | `config.toml` is missing. Run `install.ps1`; the page then continues with the setup |
| The configuration file could not be written | The service account needs write access to `C:\ProgramData\SurrwerkTickets`. Nothing was set up; try again afterwards |
