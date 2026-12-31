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

From then on: start it, choose the date, "Vorschau erstellen", "Folien
erzeugen". Anything to check (e.g. nobody entered for the sermon) is listed
under "Bitte prüfen".

## Web interface

The page follows the steps of the work:

1. Choose the **service**: the list shows the next 3 services from today on
   (one that is still running included); the first is preselected. For other
   days use `create --date` in the terminal.
2. Below it says what to do: "Folien sind erstellt!" with "Vorschau neu
   erstellen" when a presentation for the day exists, otherwise "Vorschau
   erstellen"; always "Regeln editieren" and "Einstellungen" (views of their
   own, back with "Zurück zum Foliensatz").
3. While the preview is made, a line above it shows what is being read; then the
   slides appear one after another. When done: "Vorschau erstellt" with "Folien
   erzeugen", "Regeln debuggen" (the debug view, wide screens only), "Regeln
   editieren" and "Einstellungen"; the first three also at the end of the
   preview.
4. Changes in the preview (song version, checkboxes, day in the church year) and
   rules saved in the debug view update it at once ("Vorschau aktualisiert").
   Saving in the rule editor goes to the preview and makes it with the new
   rules. What was read from ChurchTools in the last 5 minutes is used again;
   "Vorschau (neu) erstellen" reads everything again.
5. "Folien erzeugen" builds exactly this preview: the page then shows only the
   steps with the number of slides made so far, and the result.

- It is only reachable on this PC (`http://127.0.0.1:8790`) and only with the link
  the program opens on start. It works once; afterwards the address is enough in
  the same browser, for another one the program window shows a new link. Keep the
  window open; quit with Ctrl+C.
- **Port**: save it under "Programm" (used from the next start on) or pass
  `--port` once.
- **PowerPoint template** (`.potx`, `.potm` or `.pptx`): choose its path; the
  file stays where it is. The path applies to everybody in the campus, so
  everybody should be able to reach it. Macros of a `.potm` never get into the
  presentation.
- **Output directory** ("Zielordner"): every new presentation is also stored here,
  with `create` as well. The setting is personal; nothing is deleted there.
- **Song directory** (applies to the whole campus, default `lieder/` in the
  campus directory): for songs without a song book number, presentations named
  like the song are searched there, subdirectories included. A file with exactly
  the song name (case and spaces aside) is used directly; otherwise the preview
  offers the similar files and asks which version applies – the presentation is
  only created after the choice ("Ohne Liedfolien" is possible). Any other file
  can be chosen, too. In the terminal (`create`) the program asks the same way.
- "Texte aus dem Ablauf zeigen" shows in blue what exactly the running plan says
  (title, linked song, note). The browser remembers the setting.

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
  lieder/              song slides (.pptx), file name = name of the song (unless songs_dir is set)
  foliensaetze/        created presentations: "yyyy-mm-dd Gottesdienst.pptx";
                       an existing one becomes "yyyy-mm-dd Gottesdienst <n>.bak.pptx"
