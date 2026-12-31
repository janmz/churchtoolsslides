# Changelog

## [1.2.0.32] - 2026-12-31 14:46:18

- Features: Liest nun Beiträge und Event-Informationen, korrigiert Schreibweisen und Layout, erlaubt Optionen für die Predigtfolie inkl. Bild, ...
- Pre-Commit-Hook: die neutrale Beispielvorlage `example.potx` darf committet
  werden (andere Vorlagen bleiben gesperrt).
- Regeleditor: nach dem Speichern wechselt die Seite zur Vorschau und erzeugt
  sie mit den neuen Regeln (bei einem Fehler bleibt der Editor offen; die
  Debug-Ansicht aktualisiert wie bisher nur die Vorschau dahinter).
- Kollektenlied (und andere Layouts, deren Textfeld nur über den Mustertext
  formatiert ist): das Absatzformat des Mustertexts wird übernommen – der
  Liedtitel steht mittig statt als Aufzählungspunkt.
- Aktivitäten: Wochentage ohne Punkt („So 18:00 …“ statt „So. 18:00 …“).
- Vorschau-Folie: Absatzformat wie bei den Geburtstagen („⇥Datum⇥Termin“,
  hängender Einzug); der rechtsbündige Tabstopp für das Datumsende ergibt sich
  aus der Breite der längsten Datumsangabe, der Termin steht 0,5 cm dahinter.
- Datumsangaben der Gemeinde-News werden einheitlich geschrieben: fehlende
  Punkte nach Tag oder Monat ergänzt, Tage und Monate ohne führende Nullen
  („04.01“ → „4.1.“, „22-23.01.“ → „22.-23.1.“); „15.01 Text“ wird jetzt als
  Datum erkannt, „10.12 Uhr“ weiterhin nicht.

- Haken bei Aktivitäten, Vorschau und Geburtstagen aktualisieren die Vorschau
  ohne neue Anfragen an ChurchTools: die Gottesdienstliste, die Vorlage
  (solange sie unverändert ist) und von Hand gewählte Lieddateien werden nicht
  erneut gelesen; der Haken behält den Fokus.
- „Titel übernehmen“ (Folie „Informationen“): der Titel steht mittig im Format
  der übrigen Überschriften (rot, fett, 50 pt).
- Predigt: mehrere Optionen per Haken wählbar, ihre Folien kommen nacheinander
  in den Foliensatz (zur Auswahl durch den Prediger); gespeicherte Auswahl im
  alten Format wird weiter gelesen.
- Predigt: Titel bzw. Bibelstelle stehen als Überschrift an der Stelle der
  festen Überschrift „Predigt“ des Layouts (gleiches Format, lange
  Überschriften kleiner); unter dem Bibeltext steht kursiv der Name der
  Übersetzung.

- Gottesdienst wird nur noch im Pulldown-Menü gewählt: die nächsten 3
  Gottesdienste ab heute, der erste vorgewählt; das Datumsfeld entfällt.
- Predigt in der Vorschau wählbar: fester Text „Predigt“ (ohne weiteren Text,
  wie bisher), Titel aus dem Ablauf, deutscher Predigttext (Hoffnung für alle),
  zweisprachig (HFA und NIV nebeneinander, dieselben Verse je Folie) oder Bild
  und Titel. Bibeltexte werden über einen Link zu bibleserver.com kopiert und
  eingefügt (bibleserver.com hat keine Schnittstelle, seine Lizenzen gelten nur
  dort); lange Texte werden an den Versnummern auf mehrere Folien verteilt.
- Bild zur Predigt mit ComfyUI (Adresse persönlich, Modell und Prompt für die
  Gemeinde: `image_model`, Standard `flux1-dev-fp8.safetensors`, und
  `image_prompt` mit `<bibelstelle>`, `<titel>`, `<bibeltext>`); das Bild liegt
  als Hintergrund hinter der Folie. Auswahl, Texte und Bild werden je
  Gottesdienst in `predigten/` gespeichert und nach `keep_months` gelöscht.
