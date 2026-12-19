# churchtools-slides

*English version: [README.md](README.md)*

Erstellt aus dem Ablauf des nächsten Gottesdienstes in ChurchTools einen
PowerPoint-Foliensatz – mit eurer Vorlage und euren Regeln. PowerPoint wird zum
Erstellen nicht benötigt.

## Schnellstart

1. Gemeinsames Arbeitsverzeichnis anlegen (z. B. auf einem Netzlaufwerk) und die
   PowerPoint-Vorlage (`.potx`) hineinlegen.
2. `churchtools-slides.exe` auf dem eigenen PC ablegen, eine Verknüpfung dazu
   anlegen und in deren Eigenschaften bei „Ausführen in“ das Arbeitsverzeichnis
   eintragen. Dann die Verknüpfung starten. Das Programm nicht in das gemeinsame
   Verzeichnis legen: Wer dort schreiben darf, könnte es austauschen.
3. Beim ersten Start: ChurchTools-Instanz und Anmeldung eingeben. Wer keiner
   Gemeinde zugeordnet ist, wählt sie aus. Für eine neue Gemeinde wird die
   berechtigte ChurchTools-Gruppe abgefragt (Vorschlag: `Folieneditoren`).

Danach genügt der Start: Das Programm sucht den nächsten Gottesdienst, erstellt
die Folien und nennt die fertige Datei. Was zu prüfen ist (z. B. fehlende
Predigtperson), steht am Ende unter „Bitte prüfen“.

## Befehle

| Befehl | Zweck |
| --- | --- |
| `churchtools-slides` | Folien für den nächsten Gottesdienst |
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
  vorlage.potx         PowerPoint-Vorlage
  regeln.txt           Regelwerk
  lieder/              Liedfolien (.pptx), Dateiname = Name des Liedes
  foliensaetze/        fertige Foliensätze
```

Alle mit Zugriff auf das Verzeichnis nutzen und ändern dieselben Daten. Die
persönliche Anmeldung liegt getrennt davon und verschlüsselt im Benutzerprofil.

| Einstellung | Bedeutung | Standard |
| --- | --- | --- |
| `editor_group` | ChurchTools-Gruppe, deren Mitglieder das Programm nutzen dürfen (leer = alle) | `Folieneditoren` |
| `service_names` | Ein Termin ist ein Gottesdienst, wenn sein Name eines dieser Wörter enthält | `Gottesdienst`, `Godi` |
| `preacher_service` | Anfang des Dienstnamens für die Predigt | `Predigt` |
| `keep_months` | So viele Monate nach der letzten Änderung bzw. dem Gottesdienst wird ein Foliensatz gelöscht, sobald ein neuer erstellt wird (1–120) | `6` |

Die Gruppe schützt die Nutzung des Programms. Wer die Dateien selbst öffnen
darf, bestimmen die Rechte des Verzeichnisses.

## Regeln

Jede Zeile in `regeln.txt` hat drei Angaben:

```text
"Ablaufposition/Name"  "Folientemplate"     "Inhaltsbeschreibung"
"VOR"                  "Begrüßung"          "Tagesvers, Lieder"
"Lied"                 "Lied Gesangbuch"    "Lied"
"Kaffee"               ""                   "Statisch-Kirchenkaffee"
```

- **Ablaufposition**: `VOR`, `NACH`, eine Nummer oder ein Wort aus dem Titel
  (`*` = beliebige Zeichen). Es gilt der erste passende Name; mehrere Zeilen mit
  demselben Namen gelten alle.
- **Folientemplate**: Name des Folienlayouts in der Vorlage.
- **Inhalt**: einer oder mehrere, mit Komma getrennt:

| Inhalt | Ergebnis |
| --- | --- |
| `Tagesvers` | Wochenspruch von kirchenjahr-evangelisch.de im 1. Textfeld |
| `Lieder` | alle Gesangbuchnummern im 2. Textfeld; ohne Nummern wird die Beschriftung verdeckt |
| `Lied` | Nummer, Strophen und Name; ohne GB-Nummer werden eigene Liedfolien eingefügt (ohne eingebettete Objekte und verknüpfte Dateien) |
| `Lesung` | „Lesung:“ und Bibelstelle |
| `Predigt` | Folie zur Predigt |
| `NächsterGoDi` | Tag, Uhrzeit und Predigt des nächsten Gottesdienstes |
| `Statisch-<Template>` | Folie mit diesem Template, ohne Text |

Liednummer und Strophen werden im Titel, im verknüpften Lied und in der
Bemerkung gesucht, z. B. `GB 42,1-4`, `42 GB`, `GB 42 Str. 1+3`.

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
