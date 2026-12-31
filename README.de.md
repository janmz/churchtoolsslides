# churchtools-slides

*English version: [README.md](README.md)*

Erstellt aus dem Ablauf des nächsten Gottesdienstes in ChurchTools einen
PowerPoint-Foliensatz – mit eurer Vorlage und euren Regeln. PowerPoint wird zum
Erstellen nicht benötigt.

## Schnellstart

1. Gemeinsames Arbeitsverzeichnis anlegen (z. B. auf einem Netzlaufwerk).
2. `churchtools-slides.exe` auf dem eigenen PC ablegen, eine Verknüpfung dazu
   anlegen und in deren Eigenschaften bei „Ausführen in“ das Arbeitsverzeichnis
   eintragen. Das Programm nicht in das gemeinsame Verzeichnis legen: Wer dort
   schreiben darf, könnte es austauschen.
3. Verknüpfung doppelklicken. Im Browser öffnet sich die Oberfläche; dort beim
   ersten Mal anmelden und für eine neue Gemeinde die berechtigte
   ChurchTools-Gruppe (Vorschlag: `Folieneditoren`) und die PowerPoint-Vorlage
   auswählen.

Danach genügt: starten, Datum wählen, „Vorschau erstellen“, „Folien erzeugen“.
Was zu prüfen ist (z. B. fehlende Predigtperson), steht unter „Bitte prüfen“.

## Oberfläche im Browser

Die Seite folgt dem Ablauf der Arbeit:

1. **Gottesdienst** wählen: Die Liste zeigt die nächsten 3 Gottesdienste ab
   heute (einer, der gerade läuft, gehört dazu); der erste ist vorgewählt.
   Für andere Tage gibt es im Terminal `create --date`.
2. Darunter steht, was zu tun ist: „Folien sind erstellt!“ mit „Vorschau neu
   erstellen“, wenn es für den Tag schon einen Foliensatz gibt, sonst „Vorschau
   erstellen“; dazu immer „Regeln editieren“ und „Einstellungen“ (eigene
   Ansichten, zurück mit „Zurück zum Foliensatz“).
3. Während die Vorschau entsteht, zeigt eine Zeile über ihr, was gerade gelesen
   wird; die Folien bauen sich danach nacheinander auf. Fertig: „Vorschau
   erstellt“ mit „Folien erzeugen“, „Regeln debuggen“ (die Debug-Ansicht, nur
   auf breitem Bildschirm), „Regeln editieren“ und „Einstellungen“; die ersten
   drei auch am Ende der Vorschau.
4. Änderungen in der Vorschau (Liedfassung, Haken, Tag im Kirchenjahr) und
   in der Debug-Ansicht gespeicherte Regeln aktualisieren sie sofort („Vorschau
   aktualisiert“). Speichern im Regeleditor wechselt zur Vorschau und erzeugt
   sie mit den neuen Regeln. Dafür wird wiederverwendet, was in den letzten
   5 Minuten aus ChurchTools gelesen wurde; „Vorschau (neu) erstellen“ liest
   alles neu.
5. „Folien erzeugen“ baut genau diese Vorschau: Die Seite zeigt nur noch die
   Schritte mit der Zahl der erzeugten Folien und danach das Ergebnis.

- Sie ist nur auf diesem PC erreichbar (`http://127.0.0.1:8790`) und nur über den
  Link, den das Programm beim Start öffnet. Er gilt einmal; danach genügt im
  selben Browser die Adresse, für einen anderen zeigt das Programmfenster einen
  neuen Link. Das Fenster offen lassen; Beenden mit Strg+C.
- **Port**: unter „Programm“ speichern (gilt ab dem nächsten Start) oder einmalig
  mit `--port` angeben.
- **PowerPoint-Vorlage** (`.potx`, `.potm` oder `.pptx`): Pfad auswählen, die
  Datei bleibt, wo sie liegt. Der Pfad gilt für alle in der Gemeinde, sollte also
  für alle erreichbar sein. Makros einer `.potm` kommen nie in den Foliensatz.