- Oberfläche als Arbeitsablauf: Datum wählen, darunter Status („Folien sind
  erstellt!“, „Vorschau erstellt/aktualisiert“) mit den nächsten Schritten
  („Vorschau (neu) erstellen“, „Folien erzeugen“, „Regeln debuggen“, „Regeln
  editieren“, „Einstellungen“); Regeln und Einstellungen als eigene Ansichten.
- Fortschritt beim Erstellen von Vorschau und Foliensatz (Zeile mit der
  aktuellen Aktion, Folien bauen sich nacheinander auf, Zahl der erzeugten
  Folien); neue Schnittstelle `/stream/<Aktion>` mit JSON-Zeilen.
- Änderungen in der Vorschau, gespeicherte Regeln (auch aus der Debug-Ansicht)
  aktualisieren eine offene Vorschau sofort; dabei und beim Erzeugen wird
  wiederverwendet, was in den letzten 5 Minuten gelesen wurde (auch der
  Liedordner).
- Beiträge als zweite Quelle: der neueste Beitrag „Gemeinde-News *“ und
  „Geburtstagskinder*“ des Standorts (Titelmuster in den Einstellungen,
  `news_title`/`birthday_post_title`). Wochenprogramm → Aktivitäten,
  „Besondere Veranstaltungen“/„Terminvorschau“/„Vorschau“ → neuer Inhalt
  `Vorschau`, „Geburtstagskinder“ → Geburtstage (7 Tage ab dem Gottesdienst).
- Die Einträge aller Quellen werden zusammengeführt; die Vorschau der Oberfläche
  zeigt je Eintrag Haken und Quellen. Was nicht in allen Quellen steht, ist
  hervorgehoben und nicht angehakt; im Terminal entfällt es mit Hinweis.
- Geburtstage oder Aktivitäten aus ChurchTools nicht lesbar: die Beiträge
  zählen trotzdem.
- Geburtstage: Absatzformat hängend 5,5 cm, Tabstopps rechtsbündig bei 5,0 cm
  und linksbündig bei 5,5 cm (lange Namen brechen eingerückt um); ab 7 Namen
  auf einer Folie zweispaltig (dann bis zu 13 Namen je Folie).
- Liedordner einstellbar (`songs_dir`, Oberfläche „Speicherorte“, gilt für die
  Gemeinde; auf einem fremden Rechner erst nach Zustimmung). Gesucht wird auch
  in Unterordnern. Gleicher Dateiname wie das Lied → direkt verwendet; sonst
  fragen Vorschau (Auswahlliste, Erstellen erst nach der Wahl) bzw. Terminal,
  welche Fassung gilt.
- Geburtstage: „<Tab>So 20.12.<Tab>Name“ (ohne Punkt nach dem Wochentag), auch
  bei Folientemplates ohne „Geburtstag“ im Namen.
- Aktivitäten: Ohne Termine (oder wenn sie nicht lesbar sind) entsteht die
  Folie trotzdem, ohne Einträge, mit Hinweis.
- Wochenspruch: Hinweise für Bildschirmleser („, neuer Tab“) gehören nicht mehr
  zur Bibelstelle („Joh 1,14b“ → „Johannes 1, 14b“).
- Foliensätze heißen immer `yyyy-mm-dd Gottesdienst.pptx`; ein vorhandener
  Foliensatz wird zu `yyyy-mm-dd Gottesdienst <Nr>.bak.pptx` (erste freie
  Nummer ab 1) umbenannt. Alte Namen werden weiter nach Ablauf gelöscht.
- Kollektelied: Strophen stehen in derselben Zeile (`Lied 331, 1-3`).
- `Titel übernehmen` schreibt den Titel in das Titelfeld der Folie, auch wenn
  das Layout ein Textfeld davor hat.
- Geburtstage: neues Kästchen (`birthdays_without_consent`), das ohne
  Zustimmungsgruppe auch Personen zeigt, bei denen „Geburtsdatum
  veröffentlichen“ noch auf Nein steht oder leer ist.
