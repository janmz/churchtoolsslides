# Changelog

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