- **Zielordner**: Hier wird jeder neue Foliensatz zusätzlich gespeichert, auch
  bei `create`. Die Einstellung gilt nur für dich; gelöscht wird dort nichts.
- **Liedordner** (gilt für die ganze Gemeinde, Standard `lieder/` im Ordner der
  Gemeinde): Für Lieder ohne Gesangbuchnummer werden dort, auch in
  Unterordnern, PowerPoint-Dateien mit dem Liednamen gesucht. Heißt eine Datei
  genau wie das Lied (Groß-/Kleinschreibung und Leerzeichen egal), wird sie
  direkt verwendet; sonst zeigt die Vorschau die ähnlichen Dateien und fragt,
  welche Fassung gilt – erstellt wird erst nach der Wahl („Ohne Liedfolien“ ist
  möglich). Jede andere Datei lässt sich ebenfalls wählen. Im Terminal
  (`create`) fragt das Programm genauso.
- „Texte aus dem Ablauf zeigen“ zeigt in der Vorschau blau, was genau im Ablauf
  steht (Titel, verknüpftes Lied, Bemerkung). Die Einstellung merkt sich der
  Browser.

## Befehle

| Befehl | Zweck |
| --- | --- |
| `churchtools-slides serve` | Oberfläche im Browser (auch per Doppelklick); `--port`, `--no-browser` |
| `churchtools-slides` | Folien für den nächsten Gottesdienst, im Terminal |
| `… --date 2026-12-24` | Gottesdienst an einem bestimmten Tag |
| `… --dry-run` | nur anzeigen, welche Folien entstehen |
| `… layouts` | Folientemplates und Textfelder der Vorlage |
| `… decks` | gespeicherte Foliensätze |
| `… setup init` / `setup test` | Anmeldung einrichten / prüfen |

Für alle Befehle: `--campus` (andere Gemeinde), `--dir` (anderes
Arbeitsverzeichnis), `--config` (andere Anmeldedatei).

## Arbeitsverzeichnis

```text
gemeinden/<name>-<id>/
  einstellungen.json   Einstellungen der Gemeinde
  vorlage.potx         PowerPoint-Vorlage (nur bei Einrichtung im Terminal)
  regeln.txt           Regelwerk
  lieder/              Liedfolien (.pptx), Dateiname = Name des Liedes (außer songs_dir ist gesetzt)
  foliensaetze/        fertige Foliensätze: „yyyy-mm-dd Gottesdienst.pptx“; ein
                       vorhandener heißt danach „yyyy-mm-dd Gottesdienst <Nr>.bak.pptx“
```

Alle mit Zugriff auf das Verzeichnis nutzen und ändern dieselben Daten. Die
persönliche Anmeldung liegt getrennt davon und verschlüsselt im Benutzerprofil.

| Einstellung | Bedeutung | Standard |
| --- | --- | --- |
| `editor_group` | ChurchTools-Gruppe, deren Mitglieder das Programm nutzen dürfen (leer = alle) | `Folieneditoren` |
| `service_names` | Ein Termin ist ein Gottesdienst, wenn sein Name eines dieser Wörter enthält | `Gottesdienst`, `Godi` |
| `preacher_service` | Anfang des Dienstnamens für die Predigt | `Predigt` |
| `template` | PowerPoint-Vorlage: Datei im Ordner der Gemeinde oder vollständiger Pfad | `vorlage.potx` |
| `songs_dir` | Ordner mit Liedfolien: im Ordner der Gemeinde oder vollständiger Pfad (leer = `lieder`) | leer |
| `birthday_group` | ChurchTools-Gruppe der Personen, die der Veröffentlichung ihres Geburtstags zugestimmt haben (leer = Personenfeld „Geburtsdatum veröffentlichen“) | leer |
| `birthdays_without_consent` | ohne Zustimmungsgruppe auch Geburtstage, bei denen „Geburtsdatum veröffentlichen“ noch auf Nein steht oder leer ist | `false` |
| `pastor_group` | ChurchTools-Gruppe der hauptamtlichen Pfarrer, deren Abwesenheiten gezeigt werden | leer |
| `group_calendars` | Gruppenkalender, die ohne Prüfung der Sichtbarkeit gezeigt werden | keine |
| `news_title` | Titel des Beitrags mit den Gemeinde-News, `*` = beliebiger Text (leer = Standard) | `Gemeinde-News *` |
| `birthday_post_title` | Titel des Beitrags mit den Geburtstagen | `Geburtstagskinder*` |
| `image_model` | ComfyUI-Modell (Checkpoint) für das Bild zur Predigt (leer = Standard) | `flux1-dev-fp8.safetensors` |
| `image_prompt` | Prompt für dieses Bild; `<bibelstelle>`, `<titel>` und `<bibeltext>` werden ersetzt (leer = Standard) | siehe unten |
| `keep_months` | So viele Monate nach der letzten Änderung bzw. dem Gottesdienst wird ein Foliensatz gelöscht, sobald ein neuer erstellt wird (1–120) | `6` |