- Neuer Inhalt `Letzte kopieren`: übernimmt die Folie mit diesem Folientemplate
  aus dem zeitlich nächsten Foliensatz eines anderen Gottesdienstes; ohne
  Treffer bleibt die Folie ohne Text (mit Hinweis). Gesucht wird in
  `foliensaetze/` und im persönlichen Zielordner, dort in jeder `.pptx`, deren
  Name mit dem Datum beginnt. Nur die gewählte Folie muss frei von
  eingebetteten Objekten sein; zum Suchen werden nur die XML-Teile gelesen
  (schnell auf Netzlaufwerken).
- Oberfläche: Zustimmungs- und Pfarrer-Gruppe werden aus den Gruppen des
  Standorts gewählt (Auswahlliste mit „--nicht zugeordnet--“).
- Verknüpftes Lied: Nummer und Strophen werden auch aus der Bemerkung gelesen
  (`164, 1 - 3`); die erste Zahl gilt als Nummer, wenn sie größer als die
  folgende oder allein größer als 20 ist, sonst bleiben es Strophen.
- Bibelstellen einheitlich: Buch ausgeschrieben, `Kapitel, Vers`, Bereiche mit
  `-`, weitere Verse mit `+`, neues Kapitel nach `-`/`+` (Lesung und
  Wochenspruch); die Angabe zum Wochenspruch steht kursiv.
- Geburtstage: Bleibt niemand übrig, nennt der Hinweis den Grund (Feld nicht
  mitgeliefert, gefundene Werte), ohne Namen.
- Geburtstage ohne Zustimmungsgruppe: alle Personen der Gemeinde und die
  Mitglieder der Pfarrer-Gruppe (auch aus anderen Gemeinden), bei denen das
  Personenfeld „Geburtsdatum veröffentlichen“ auf Ja steht.
- Ablaufposition `Kollektelied`: Lieder mit „Kollekte“ in der Bemerkung, im Titel
  vor dem Doppelpunkt oder in Klammern am Ende; gilt vor allen anderen Regeln.
  Neuer Inhalt `Kollektelied` (Standard „Lied Gesangbuch Kollekte“): Nummer und
  Strophen im 1., Liedname im 2. Textfeld.
- Titel wie `Lied zur Kollekte: Name` gelten als Lied.
- Neuer Inhalt `Vorziehen-<Folientemplate>`: setzt die Folie vor den Ablaufpunkt,
  wenn es sie bisher nicht gab (z. B. „Hören“ vor der Lesung). Im Regel-Editor
  wird das vorzuziehende Folientemplate direkt beim Inhalt gewählt.
- Neuer Inhalt `Sonderlied` (Standard „Lied Gesangbuch“): Lied ohne Nummer, der
  Text zwischen „ - “ im Titel und/oder die Bemerkung wird Liedname
  (`Lied: - instrumental -`), die Beschriftung „Lied-Nr.“ wird verdeckt.
- Neuer Inhalt `Titel übernehmen` (Standard „Informationen“): Titel des
  Ablaufpunkts im 1. Textfeld.
- Neuer Inhalt `Keine Folie` (allein, ohne Folientemplate), z. B. damit die
  Catch-All-Regel `*` den Punkt nicht erfasst. `*` passt nicht auf
  Überschriften; im Editor als Muster wählbar.
- Regeldebug-Ansicht (nur auf breiten Bildschirmen): Ablauf neben den geltenden,
  dort bearbeitbaren Regeln; nicht verwendete Regeln unten; „Neue Regel“ für
  Ablaufpunkte ohne Regel. Änderungen werden vor dem Speichern ausprobiert.
- Neuer Inhalt `Geburtstage`: Tag und Name vom Gottesdienst bis einschließlich
  zum nächsten, nur Mitglieder einer einstellbaren Zustimmungsgruppe.
- Neuer Inhalt `Aktivitäten`: Termine der nächsten 7 Tage aus Gemeindekalendern und
  für alle Mitglieder sichtbaren Gruppenkalendern, dazu Abwesenheiten der
  hauptamtlichen Pfarrer ohne Grund.
- Oberfläche: Abschnitt „Geburtstage und Aktivitäten“ für Gruppen und Kalender.
- Nummerierung vor Ablauftiteln (`3. Eingangslied`) wird nicht beachtet, außer bei
  Bibelbüchern (`1. Korinther 13`).
