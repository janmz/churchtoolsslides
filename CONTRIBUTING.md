# Contributing

*Deutsche Fassung: [CONTRIBUTING.de.md](CONTRIBUTING.de.md)*

- The library `churchtools-utilities` must be located in `../utilities`.
- Enable the hook once: `git config core.hooksPath .githooks`
- Check: `bash scripts/ci.sh` (Windows: `scripts/ci.ps1`)
- Every change increases the version in `version.go` and is listed in `Changelog.md`.
- Always change the documentation in both languages (`.md` and `.de.md`).
- Examples and test data use neutral names only ("Standort A", "Person A").

## Publishing a version

With [releaseBuild](https://github.com/janmz/releaseBuild) in the project directory:

- `releaseBuild -Patch -c "text"` (also `-Minor`, `-Major`) increases the
  version, updates `Changelog.md` and the header of `main.go`, builds the EXE and
  creates commit, tag and push. The hook checks everything first; if it fails,
  the changes are rolled back.
- Write detailed entries in advance below `## [Unreleased]` in `Changelog.md`.
- New files are only added after a question or with `--add-untracked`.
- `releaseBuild` without options only increases the build number and builds,
  without a commit.
- `update.config` (not in the repository) contains `"type": "go"` and
  `"build_flags": ["-trimpath"]`, so the EXE contains no local paths.

## Adding a content rule

1. Add the content to `internal/rules/rules.go` (constant and `contentInfo`),
   description for the menu in `internal/rules/edit.go`.
2. Implement it in `internal/deck/deck.go`: `fill` (fills a text box of a shared
   slide) or `apply` (slide of its own).
3. Add a test, update `internal/rules/standard.txt` and the README.

## Additional tests

- `CT_SLIDES_UI=8791 go test -v ./cmd -run InBrowser -timeout 30m` shows the web
  interface with a fake ChurchTools (end: Ctrl+C).
- `CT_SLIDES_LIVE=1 go test ./internal/kirchenjahr` checks the real web site.
- `CT_SLIDES_OUT=<directory> go test ./internal/deck -run RealTemplate` writes
  presentations with your own template in `assets/` (not in the repository), to look at them in PowerPoint.