Die Gruppe schützt die Nutzung des Programms. Wer die Dateien selbst öffnen
darf, bestimmen die Rechte des Verzeichnisses.

## Regeln

Am einfachsten in der Oberfläche unter „Regeln editieren“: Ablaufposition,
Folientemplate und Inhalt werden aus Menüs gewählt. Angeboten werden die Titel aus
euren letzten Abläufen, übliche Ablaufpositionen und alle Folientemplates der
Vorlage. Kommentare in der Datei bleiben erhalten, die vorige Fassung liegt danach
als `regeln.txt.bak` daneben.

Auf einem breiten Bildschirm zeigt **„Regeln debuggen“** (in der fertigen
Vorschau) den Ablauf des
gewählten Gottesdienstes: links jeder Ablaufpunkt mit seinem Text aus ChurchTools
und den Folien, die daraus entstehen, rechts die Regeln, die für ihn gelten. Die
Regeln lassen sich dort bearbeiten; jede Änderung wird sofort ausprobiert,
gespeichert wird erst mit „Regeln speichern“. Regeln, die für keinen Punkt gelten,
stehen unten. Passt auf einen Punkt keine Regel, legt „Neue Regel“ eine an, die
für ihn gilt (Name aus dem Titel, „Lied“ oder die Nummer des Punkts).

Die Datei lässt sich auch direkt bearbeiten. Jede Zeile in `regeln.txt` hat drei
Angaben:

```text
"Ablaufposition/Name"  "Folientemplate"     "Inhaltsbeschreibung"
"VOR"                  "Begrüßung"          "Tagesvers, Lieder"
"Lied"                 "Lied Gesangbuch"    "Lied"
"Kaffee"               ""                   "Statisch-Kirchenkaffee"
```

Neutrale Startdateien: [regeln.example.txt](regeln.example.txt) und
[example.potx](example.potx). Die Vorlage enthält keine Logos oder
Gemeindedaten und verwendet Arial.

- **Ablaufposition**: `VOR`, `NACH`, eine Nummer oder ein Wort aus dem Titel
  (`*` = beliebige Zeichen). Es gilt der erste passende Name; mehrere Zeilen mit
  demselben Namen gelten alle. `*` allein passt auf jeden übrigen Ablaufpunkt
  mit Titel (außer Überschriften) und gehört deshalb ans Ende. `Kollektelied`
  passt auf Lieder mit „Kollekte“ in der Bemerkung, im Titel vor dem Doppelpunkt
  oder in Klammern am Ende (`Lied zur Kollekte: …`, `Großer Gott GB 331
  (Kollekte)`) und gilt vor allen anderen Regeln, auch vor `Lied`.
- **Folientemplate**: Name des Folienlayouts in der Vorlage; bei `Keine Folie`
  leer, bei Zeilen nur mit `Vorziehen-…` nicht nötig.
- **Inhalt**: einer oder mehrere, mit Komma getrennt:

