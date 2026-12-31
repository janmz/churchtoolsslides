package workspace

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func create(t *testing.T) (root string, c *Campus) {
	t.Helper()
	root = filepath.Join(t.TempDir(), "Folien [2026]") // no glob pattern
	c, err := Create(root, DefaultSettings(3, "Standort Ä"), []byte("vorlage"))
	if err != nil {
		t.Fatal(err)
	}
	return root, c
}

func TestCreateAndFind(t *testing.T) {
	root, c := create(t)
	if filepath.Base(c.Dir) != "standortae-3" {
		t.Errorf("dir = %s", c.Dir)
	}
	if _, err := c.ReadRules(); err != nil {
		t.Error(err)
	}
	// Changed files survive a second setup.
	if err := os.WriteFile(c.RulesPath(), []byte(`"Lied" "X" "Lied"`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Create(root, c.Settings, []byte("neu")); err == nil {
		t.Error("existing settings ignored")
	}
	if err := os.Remove(c.settingsPath()); err != nil { // interrupted setup
		t.Fatal(err)
	}
	if _, err := Create(root, c.Settings, []byte("neu")); err != nil {
		t.Fatal(err)
	}
	found, ok, err := Find(root, 3)
	if err != nil || !ok || found.Settings.EditorGroup != "Folieneditoren" {
		t.Fatalf("found = %+v, %v, %v", found, ok, err)
	}
	set, err := found.ReadRules()
	if err != nil || len(set.Actions()) != 1 {
		t.Errorf("rules overwritten: %v", err)
	}
	if data, _ := found.ReadTemplate(); string(data) != "vorlage" {
		t.Errorf("template overwritten: %s", data)
	}
	// "13" must not be found as "3" and vice versa.
	if _, ok, _ := Find(root, 13); ok {
		t.Error("wrong campus found")
	}
}

func TestFindRejectsBadSettings(t *testing.T) {
	root, c := create(t)
	for _, bad := range []string{"{", `{"campus_id":3,"keep_months":0}`, `{"campus_id":3,"keep_months":9223372036854775807}`, `{"campus_id":3,"template":"../../x.potx"}`, `{"campus_id":3,"service_names":[" "]}`} {
		if err := os.WriteFile(filepath.Join(c.Dir, settingsFile), []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, _, err := Find(root, 3); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
}

func TestDecksAreKeptAndExpire(t *testing.T) {
	_, c := create(t)
	start := time.Date(2025, 12, 28, 10, 30, 0, 0, time.Local)
	second, backup, err := c.SaveDeck(start, []byte("1"))
	if err != nil || filepath.Base(second) != "2025-12-28 Gottesdienst.pptx" || backup != "" {
		t.Fatalf("%s, %s, %v", second, backup, err)
	}
	// The former version is renamed, the new one gets the name.
	path, first, err := c.SaveDeck(start, []byte("2"))
	if err != nil || path != second || filepath.Base(first) != "2025-12-28 Gottesdienst 1.bak.pptx" || !IsBackup(first) || IsBackup(second) {
		t.Fatalf("%s, %s, %v", path, first, err)
	}
	if data, _ := os.ReadFile(first); string(data) != "1" {
		t.Error("first version changed")
	}
	if data, _ := os.ReadFile(second); string(data) != "2" {
		t.Error("new version missing")
	}
	// The next free number; a gap is filled.
	if _, third, err := c.SaveDeck(start, []byte("3")); err != nil || filepath.Base(third) != "2025-12-28 Gottesdienst 2.bak.pptx" {
		t.Fatalf("%s, %v", third, err)
	}
	if err := os.Remove(filepath.Join(c.DecksDir(), "2025-12-28 Gottesdienst 2.bak.pptx")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(second, []byte("2"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Names of earlier program versions still count as own files.
	older := filepath.Join(c.DecksDir(), "2025-01-05_1030_gottesdienst.pptx")
	if err := os.WriteFile(older, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	foreign := filepath.Join(c.DecksDir(), "Eigene Datei.pptx")
	if err := os.WriteFile(foreign, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for path, months := range map[string]int{first: -7, second: -5, foreign: -12, older: -13} {
		if err := os.Chtimes(path, now, now.AddDate(0, months, 0)); err != nil {
			t.Fatal(err)
		}
	}
	removed, err := c.RemoveExpired(now)
	if err != nil || len(removed) != 2 || !slices.Contains(removed, filepath.Base(first)) || !slices.Contains(removed, filepath.Base(older)) {
		t.Fatalf("removed = %v, %v", removed, err)
	}
	if _, err := os.Stat(foreign); err != nil {
		t.Error("file of the user deleted")
	}
	// The period never ends before the service.
	future, _, err := c.SaveDeck(now.AddDate(0, 8, 0), nil)
	if err != nil {
		t.Fatal(err)
	}
	if removed, _ := c.RemoveExpired(now.AddDate(0, 7, 0)); len(removed) != 1 || removed[0] != filepath.Base(second) {
		t.Errorf("removed = %v", removed)
	}
	if decks, _ := c.Decks(); len(decks) != 1 || decks[0].Path != future {
		t.Errorf("decks = %+v", decks)
	}
}

func TestNothingIsDeletedThroughLinks(t *testing.T) {
	_, c := create(t)
	other := t.TempDir()
	old := filepath.Join(other, "2020-01-01_1000_fremd.pptx")
	if err := os.WriteFile(old, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	past := time.Now().AddDate(-5, 0, 0)
	if err := os.Chtimes(old, past, past); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(c.DecksDir()); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", c.DecksDir(), other).CombinedOutput(); err != nil {
			t.Skipf("keine Junction möglich: %s", out)
		}
	} else if err := os.Symlink(other, c.DecksDir()); err != nil {
		t.Fatal(err)
	}
	if removed, err := c.RemoveExpired(time.Now()); err == nil || len(removed) != 0 {
		t.Errorf("removed = %v, %v", removed, err)
	}
	if _, err := os.Stat(old); err != nil {
		t.Error("foreign file deleted")
	}
}

func TestSetTemplateKeepsOtherChanges(t *testing.T) {
	root, c := create(t)
	changed := `{"campus_id":3,"campus_name":"Standort Ä","editor_group":"Neu","service_names":["X"],"rules":"regeln.txt","keep_months":24,"eigenes":1}`
	if err := os.WriteFile(c.settingsPath(), []byte(changed), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "v.potx")
	if err := c.SetTemplate(path); err != nil {
		t.Fatal(err)
	}
	found, _, err := Find(root, 3)
	if err != nil || found.Settings.EditorGroup != "Neu" || found.Settings.KeepMonths != 24 || found.TemplatePath() != path {
		t.Errorf("%+v, %v", found, err)
	}
	if data, _ := os.ReadFile(c.settingsPath()); !strings.Contains(string(data), `"eigenes": 1`) {
		t.Errorf("unknown key lost: %s", data)
	}
	if left, _ := filepath.Glob(filepath.Join(c.Dir, "*.tmp")); len(left) != 0 {
		t.Errorf("temporary files: %v", left)
	}
}

func TestTemplateMustBeRegularFile(t *testing.T) {
	for _, path := range []string{t.TempDir(), `\\.\pipe\x`, `\\host\pipe\x`} {
		if _, err := ReadTemplateFile(path); err == nil {
			t.Errorf("%s read", path)
		}
	}
	settings := DefaultSettings(3, "A")
	settings.Template = `\\.\pipe\x`
	if settings.validate() == nil {
		t.Error("device accepted")
	}
}

func TestIsDecksDir(t *testing.T) {
	_, c := create(t)
	if !IsDecksDir(c.DecksDir()) || IsDecksDir(c.SongsDir()) || IsDecksDir(filepath.Join(t.TempDir(), decksDir)) {
		t.Error("wrong result")
	}
}

func TestSongFiles(t *testing.T) {
	_, c := create(t)
	dir := c.SongsDir()
	names := []string{
		"Rückenwind (neu).PPTX", "Rückenwind.pptx", "Fassungen/Rückenwind  Band.pptx", "Fassungen/Großer Gott.pptx", "Lob/Großer Gott.pptx",
		"Großer Gott wir loben dich.pptx", "Notiz.txt", "~$Rückenwind.pptx", "a/b/c/tief.pptx", "a/b/c/d/zu tief.pptx",
	}
	for _, name := range names {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	files, err := c.SongFiles()
	if err != nil || len(files) != 7 || slices.ContainsFunc(files, func(f string) bool { return strings.Contains(f, "zu tief") || strings.Contains(f, "~$") }) {
		t.Fatalf("%v, %v", files, err)
	}
	rel := func(m SongMatches) string {
		short := func(p string) string { r, _ := filepath.Rel(dir, p); return filepath.ToSlash(r) }
		var similar []string
		for _, s := range m.Similar {
			similar = append(similar, short(s))
		}
		exact := ""
		if m.Exact != "" {
			exact = short(m.Exact)
		}
		return exact + " | " + strings.Join(similar, ", ")
	}
	for name, want := range map[string]string{
		// Same title: taken directly, the other versions offered.
		"rückenwind": "Rückenwind.pptx | Rückenwind (neu).PPTX, Fassungen/Rückenwind  Band.pptx",
		// Only differences: the user chooses.
		"Rückenwind neu": " | Rückenwind.pptx, Rückenwind (neu).PPTX",
		// The same title twice is not unique.
		"Großer Gott": " | Lob/Großer Gott.pptx, Fassungen/Großer Gott.pptx, Großer Gott wir loben dich.pptx",
		"tief":        "a/b/c/tief.pptx | ",
		"Unbekannt":   " | ",
		"":            " | ",
		"../x":        " | ",
	} {
		if got := rel(MatchSongs(files, name)); got != want {
			t.Errorf("%q: %q, want %q", name, got, want)
		}
	}

	// Another directory, stored relative to the campus when inside it.
	other := t.TempDir()
	if err := c.SetSongsDir(other); err != nil || c.SongsDir() != other {
		t.Fatalf("%v, %s", err, c.SongsDir())
	}
	if err := c.SetSongsDir(filepath.Join(c.Dir, "lieder", "a")); err != nil || c.Settings.SongsDir != filepath.Join("lieder", "a") {
		t.Fatalf("%v, %q", err, c.Settings.SongsDir)
	}
	if err := c.SetSongsDir("relativ"); err == nil {
		t.Error("relative path accepted")
	}
	if err := c.SetSongsDir(""); err != nil || c.SongsDir() != dir {
		t.Errorf("%v, %s", err, c.SongsDir())
	}
	reread, ok, err := Find(filepath.Dir(filepath.Dir(c.Dir)), c.Settings.CampusID)
	if err != nil || !ok || reread.Settings.SongsDir != "" {
		t.Errorf("%v %v %+v", ok, err, reread)
	}
}