- Vorschau: „Texte aus dem Ablauf zeigen“ zeigt Titel, verknüpftes Lied und
  Bemerkung wörtlich in blauer Schrift.
- Liednummern: `EB` gilt wie `GB`.
- Titel wie `Eröffnungslied: Name` oder `Lobpreis-Lied: Name` gelten als Lied; eine
  Bemerkung nur aus Nummer und Strophen (`164, 1 - 3`) als Gesangbuchnummer.
- Vorlagen im Format `.potm`; ihre Makros und Menüband-Anpassungen kommen nicht in
  den Foliensatz.

## [1.1.0.9] - 2026-12-20 14:38:20

- Feature: Oberfläche im Browser mit Regel-Editor
- Oberfläche im Browser (`serve`, auch per Doppelklick): Anmeldung, Einrichtung,
  Vorschau, Erstellen und Herunterladen. Nur auf diesem PC erreichbar, Port
  einstellbar (Standard 8790).
- Vorlage: Pfad auswählen statt kopieren; die Datei bleibt, wo sie liegt.
- Zielordner: Neue Foliensätze werden zusätzlich direkt dort gespeichert.
- Regel-Editor in der Oberfläche: Ablaufposition (aus euren letzten Abläufen und
  einer Liste üblicher Positionen), Folientemplate und Inhalt über Menüs wählen.
- Sicherheitsaudit umgesetzt: Link gilt nur einmal, Rückfrage vor dem Öffnen einer
  Vorlage auf einem fremden Rechner, strengere Grenze gegen präparierte
  PowerPoint-Dateien, gleichzeitige Änderungen an den Einstellungen bleiben
  erhalten, Foliensätze werden nie halb geschrieben.

## [1.0.0.5] - 2026-12-19 15:49:58

- Initial release

## [0.1.1.4] - 2026-12-19 15:13:55

- Vorbereitet für releaseBuild: `update.config`, Kopf von `main.go`, Anleitung in
  CONTRIBUTING. Nur noch jede Version, nicht jede Buildnummer braucht einen
  Eintrag in diesem Changelog.

## [0.1.1.3] - 2026-12-19 14:58:36

- Die PowerPoint-Vorlage in `assets/` wird nicht ins Repository aufgenommen; der
  Test mit der echten Vorlage wird ohne sie übersprungen.

## [0.1.1.2] - 2026-12-19 00:06:49

Ergebnisse des Sicherheitsaudits umgesetzt.

- Foliensätze werden nur noch beim Erstellen eines neuen gelöscht, frühestens
  nach Ablauf der Frist ab dem Gottesdienst und nie über Verknüpfungen in
  andere Ordner; `keep_months` ist auf 1 bis 120 begrenzt.
- Liedfolien mit eingebetteten Objekten, Makros oder verknüpften Dateien werden
  abgelehnt, ebenso beschädigte oder übergroße PowerPoint-Dateien.
- Namen der Verfasser der Vorlage stehen nicht mehr im Ergebnis.
- Arbeitsverzeichnisse mit eckigen Klammern im Namen funktionieren.
- Weiterleitungen der Kirchenjahr-Seite auf andere Server werden abgelehnt.
- Anleitung: Programm auf dem eigenen PC statt im gemeinsamen Ordner ablegen.
- CI: feste Version der gemeinsamen Bibliothek, zusätzlich govulncheck.

## [0.1.0.1] - 2026-12-18 23:58:24

Erste Version.

- Kommandozeilenprogramm statt ChurchTools-Erweiterung: Vorlage, Regeln und
  Foliensätze liegen im gemeinsamen Arbeitsverzeichnis, weil der Datenspeicher
  einer Erweiterung für mehrere MB große Dateien ungeeignet ist.
- Nächster Gottesdienst der eigenen (oder gewählten) Gemeinde, Ablauf aus
  ChurchTools, Folien nach Regeln der Form „Ablaufposition“ „Folientemplate“
  „Inhalt“ (Tagesvers, Lieder, Lied, Lesung, Predigt, NächsterGoDi, Statisch).
- Eigene Liedfolien (.pptx) werden mit ihrem Design übernommen.
- Foliensätze werden 6 Monate aufbewahrt, frühere Fassungen nie überschrieben.
