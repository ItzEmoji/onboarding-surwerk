# Add a language

You can translate Surrwerk Tickets without programming. You need the installed program, a text editor such as Notepad, and time:
there are about 1000 texts, most of them short. You may stop at any point. What is not translated yet appears in English.

This page follows one example from start to end: **French**, with the code `fr`. For another language, replace `fr` by its code, for
example `it` for Italian or `pt-BR` for Brazilian Portuguese.

## 1. Create the file

Open PowerShell in a folder of your choice, for example `Documents`, and run:

```powershell
& "C:\Program Files\Surrwerk Tickets\surrwerk-tickets.exe" locale new fr
```

The folder now contains `fr.toml`. An existing file is never overwritten.

## 2. Fill in the start of the file

Open `fr.toml` in the editor. Complete the first lines:

```toml
[language]
code = "fr"
name = "Français" # the name of the language in the language itself
direction = "ltr" # "rtl" for languages that are written from right to left
author = "Camille Martin"

[format]
date = "{day} {month_name} {year}"
time = "{hour2}:{minute}"
months = ["janv.", "févr.", "mars", "avr.", "mai", "juin", "juil.", "août", "sept.", "oct.", "nov.", "déc."]
```

`name` appears in the list of languages. With this `[format]`, dates look like `1 févr. 2027`. The comments in the file list the
words in braces that you can use.

## 3. Translate

Every entry has its English text above it. Write your translation between the quotation marks and change nothing else:

```toml
[common]
# "Save"
save = "Enregistrer"
```

Four things to know:

- **Words in braces are filled in by the program.** Keep them exactly, also inside a long text. You can move them within the sentence:

  ```toml
  # "Ticket {{.number}} is done"
  example = "Le ticket {{.number}} est terminé"
  ```

- **Some texts have several forms**, because languages count differently. Fill in all of them:

  ```toml
  # { one = "{{.count}} case", other = "{{.count}} cases" }
  count = { one = "{{.count}} dossier", other = "{{.count}} dossiers" }
  ```

- **A quotation mark inside a text** needs a backslash: `\"`. The quotation marks « » and “ ” do not.
- **The word IBAN stays.** By this word, the program hides lines about the bank account from other teams.

HTML does not work: `<b>` appears as `<b>`.

Save the file as UTF-8. Notepad does this by default.

## 4. Check the file

Run in the same folder:

```powershell
& "C:\Program Files\Surrwerk Tickets\surrwerk-tickets.exe" locale check fr
```

The answer lists every problem and ends with a summary:

```text
faulty: cases.count needs the placeholders [count], but has [number]
missing: common.save
unknown: common.sav
fr.toml
Français (fr) by Camille Martin: 987 of 989 texts can be used
1 missing, 1 unknown, 1 faulty
```

| Word | Meaning | What to do |
|---|---|---|
| missing | No translation yet. The program shows English | Translate it, or leave it for later |
| unknown | The program has no text with this name | Probably a typing error in the name to the left of `=` |
| faulty | A word in braces or a form is wrong. The program shows English | Compare it with the English text above it |

If the whole file cannot be read, the message names the line. Usually a quotation mark is missing there.

## 5. Install it

1. Copy `fr.toml` to `C:\ProgramData\SurrwerkTickets\locales`. Create the folder if it does not exist. You need administrator rights.
2. Restart the service: `Restart-Service SurrwerkTickets`

A faulty file cannot stop the program. It writes the problem into its log and starts without the file.

To look at your translation without a server, start the demo with `surrwerk-tickets.exe --demo`. It reads the same folder.

## 6. Select it

- **For yourself:** your name at the top right → Profile → Appearance → Language.
- **For everybody:** Administration → Language, or `language = "fr"` under `[interface]` in `config.toml`.

People who choose nothing get the language of their browser if it is installed, otherwise the language of the installation.

You can also change single texts of a language that comes with the program. A file `en.toml` in the folder with its `[language]` and
`[format]` parts and just the changed texts is enough.

## 7. Contribute it

With your translation in the project, everybody gets it with the next version. All you need is a browser and a free
[GitHub](https://github.com/) account.

1. Open the folder [`locales`](https://github.com/ItzEmoji/onboarding-surwerk/tree/main/locales) of the project.
2. Choose **Add file → Upload files**. GitHub offers to create your own copy of the project (“fork”). Accept.
3. Drag `fr.toml` into the page.
4. Write `feat(locales): add French` as the title and choose **Propose changes**.
5. Choose **Create pull request**. Write who speaks the language and could answer questions.

Tests then check the file as in step 4. In the project, a language must be **complete**: a missing text is an error there. If a check is
red, open it, correct the file in your copy, and the checks run again. After the owner has accepted the request, the language is part of
the next version. By contributing, you agree that your translation gets the [licence of the project](../LICENSE.md).

A new version of the program can bring new texts. `locale check fr` then shows them as missing.

## What is not translated

The log file, the installer, the scripts, the description of the API and its error codes are always English. The history of a case and the audit log
keep the language that the installation had when a line was written. Names of departments, role profiles and other master data
belong to your company.