| Inhalt | Ergebnis |
| --- | --- |
| `Tagesvers` | Wochenspruch von kirchenjahr-evangelisch.de im 1. Textfeld |
| `Lieder` | alle Gesangbuchnummern im 2. Textfeld; ohne Nummern wird die Beschriftung verdeckt |
| `Lied` | Nummer, Strophen und Name; ohne GB-Nummer werden eigene Liedfolien eingefügt (ohne eingebettete Objekte und verknüpfte Dateien) |
| `Sonderlied` | Lied ohne Nummer: der Text zwischen „ - “ im Titel und/oder die Bemerkung als Liedname, Beschriftung „Lied-Nr.“ verdeckt (z. B. `Lied: - instrumental -`; Standard-Template „Lied Gesangbuch“) |
| `Kollektelied` | Nummer und Strophen im 1. (`Lied 331, 1-3`), Liedname im 2. Textfeld, ohne Kollekte-Angaben (Standard-Template „Lied Gesangbuch Kollekte“) |
| `Lesung` | „Lesung:“ und Bibelstelle |
| `Predigt` | Folie zur Predigt, in der Vorschau wählbar (siehe [Predigt](#predigt)) |
| `Titel übernehmen` | Titel des Ablaufpunkts im Titelfeld der Folie (Standard-Template „Informationen“), mittig im Format der übrigen Überschriften, z. B. mit `*` für besondere Ablaufpunkte |
| `NächsterGoDi` | Tag, Uhrzeit und Predigt des nächsten Gottesdienstes |
| `Geburtstage` | Tabulator, Tag (`So 20.12.`), Tabulator, Name (hängend 5,5 cm, Tabstopps rechts 5,0 cm und links 5,5 cm; ab 7 Namen zweispaltig), vom Tag des Gottesdienstes bis zum nächsten Gottesdienst einschließlich |
| `Aktivitäten` | Termine der Gemeinde und Abwesenheiten der hauptamtlichen Pfarrer, 7 Tage ab dem Tag des Gottesdienstes, dazu das Wochenprogramm der Gemeinde-News; ohne Termine bleibt die Folie ohne Einträge |
| `Vorschau` | Termine nach dem Tag des Gottesdienstes aus den Gemeinde-News („Datum Termin“, ohne die Beschreibung nach einem Doppelpunkt): Daten rechtsbündig bis zum Ende des längsten Datums, die Termine 0,5 cm dahinter (hängender Einzug wie bei den Geburtstagen); Daten einheitlich geschrieben („04.01“ → „4.1.“, „22-23.01.“ → „22.-23.1.“); Standard-Folientemplate „Vorschau“ |
| `Statisch-<Template>` | Folie mit diesem Template, ohne Text (`Statisch` allein: Template aus der 2. Angabe) |
| `Vorziehen-<Template>` | Folie mit diesem Template ohne Text vor diesem Ablaufpunkt, wenn es bisher keine gab – z. B. bei „Lesung“ `Vorziehen-Hören`, falls „Hören“ im Ablauf fehlt. Im Editor wird das vorzuziehende Template direkt neben dem Inhalt gewählt |
| `Letzte kopieren` | kopiert die Folie mit diesem Template aus dem zeitlich nächsten Foliensatz eines anderen Gottesdienstes – in `foliensaetze/` und im persönlichen Zielordner (dort jede `.pptx`, deren Name mit dem Datum beginnt, z. B. `2026-10-18 Gottesdienst-v2.pptx`); aktuelle Fassung vor `.bak`, Folien mit eingebetteten Objekten werden übersprungen; nichts gefunden: Template ohne Text |
| `Keine Folie` | bewusst keine Folie, z. B. damit `*` diesen Punkt nicht erfasst; steht allein, Folientemplate leer |

Liednummer und Strophen werden im Titel, im verknüpften Lied und in der
Bemerkung gesucht, z. B. `GB 42,1-4`, `42 GB`, `GB 42 Str. 1+3`; `EB` gilt wie
`GB`. Titel wie `Eröffnungslied: Es ist ein Ros entsprungen` oder
`Lobpreis-Lied: …` sind Lieder; steht dann in der Bemerkung nur eine Zahl mit
Strophen (`164, 1 - 3` oder `164`), ist das die Gesangbuchnummer. Bei
verknüpftem Lied gilt die erste Zahl nur als Nummer, wenn sie keine Strophe sein
kann: größer als die folgende Zahl (`164, 1 - 3`) oder allein und größer als 20
(`164`); `1, 3` oder `2` sind dort Strophen. Eine Nummerierung vor dem Titel (`3. Eingangslied`) wird nicht beachtet,
außer sie gehört zu einem Bibelbuch (`1. Korinther 13`).

Bibelstellen auf der Lesungsfolie und beim Wochenspruch werden einheitlich
geschrieben: Buch ausgeschrieben, Kapitel und Verse mit „, “, Bereiche mit „-“,
weitere Verse oder Bereiche mit „+“, ein neues Kapitel nach „-“ oder „+“ – z. B.
`Phil 4,4.5b` → `Philipper 4, 4+5b`, `Lk 1,21-2,3; 3,10` → `Lukas 1, 21-2, 3+3, 10`.
Unbekannte Bücher und unlesbare Angaben bleiben, wie sie sind. Die Angabe zum
Wochenspruch steht kursiv.

### Geburtstage und Aktivitäten

Die Gruppen und Kalender werden in der Oberfläche unter „Geburtstage und
Aktivitäten“ eingestellt. Lange Listen verteilen sich auf mehrere Folien; was
fehlt, steht unter „Bitte prüfen“.

- **Geburtstage** zeigen nur aktive Mitglieder der Zustimmungsgruppe, die der
  Gemeinde zugeordnet sind. Auch Leitende dieser Gruppe gelten als zustimmend.
  Ist keine Gruppe eingestellt, entscheidet das Personenfeld „Geburtsdatum
  veröffentlichen“ (Ja, als Kontrollkästchen, Auswahl oder Text): bei allen
  Personen der Gemeinde und bei den Mitgliedern der Pfarrer-Gruppe, auch wenn
  diese einer anderen Gemeinde zugeordnet sind. Mit dem Kästchen „Auch
  Geburtstage zeigen, bei denen …“ zählen auch Personen, bei denen das Feld noch
  auf Nein steht oder leer ist.
  Enthält der Name des Folientemplates „Geburtstag“, entfällt die Überschrift im
  Text. Dafür in der Vorlage das Layout
  „Vorschau“ kopieren und Namen und Überschrift ändern.
- **Aktivitäten** kommen aus den Gemeindekalendern der Gemeinde und aus
  Gruppenkalendern, die alle Gemeindemitglieder sehen. Das gilt als bestätigt,
  wenn in ChurchTools jeder Mitgliedsstatus der Gemeinde das Recht für den
  Kalender hat. Andere Kalender lassen sich ausdrücklich freigeben. Als intern
  gekennzeichnete Termine und abgesagte Gottesdienste entfallen.
- **Abwesenheiten** erscheinen ohne Grund. Das eigene Konto braucht in
  ChurchTools das Recht, sie zu sehen; sonst fehlen sie ohne Hinweis.

### Beiträge als zweite Quelle

Gelesen wird je der neueste Beitrag des Standorts vor dem Gottesdienst, dessen
Titel zu `news_title` bzw. `birthday_post_title` passt (Oberfläche: „Geburtstage
und Aktivitäten“). Aus den Gemeinde-News zählen diese Abschnitte (fette Zeile
als Überschrift, Einträge beginnen mit dem Datum):

| Abschnitt | Folie |
|---|---|
| `Wochenprogramm 03.-09.01.` (Zeilen `So 10:30 Uhr …`) | Aktivitäten, 7 Tage ab dem Gottesdienst |
| `Besondere Veranstaltungen`, `Terminvorschau`, `Vorschau` | Vorschau, Termine nach dem Gottesdiensttag |
| `Geburtstagskinder` | Geburtstage, 7 Tage ab dem Gottesdiensttag |

Der Beitrag mit den Geburtstagen ist eine Liste `dd.mm. Name` wie der Abschnitt
„Geburtstagskinder“. Einträge verschiedener Quellen gelten als gleich, wenn
der Tag (und eine Uhrzeit) übereinstimmt und ein Text den anderen enthält
(ohne Satzzeichen, Uhrzeiten und Groß-/Kleinschreibung). Die Vorschau der
Oberfläche zeigt jeden Eintrag mit Haken und Quelle. Ein Eintrag, der in einer
Quelle fehlt, die für seinen Tag Einträge hat, ist hervorgehoben und nicht
angehakt; Abwesenheiten sind immer angehakt. Quellen ohne Einträge zählen
nicht. Beim Erstellen im Terminal kommt nur, was in allen Quellen steht; der
Rest steht unter den Hinweisen.

### Predigt

Für einen Ablaufpunkt mit dem Inhalt `Predigt` bietet die Vorschau diese
Optionen an; mehrere können angehakt werden, ihre Folien kommen nacheinander in
den Foliensatz (zur Auswahl durch den Prediger):

| Auswahl | Folie |
|---|---|
| Fester Text „Predigt“ | kein Text: das Layout „Predigt“ der Vorlage zeigt das Wort (wie bisher) |
| Titel aus dem Ablauf | der Titel des Ablaufpunkts als Überschrift, z. B. „Predigt zur Jahreslosung Jeremia 41,10“ |
| Deutscher Predigttext | die Bibelstelle als Überschrift, der Bibeltext in *Hoffnung für alle* (HFA), darunter kursiv der Name der Übersetzung |
| Zweisprachig | HFA und *New International Version* (NIV) nebeneinander, auf jeder Folie dieselben Verse |
| Bild und Titel | ein von ComfyUI erzeugtes Bild hinter der Folie, davor der Titel |

Die letzten drei brauchen im Titel oder in der Bemerkung des Ablaufpunkts eine
vollständige Bibelstelle (Buch, Kapitel und Vers, z. B. `Jeremia 41,10` oder
`1. Kor 13,4-7`). Bibleserver.com bietet keine Schnittstelle für die Texte, und
seine Lizenzen gelten nur für die eigenen Seiten; darum holt das Programm sie
nicht selbst: Die Vorschau verlinkt die Stelle auf bibleserver.com, dort wird der
Text kopiert und eingefügt. An den Versnummern werden lange Abschnitte auf
mehrere Folien verteilt (auf den Folien stehen sie nicht).

Die Überschriften stehen an der Stelle der festen Überschrift „Predigt“ des
Layouts und in deren Format (rot, fett, mittig); eine lange Überschrift wird
kleiner, damit sie in eine Zeile passt.

Das Bild erzeugt ein ComfyUI auf diesem Rechner (Einstellungen „Bild zur
Predigt“: Adresse persönlich, Standard `http://127.0.0.1:8188`; Modell und Prompt
für die Gemeinde). „Bild erzeugen“ in der Vorschau schickt den Prompt; das Bild
(im Format der Folien) wird gespeichert und verwendet, bis ein neues entsteht.
Standard-Prompt: „Erstelle ein Bild als Hintergrundfolie für eine Predigt zu
<bibelstelle>. Das Format ist 16:9 und der normale Folienhintergrund ist Weiß.
Auf dem Bild soll kein Text zu sehen sein. Wenn sinnvoll eine zeitgenössische,
fotorealistische Darstellung der Kernszene oder Kernaussage.“ Flux-Modelle
bekommen die Einstellungen für Flux (Guidance 3,5, 20 Schritte, `schnell`: 4),
andere die für SDXL.

Auswahl, Texte und Bild werden je Gottesdienst in `predigten/` im Ordner der
Gemeinde gespeichert (`2027-01-03.json`, `2027-01-03.png`), gelten auch für
`create` im Terminal und werden wie die Foliensätze nach `keep_months` gelöscht.

## Aus dem Quelltext bauen

Go ab 1.25; die Bibliothek
[churchtools-utilities](https://github.com/janmz/churchtools-utilities) muss
daneben in `../utilities` liegen:

```bash
go build -o churchtools-slides.exe .
```

## Lizenz

MIT mit Namensnennung, siehe [LICENSE](LICENSE). Donationware: Wenn das Programm
hilft, freut sich die CFI Kinderhilfe über eine Spende:
<https://cfi-kinderhilfe.de/?q=VAYASLIDES>