```

Everybody with access to the directory uses and changes the same data. The
personal login is stored separately, encrypted, in the user profile.

| Setting | Meaning | Default |
| --- | --- | --- |
| `editor_group` | ChurchTools group whose members may use the program (empty = everybody) | `Folieneditoren` |
| `service_names` | an event is a service when its name contains one of these words | `Gottesdienst`, `Godi` |
| `preacher_service` | beginning of the name of the preaching duty | `Predigt` |
| `template` | PowerPoint template: file in the campus directory or full path | `vorlage.potx` |
| `songs_dir` | directory with song slides: in the campus directory or full path (empty = `lieder`) | empty |
| `birthday_group` | ChurchTools group of the persons who agreed to the publication of their birthday (empty = person field "Geburtsdatum veröffentlichen") | empty |
| `birthdays_without_consent` | without a consent group: also birthdays whose field "Geburtsdatum veröffentlichen" is still no or empty | `false` |
| `news_title` | title of the post with the parish news, `*` = any text (empty = default) | `Gemeinde-News *` |
| `birthday_post_title` | title of the post with the birthdays | `Geburtstagskinder*` |
| `image_model` | ComfyUI model (checkpoint) for the picture of the sermon (empty = default) | `flux1-dev-fp8.safetensors` |
| `image_prompt` | prompt for that picture; `<bibelstelle>`, `<titel>` and `<bibeltext>` are replaced (empty = default) | see below |
| `pastor_group` | ChurchTools group of the full-time pastors whose absences are shown | empty |
| `group_calendars` | group calendars shown without checking who can see them | none |
| `keep_months` | a presentation is deleted this many months after its last change or the service, as soon as a new one is created (1–120) | `6` |

The group guards the use of the program. Who can open the files themselves is
decided by the permissions of the directory.

## Rules

The easiest way is "Regeln editieren" in the web interface: position, slide
template and content are chosen from menus. They offer the titles of your recent
running plans, usual positions and all slide templates of the template file.
Comments in the file are kept; the former version is stored as `regeln.txt.bak`.

On a wide screen **"Regeln debuggen"** (in the finished preview) shows the running
plan of the chosen service: on the left each position with its text from
ChurchTools and the slides it produces, on the right the rules that apply to it.
The rules can be edited there; every change is tried at once, it is saved only
with "Regeln speichern". Rules that apply to no position are listed below. When
no rule fits a position, "Neue Regel" creates one that does (a name from the
title, "Lied" or the number of the position).

The file can also be edited directly. Each line of `regeln.txt` has three fields:

```text
"position/name"  "slide template"     "content"
"VOR"            "Begrüßung"          "Tagesvers, Lieder"
"Lied"           "Lied Gesangbuch"    "Lied"
"Kaffee"         ""                   "Statisch-Kirchenkaffee"
```

Neutral starter files: [regeln.example.txt](regeln.example.txt) and
[example.potx](example.potx). The template has no logos or congregation data
and uses Arial.

- **Position**: `VOR` (before), `NACH` (after), a number, or a word of the title
  (`*` = any characters). The first matching name applies; several lines with
  the same name all apply. `*` alone fits every remaining position with a title
  (headers excepted), so it belongs at the end. `Kollektelied` fits songs with
  "Kollekte" in the note, in the title in front of the colon or in brackets at the
  end (`Lied zur Kollekte: …`, `Großer Gott GB 331 (Kollekte)`) and comes before
  all other rules, `Lied` included.
- **Slide template**: name of the slide layout in the template file; empty for
  `Keine Folie`, not needed in lines with only `Vorziehen-…`.
- **Content**: one or more, separated by commas:

| Content | Result |
| --- | --- |
| `Tagesvers` | verse of the week from kirchenjahr-evangelisch.de in text box 1 |
| `Lieder` | all song book numbers in text box 2; without numbers the label is covered |
| `Lied` | number, verses and name; songs without a GB number get their own slides (without embedded objects and linked files) |
| `Sonderlied` | song without number: the text between " - " in the title and/or the note as song name, label "Lied-Nr." covered (e.g. `Lied: - instrumental -`; default template "Lied Gesangbuch") |
| `Kollektelied` | number and verses in text box 1 (`Lied 331, 1-3`), song name in text box 2, without the collection marks (default template "Lied Gesangbuch Kollekte") |
| `Lesung` | "Lesung:" and the Bible passage |
| `Predigt` | slide for the sermon, chosen in the preview (see [Sermon](#sermon)) |
| `Titel übernehmen` | title of the position in the title box of the slide (default template "Informationen"), centred in the format of the other headings, e.g. with `*` for special positions |
| `NächsterGoDi` | day, time and preacher of the next service |
| `Geburtstage` | birthdays: tab, day (`So 20.12.`), tab, name (hanging indent 5.5 cm, tab stops right at 5.0 cm and left at 5.5 cm; two columns from 7 names), from the day of the service up to and including the next service |
| `Aktivitäten` | appointments of the campus and absences of the full-time pastors, 7 days from the day of the service, plus the week program of the parish news; without any, the slide stays without entries |
| `Vorschau` | events after the day of the service from the parish news ("date event", without the description after a colon): the dates right-aligned up to where the longest one ends, the events 0.5 cm after them (hanging indent as for birthdays); dates written alike ("04.01" → "4.1.", "22-23.01." → "22.-23.1."); default template "Vorschau" |
| `Statisch-<template>` | slide with this template, without text (`Statisch` alone: template of the 2nd field) |
| `Vorziehen-<template>` | slide with this template, without text, in front of this position when there was none yet – e.g. `Vorziehen-Hören` at "Lesung" when "Hören" is missing in the running plan. In the editor the pulled template is chosen right next to the content |
| `Letzte kopieren` | copies the slide with this template from the presentation of another service nearest in date – in `foliensaetze/` and in the personal output directory (there every `.pptx` whose name begins with the date, e.g. `2026-10-18 Gottesdienst-v2.pptx`); current version before `.bak`, slides with embedded objects are skipped; none found: the template without text |
| `Keine Folie` | deliberately no slide, e.g. to keep `*` from catching this position; stands alone, slide template empty |

Song number and verses are searched in the title, the linked song and the note,
e.g. `GB 42,1-4`, `42 GB`, `GB 42 Str. 1+3`; `EB` counts like `GB`. Titles like `Eröffnungslied: Es ist ein Ros entsprungen` or
`Lobpreis-Lied: …` are songs; when the note then holds only a number with verses
(`164, 1 - 3` or `164`), it is the song book number. With a linked song the
first number counts as number only when it cannot be a verse: greater than the
next number (`164, 1 - 3`) or alone and above 20 (`164`); `1, 3` or `2` are verses there. A number in
front of the title (`3. Eingangslied`) is ignored, unless it belongs to a Bible
book (`1. Korinther 13`).

Bible references on the reading slide and with the verse of the week are written
uniformly: the book written out, chapter and verses with ", ", ranges with "-",
further verses or ranges with "+", a new chapter after "-" or "+" – e.g.
`Phil 4,4.5b` → `Philipper 4, 4+5b`, `Lk 1,21-2,3; 3,10` → `Lukas 1, 21-2, 3+3, 10`.
Unknown books and unreadable references stay as they are. The reference of the
verse of the week is italic.

### Birthdays and activities

Groups and calendars are set in the web interface under "Geburtstage und
Aktivitäten". Long lists are divided into several slides; what is missing is
listed under "Bitte prüfen".

- **Birthdays** show only active members of the consent group who are assigned to
  the campus. Leaders of this group count as agreeing, too. Without a group the
  person field "Geburtsdatum veröffentlichen" decides (yes, as checkbox, option or
  text): for all persons of the campus and for the members of the pastor group,
  even when they belong to another campus. The checkbox "Auch Geburtstage zeigen,
  bei denen …" also includes persons whose field is still no or empty. If the name of the
  slide template contains "Geburtstag", the text has no heading. For that, copy the layout "Vorschau" in the template file and
  change its name and heading.
- **Activities** come from the church calendars of the campus and from group
  calendars that all church members can see. This counts as confirmed when every
  member status of the campus has the permission for the calendar in ChurchTools.
  Other calendars can be released explicitly. Appointments marked as internal
  and canceled services are left out.
- **Absences** are shown without the reason. Your account needs the permission to
  see them in ChurchTools; otherwise they are missing without a notice.

### Posts as a second source

The program reads the newest post of the campus before the service whose title
fits `news_title` or `birthday_post_title` (web interface: "Geburtstage und
Aktivitäten"). These sections of the parish news count (bold line as heading,
entries begin with the date):

| Section | Slide |
|---|---|
| `Wochenprogramm 03.-09.01.` (lines `So 10:30 Uhr …`) | Aktivitäten, 7 days from the service |
| `Besondere Veranstaltungen`, `Terminvorschau`, `Vorschau` | Vorschau, events after the day of the service |
| `Geburtstagskinder` | Geburtstage, 7 days from the day of the service |

The birthday post is a list `dd.mm. Name` like the section "Geburtstagskinder".
Entries of different sources are the same when the day (and a time) agree and
one text contains the other (ignoring punctuation, times and case). The preview
of the web interface shows each entry with a checkbox and its sources. An entry
missing in a source that has entries for its day is highlighted and not
checked; absences are always checked. Sources without entries do not count.
When creating in the terminal only what all sources have is used; the rest is
listed in the notes.

### Sermon

For a position with the content `Predigt` the preview offers these options;
several can be ticked, their slides follow one another in the deck for the
preacher to choose from:

| Choice | Slide |
|---|---|
| Fester Text „Predigt“ | no text: the layout "Predigt" of the template shows the word (as before) |
| Titel aus dem Ablauf | the title of the position as heading, e.g. "Predigt zur Jahreslosung Jeremia 41,10" |
| Deutscher Predigttext | the passage as heading, the Bible text in *Hoffnung für alle* (HFA), the name of the translation in italics below it |
| Zweisprachig | HFA and the *New International Version* (NIV) side by side, the same verses on each slide |
| Bild und Titel | a picture created by ComfyUI behind the slide, the title in front of it |

The last three need a complete Bible passage (book, chapter and verse, e.g.
`Jeremia 41,10` or `1. Kor 13,4-7`) in the title or the note of the position.
Bibleserver.com offers no interface for the texts, and its licences cover only
its own pages, so the program does not fetch them: the preview links to the
passage on bibleserver.com, the text is copied from there and pasted. The verse
numbers divide long passages over several slides (they are not shown).

The headings take the place of the fixed heading "Predigt" of the layout, in its
format (red, bold, centred); a long heading gets smaller to fit into one line.

The picture is made by a ComfyUI on this computer (settings "Bild zur Predigt":
address, personal, default `http://127.0.0.1:8188`; model and prompt for the
campus). "Bild erzeugen" in the preview sends the prompt; the picture (format of
the slides) is stored and used until a new one is made. Default prompt:
"Erstelle ein Bild als Hintergrundfolie für eine Predigt zu <bibelstelle>. Das
Format ist 16:9 und der normale Folienhintergrund ist Weiß. Auf dem Bild soll
kein Text zu sehen sein. Wenn sinnvoll eine zeitgenössische, fotorealistische
Darstellung der Kernszene oder Kernaussage." Flux models get the settings of
Flux (guidance 3.5, 20 steps, `schnell`: 4), others those of SDXL.

Choice, texts and picture are stored per service in `predigten/` of the campus
directory (`2027-01-03.json`, `2027-01-03.png`), also for `create` in the
terminal, and deleted like the presentations after `keep_months`.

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
