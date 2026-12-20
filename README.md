# churchtools-slides

*Deutsche Fassung: [README.de.md](README.de.md)*

Creates a PowerPoint presentation from the running plan of the next church
service in ChurchTools – with your template and your rules. PowerPoint is not
needed to create it. The program's user interface is German.

## Quick start

1. Create a shared working directory (e.g. on a network drive).
2. Put `churchtools-slides.exe` on your own PC, create a shortcut to it and enter
   the working directory as "Start in" in the properties of the shortcut. Do not
   put the program into the shared directory: anybody with write access there
   could replace it.
3. Double-click the shortcut. The web interface opens in your browser; on the
   first start log in there and, for a new campus, choose the authorised
   ChurchTools group (suggestion: `Folieneditoren`) and the PowerPoint template.

From then on: start it, choose the service, click "Foliensatz erstellen".
Anything to check (e.g. nobody entered for the sermon) is listed under "Bitte
prüfen".

## Web interface

- It is only reachable on this PC (`http://127.0.0.1:8790`) and only with the link
  the program opens on start. It works once; afterwards the address is enough in
  the same browser, for another one the program window shows a new link. Keep the
  window open; quit with Ctrl+C.
- **Port**: save it under "Programm" (used from the next start on) or pass
  `--port` once.
- **PowerPoint template**: choose its path; the file stays where it is. The path
  applies to everybody in the campus, so everybody should be able to reach it.
- **Output directory** ("Zielordner"): every new presentation is also stored here,
  with `create` as well. The setting is personal; nothing is deleted there.
- Slides for songs without a song book number can be chosen after the preview.

## Commands

| Command | Purpose |
| --- | --- |
| `churchtools-slides serve` | web interface (also by double click); `--port`, `--no-browser` |
| `churchtools-slides` | slides for the next service, in the terminal |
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
  vorlage.potx         PowerPoint template (only when set up in the terminal)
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
| `template` | PowerPoint template: file in the campus directory or full path | `vorlage.potx` |
| `keep_months` | a presentation is deleted this many months after its last change or the service, as soon as a new one is created (1–120) | `6` |

The group guards the use of the program. Who can open the files themselves is
decided by the permissions of the directory.

## Rules

The easiest way is "Regeln bearbeiten" in the web interface: position, slide
template and content are chosen from menus. They offer the titles of your recent
running plans, usual positions and all slide templates of the template file.
Comments in the file are kept; the former version is stored as `regeln.txt.bak`.

The file can also be edited directly. Each line of `regeln.txt` has three fields:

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
| `Statisch-<template>` | slide with this template, without text (`Statisch` alone: template of the 2nd field) |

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
