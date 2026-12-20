# Mitarbeit

*English version: [CONTRIBUTING.md](CONTRIBUTING.md)*

- Die Bibliothek `churchtools-utilities` muss in `../utilities` liegen.
- Einmalig den Hook einschalten: `git config core.hooksPath .githooks`
- Prüfen: `bash scripts/ci.sh` (Windows: `scripts/ci.ps1`)
- Jede Änderung erhöht die Version in `version.go` und steht in `Changelog.md`.
- Doku immer in beiden Sprachen ändern (`.md` und `.de.md`).
- Beispiele und Testdaten nur mit neutralen Namen („Standort A“, „Person A“).

## Version veröffentlichen

Mit [releaseBuild](https://github.com/janmz/releaseBuild) im Projektordner:

- `releaseBuild -Patch -c "Text"` (auch `-Minor`, `-Major`) erhöht die Version,
  ergänzt `Changelog.md` und den Kopf von `main.go`, baut die EXE und macht
  Commit, Tag und Push. Der Hook prüft vorher alles; schlägt er fehl, werden die
  Änderungen zurückgenommen.
- Ausführliche Einträge vorab unter `## [Unreleased]` in `Changelog.md` schreiben.
- Neue Dateien kommen nur nach Rückfrage oder mit `--add-untracked` dazu.
- `releaseBuild` ohne Angaben erhöht nur die Buildnummer und baut, ohne Commit.
- `update.config` (nicht im Repository) enthält `"type": "go"` und
  `"build_flags": ["-trimpath"]`, damit keine lokalen Pfade in der EXE stehen.

## Neue Inhaltsregel

1. Inhalt in `internal/rules/rules.go` eintragen (Konstante und `contentInfo`),
   Beschreibung für das Menü in `internal/rules/edit.go`.
2. In `internal/deck/deck.go` umsetzen: `fill` (füllt ein Textfeld einer
   gemeinsamen Folie) oder `apply` (eigene Folie).
3. Test ergänzen, `internal/rules/standard.txt` und README aktualisieren.

## Zusätzliche Tests

- `CT_SLIDES_UI=8791 go test -v ./cmd -run InBrowser -timeout 30m` zeigt die
  Oberfläche mit einem nachgestellten ChurchTools (Ende: Strg+C).
- `CT_SLIDES_LIVE=1 go test ./internal/kirchenjahr` prüft die echte Webseite.
- `CT_SLIDES_OUT=<Ordner> go test ./internal/deck -run RealTemplate` schreibt
  Foliensätze mit der eigenen Vorlage in `assets/` (nicht im Repository), um sie in PowerPoint anzusehen.
