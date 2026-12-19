# churchtools-slides

*Deutsche Fassung: [README.de.md](README.de.md)*

Creates a PowerPoint presentation from the running plan of the next church
service in ChurchTools – with your template and your rules. PowerPoint is not
needed to create it. The program's user interface is German.

## Quick start

1. Create a shared working directory (e.g. on a network drive) and put the
   PowerPoint template (`.potx`) into it.
2. Put `churchtools-slides.exe` on your own PC, create a shortcut to it and enter
   the working directory as "Start in" in the properties of the shortcut. Then
   start the shortcut. Do not put the program into the shared directory:
   anybody with write access there could replace it.
3. On the first start, enter the ChurchTools instance and your login. If you do
   not belong to a campus, choose one. For a new campus the program asks for the
   authorised ChurchTools group (suggestion: `Folieneditoren`).

From then on just start it: the program finds the next service, creates the
slides and prints the path of the file. Anything to check (e.g. nobody entered
for the sermon) is listed at the end under "Bitte prüfen".

## Commands

| Command | Purpose |
| --- | --- |
| `churchtools-slides` | slides for the next service |
| `… --date 2026-12-24` | service on a certain day |
| `… --dry-run` | only show which slides would be created |
| `… layouts` | slide templates and text boxes of the template file |
| `… decks` | stored presentations |
| `… setup init` / `setup test` | set up / check the login |

For all commands: `--campus` (other campus), `--dir` (other working directory),
`--config` (other login file).

## Working directory

```text
gemeinden/<name>-<id>/
  einstellungen.json   settings of the campus
  vorlage.potx         PowerPoint template
  regeln.txt           rules
  lieder/              song slides (.pptx), file name = name of the song
  foliensaetze/        created presentations
```

Everybody with access to the directory uses and changes the same data. The
personal login is stored separately, encrypted, in the user profile.

| Setting | Meaning | Default |
| --- | --- | --- |
| `editor_group` | ChurchTools group whose members may use the program (empty = everybody) | `Folieneditoren` |
| `service_names` | an event is a service when its name contains one of these words | `Gottesdienst`, `Godi` |
| `preacher_service` | beginning of the name of the preaching duty | `Predigt` |
| `keep_months` | a presentation is deleted this many months after its last change or the service, as soon as a new one is created (1–120) | `6` |

The group guards the use of the program. Who can open the files themselves is
decided by the permissions of the directory.

## Rules

Each line of `regeln.txt` has three fields:

```text
"position/name"  "slide template"     "content"
"VOR"            "Begrüßung"          "Tagesvers, Lieder"
"Lied"           "Lied Gesangbuch"    "Lied"
"Kaffee"         ""                   "Statisch-Kirchenkaffee"
```

- **Position**: `VOR` (before), `NACH` (after), a number, or a word of the title
  (`*` = any characters). The first matching name applies; several lines with
  the same name all apply.
- **Slide template**: name of the slide layout in the template file.
- **Content**: one or more, separated by commas:

| Content | Result |
| --- | --- |
| `Tagesvers` | verse of the week from kirchenjahr-evangelisch.de in text box 1 |
| `Lieder` | all song book numbers in text box 2; without numbers the label is covered |
| `Lied` | number, verses and name; songs without a GB number get their own slides (without embedded objects and linked files) |
| `Lesung` | "Lesung:" and the Bible passage |
| `Predigt` | slide for the sermon |
| `NächsterGoDi` | day, time and preacher of the next service |
| `Statisch-<template>` | slide with this template, without text |

Song number and verses are searched in the title, the linked song and the note,
e.g. `GB 42,1-4`, `42 GB`, `GB 42 Str. 1+3`.

## Building from source

Go 1.25 or later; the library
[churchtools-utilities](https://github.com/janmz/churchtools-utilities) must be
next to this project in `../utilities`:

```bash
go build -o churchtools-slides.exe .
```

## License

MIT with attribution, see [LICENSE](LICENSE). Donationware: if the program helps
you, please consider a donation to CFI Kinderhilfe:
<https://cfi-kinderhilfe.de/?q=VAYASLIDES>
