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

Danach genügt: starten, Gottesdienst wählen, „Foliensatz erstellen“. Was zu
prüfen ist (z. B. fehlende Predigtperson), steht unter „Bitte prüfen“.

## Oberfläche im Browser

- Sie ist nur auf diesem PC erreichbar (`http://127.0.0.1:8790`) und nur über den
  Link, den das Programm beim Start öffnet. Er gilt einmal; danach genügt im
  selben Browser die Adresse, für einen anderen zeigt das Programmfenster einen
  neuen Link. Das Fenster offen lassen; Beenden mit Strg+C.
- **Port**: unter „Programm“ speichern (gilt ab dem nächsten Start) oder einmalig
  mit `--port` angeben.
- **PowerPoint-Vorlage**: Pfad auswählen, die Datei bleibt, wo sie liegt. Der Pfad
  gilt für alle in der Gemeinde, sollte also für alle erreichbar sein.
- **Zielordner**: Hier wird jeder neue Foliensatz zusätzlich gespeichert, auch
  bei `create`. Die Einstellung gilt nur für dich; gelöscht wird dort nichts.
- Liedfolien für Lieder ohne Gesangbuchnummer lassen sich nach der Vorschau
  auswählen.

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
| `template` | PowerPoint-Vorlage: Datei im Ordner der Gemeinde oder vollständiger Pfad | `vorlage.potx` |
| `keep_months` | So viele Monate nach der letzten Änderung bzw. dem Gottesdienst wird ein Foliensatz gelöscht, sobald ein neuer erstellt wird (1–120) | `6` |

Die Gruppe schützt die Nutzung des Programms. Wer die Dateien selbst öffnen
darf, bestimmen die Rechte des Verzeichnisses.

## Regeln

Am einfachsten in der Oberfläche unter „Regeln bearbeiten“: Ablaufposition,
Folientemplate und Inhalt werden aus Menüs gewählt. Angeboten werden die Titel aus
euren letzten Abläufen, übliche Ablaufpositionen und alle Folientemplates der
Vorlage. Kommentare in der Datei bleiben erhalten, die vorige Fassung liegt danach
als `regeln.txt.bak` daneben.

Die Datei lässt sich auch direkt bearbeiten. Jede Zeile in `regeln.txt` hat drei
Angaben:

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
| `Statisch-<Template>` | Folie mit diesem Template, ohne Text (`Statisch` allein: Template aus der 2. Angabe) |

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
