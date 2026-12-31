package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/janmz/churchtools-slides/internal/config"
	"github.com/janmz/churchtools-slides/internal/pptx/pptxtest"
	"github.com/janmz/churchtools-slides/internal/rules"
	"github.com/janmz/churchtools-slides/internal/workspace"
)

// call sends a request to an action of the web interface.
func call[T any](t *testing.T, app *webApp, name string, in any) (out T, err error) {
	t.Helper()
	body, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	result, err := app.server(8790).Actions[name](body)
	if err != nil {
		return out, err
	}
	return result.(T), nil
}

func writeSong(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, pptxtest.File(pptxtest.Options{Theme: "Lied", Slides: []string{"Vers 1", "Vers 2"}}), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestWebInterfaceEndToEnd(t *testing.T) {
	dir := setup(t, &fake{campusID: 1, group: "Folieneditoren", agenda: testAgenda})
	stored, err := config.LoadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(configPath); err != nil {
		t.Fatal(err)
	}
	app := newWebApp("1.2.3")

	// First start: login, then the campus.
	state, err := call[*stateOutput](t, app, "state", stateInput{})
	if err != nil || state.LoggedIn {
		t.Fatalf("%+v, %v", state, err)
	}
	if _, err := call[*loginOutput](t, app, "login", loginInput{Instance: stored.BaseURL, Token: "geheim"}); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(configPath); strings.Contains(string(data), `"geheim"`) {
		t.Error("token stored in plain text")
	}
	state, err = call[*stateOutput](t, app, "state", stateInput{})
	if err != nil || !state.NeedsSetup || state.CampusID != 1 || state.Group != "Folieneditoren" || state.Template != filepath.Join(dir, "Vorlage.potx") {
		t.Fatalf("%+v, %v", state, err)
	}
	template := filepath.Join(t.TempDir(), "Andere Vorlage.potx")
	if err := os.Rename(state.Template, template); err != nil {
		t.Fatal(err)
	}
	if _, err := call[*done](t, app, "setup", setupInput{CampusID: 1, Group: state.Group, Template: template}); err != nil {
		t.Fatal(err)
	}
	// The template is used where it is, not copied.
	if found, _ := filepath.Glob(filepath.Join(dir, "gemeinden", "*", "*.potx")); len(found) != 0 {
		t.Errorf("template copied: %v", found)
	}
	output := t.TempDir()
	if _, err := call[*done](t, app, "output", pathInput{CampusID: 1, Path: output}); err != nil {
		t.Fatal(err)
	}
	if _, err := call[*done](t, app, "output", pathInput{CampusID: 1, Path: filepath.Join(dir, "gemeinden", "standorta-1", "foliensaetze")}); err == nil {
		t.Error("directory with automatic deletion accepted as output directory")
	}
	if _, err := call[*done](t, app, "port", portInput{Port: 9123}); err != nil {
		t.Fatal(err)
	}
	if port, err := servePort(); err != nil || port != 9123 {
		t.Errorf("port = %d, %v", port, err)
	}
	state, err = call[*stateOutput](t, app, "state", stateInput{})
	if err != nil || state.Template != template || state.TemplateErr != "" || state.OutputDir != output || state.SavedPort != 9123 ||
		len(state.Services) != 2 || !strings.Contains(state.Services[0].Name, "Abendgottesdienst") {
		t.Fatalf("%+v, %v", state, err)
	}

	// Preview without, creation with the slides of the song.
	in := jobInput{CampusID: 1, EventID: state.Services[0].ID}
	job, err := call[*jobOutput](t, app, "preview", in)
	if err != nil || len(job.Songs) != 1 || job.Songs[0].Name != "Rückenwind" || job.Songs[0].Path != "" || len(job.Warnings) == 0 || job.Path != "" {
		t.Fatalf("%+v, %v", job, err)
	}
	agendaShown := false
	for _, step := range job.Steps {
		agendaShown = agendaShown || strings.Contains(step.Agenda, "Rückenwind")
	}
	if !agendaShown {
		t.Errorf("texts of the running plan missing: %+v", job.Steps)
	}
	// Another song directory with two versions: the user has to choose.
	songs := t.TempDir()
	live, short := filepath.Join(songs, "Rückenwind (Live).pptx"), filepath.Join(songs, "Rückenwind - kurz.pptx")
	writeSong(t, live)
	writeSong(t, short)
	if _, err := call[*done](t, app, "songsDir", pathInput{CampusID: 1, Path: "relativ"}); err == nil {
		t.Error("relative song directory accepted")
	}
	if _, err := call[*done](t, app, "songsDir", pathInput{CampusID: 1, Path: songs}); err != nil {
		t.Fatal(err)
	}
	if state, err := call[*stateOutput](t, app, "state", stateInput{}); err != nil || state.SongsDir != songs {
		t.Fatalf("%+v, %v", state, err)
	}
	job, err = call[*jobOutput](t, app, "preview", in)
	if err != nil || len(job.Songs) != 1 || !job.Songs[0].Pending || job.Songs[0].Path != "" || len(job.Songs[0].Choices) != 2 {
		t.Fatalf("%+v, %v", job, err)
	}
	if _, err := call[*jobOutput](t, app, "create", in); err == nil || !strings.Contains(err.Error(), "Rückenwind") {
		t.Errorf("created without a choice: %v", err)
	}
	in.Songs = map[string]string{"Rückenwind": noSongFile}
	if job, err = call[*jobOutput](t, app, "preview", in); err != nil || job.Songs[0].Pending || job.Songs[0].Path != "" {
		t.Errorf("without song slides: %+v, %v", job, err)
	}
	chosen := job.Songs[0].Choices[1]
	in.Songs = map[string]string{"Rückenwind": chosen}
	if job, err = call[*jobOutput](t, app, "preview", in); err != nil || job.Songs[0].Pending || job.Songs[0].Path != chosen || !slices.Contains([]string{live, short}, chosen) {
		t.Errorf("chosen version: %+v, %v", job, err)
	}
	// The same name is taken directly; a new file counts after a reload.
	writeSong(t, filepath.Join(songs, "rückenwind.pptx"))
	in.Songs = nil
	if job, err = call[*jobOutput](t, app, "preview", in); err != nil || !job.Songs[0].Pending {
		t.Errorf("song directory read again without reload: %+v, %v", job, err)
	}
	in.Reload = true
	if job, err = call[*jobOutput](t, app, "preview", in); err != nil || job.Songs[0].Pending || filepath.Base(job.Songs[0].Path) != "rückenwind.pptx" || len(job.Songs[0].Choices) != 3 {
		t.Errorf("exact match: %+v, %v", job, err)
	}
	in.Reload = false
	if _, err := call[*done](t, app, "songsDir", pathInput{CampusID: 1}); err != nil {
		t.Fatal(err)
	}

	song := filepath.Join(t.TempDir(), "beliebig.pptx")
	writeSong(t, song)
	in.Songs = map[string]string{"Rückenwind": song}
	for n := 1; n <= 2; n++ {
		job, err = call[*jobOutput](t, app, "create", in)
		if err != nil || job.Slides != 6 || filepath.Dir(job.Copied) != output {
			t.Fatalf("%+v, %v", job, err)
		}
	}
	if files, _ := os.ReadDir(output); len(files) != 2 {
		t.Errorf("earlier presentation overwritten: %v", files)
	}
	state, err = call[*stateOutput](t, app, "state", stateInput{})
	if err != nil || len(state.Decks) != 2 {
		t.Fatalf("%+v, %v", state, err)
	}
	if path, err := app.deckPath(state.Decks[0].Name); err != nil || filepath.Base(path) != state.Decks[0].Name {
		t.Errorf("%s, %v", path, err)
	}
	if _, err := app.deckPath("../einstellungen.json"); err == nil {
		t.Error("other file delivered")
	}

	// A missing output directory is a warning; the presentation is stored.
	if err := os.RemoveAll(output); err != nil {
		t.Fatal(err)
	}
	job, err = call[*jobOutput](t, app, "create", in)
	if err != nil || job.Path == "" || job.Copied != "" || !strings.Contains(strings.Join(job.Warnings, "\n"), "Zielordner") {
		t.Errorf("%+v, %v", job, err)
	}
}

func TestWebInterfaceErrors(t *testing.T) {
	f := &fake{campusID: 1, group: "Andere", agenda: testAgenda}
	dir := setup(t, f)
	app := newWebApp("1.2.3")
	template := filepath.Join(dir, "Vorlage.potx")
	if _, err := call[*done](t, app, "setup", setupInput{CampusID: 1, Group: "Folieneditoren", Template: template}); err == nil || !strings.Contains(err.Error(), "nicht Mitglied") {
		t.Errorf("setup without permission: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "gemeinden")); err == nil {
		t.Error("directory created without permission")
	}
	f.group = "Folieneditoren"
	for _, path := range []string{"", "Vorlage.potx", filepath.Join(dir, "fehlt.potx")} {
		if _, err := call[*done](t, app, "setup", setupInput{CampusID: 1, Template: path}); err == nil {
			t.Errorf("template %q accepted", path)
		}
	}
	if _, err := call[*done](t, app, "setup", setupInput{CampusID: 1, Group: "Folieneditoren", Template: template}); err != nil {
		t.Fatal(err)
	}
	if _, err := call[*done](t, app, "setup", setupInput{CampusID: 1, Template: template}); err == nil {
		t.Error("campus set up twice")
	}
	if _, err := call[*jobOutput](t, app, "create", jobInput{CampusID: 1, EventID: 1}); err == nil {
		t.Error("unknown service accepted")
	}
	if _, err := call[*done](t, app, "port", portInput{Port: 80}); err == nil {
		t.Error("port 80 accepted")
	}

	// Without membership nothing of the campus is shown or delivered.
	f.group = "Andere"
	app = newWebApp("1.2.3")
	state, err := call[*stateOutput](t, app, "state", stateInput{})
	if err != nil || !strings.Contains(state.CampusErr, "nicht Mitglied") || state.Template != "" || state.Services != nil {
		t.Errorf("%+v, %v", state, err)
	}
	if _, err := call[*jobOutput](t, app, "create", jobInput{CampusID: 1, EventID: 102}); err == nil {
		t.Error("created without permission")
	}
}

// TestWebInterfaceInBrowser serves the page with a fake ChurchTools to look at
// it: CT_SLIDES_UI=<port> go test -v ./cmd -run InBrowser -timeout 30m
// It ends when the file "ende" appears in the working directory. With
// CT_SLIDES_UI_READY=1 the login and the campus are set up already.
func TestWebInterfaceInBrowser(t *testing.T) {
	port, _ := strconv.Atoi(os.Getenv("CT_SLIDES_UI"))
	if port == 0 {
		t.Skip("CT_SLIDES_UI nicht gesetzt")
	}
	dir := setup(t, &fake{campusID: 1, group: "Folieneditoren", agenda: sermonAgenda, posts: testPosts(t)})
	cfg, err := config.LoadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	app := newWebApp("Test")
	if os.Getenv("CT_SLIDES_UI_READY") != "" {
		if _, err := call[*done](t, app, "setup", setupInput{CampusID: 1, Group: "Folieneditoren", Template: filepath.Join(dir, "Vorlage.potx")}); err != nil {
			t.Fatal(err)
		}
		// The lists of the posts.
		rulesFile := filepath.Join(dir, "gemeinden", "standorta-1", "regeln.txt")
		old, err := os.ReadFile(rulesFile)
		if err != nil {
			t.Fatal(err)
		}
		lines := "\n\"NACH\" \"Lesung\" \"Aktivitäten\"\n\"NACH\" \"Lesung\" \"Vorschau\"\n\"NACH\" \"Lesung\" \"Geburtstage\"\n"
		// The sermon on a layout with a text box.
		old = []byte(strings.Replace(string(old), `"Predigt"  "Trennfolie weiß"`, `"Predigt"  "Lesung"`, 1))
		if err := os.WriteFile(rulesFile, append(old, lines...), 0o600); err != nil {
			t.Fatal(err)
		}
		var prompts []string
		if _, err := call[*done](t, app, "image", imageInput{CampusID: 1, ComfyURL: comfyFake(t, &prompts).URL}); err != nil {
			t.Fatal(err)
		}
	} else if err := os.Remove(configPath); err != nil {
		t.Fatal(err)
	}
	writeSong(t, filepath.Join(dir, "Beispiellied.pptx"))
	server := app.server(port)
	listener, err := server.Listen()
	if err != nil {
		t.Fatal(err)
	}
	web := server.HTTPServer()
	go func() { _ = web.Serve(listener) }()
	defer web.Close()
	fmt.Printf("Oberfläche: %s\nInstanz: %s\nOrdner: %s\n", server.URL(), cfg.BaseURL, dir)
	for {
		if _, err := os.Stat(filepath.Join(dir, "ende")); err == nil {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// A network path written into the shared settings must not be opened before
// the user has confirmed the computer.
func TestForeignHostNeedsConfirmation(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Netzwerkpfade gibt es nur unter Windows")
	}
	dir := setup(t, &fake{campusID: 1, group: "Folieneditoren", agenda: testAgenda})
	campus, err := workspace.Create(dir, workspace.DefaultSettings(1, "Standort A"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := campus.SetTemplate(`\\fremd.invalid\x\v.potx`); err != nil {
		t.Fatal(err)
	}
	app := newWebApp("1.2.3")
	state, err := call[*stateOutput](t, app, "state", stateInput{})
	if err != nil || state.TrustHost != "fremd.invalid" || state.TemplateErr != "" {
		t.Fatalf("%+v, %v", state, err)
	}
	if _, err := call[*jobOutput](t, app, "create", jobInput{CampusID: 1, EventID: 102}); err == nil || !strings.Contains(err.Error(), "zugestimmt") {
		t.Errorf("create: %v", err)
	}
	if _, err := run(t); err == nil || !strings.Contains(err.Error(), "zugestimmt") {
		t.Errorf("terminal: %v", err)
	}
	if _, err := call[*done](t, app, "trust", trustInput{CampusID: 1, Host: "anderer"}); err == nil {
		t.Error("other host confirmed")
	}
	if _, err := call[*done](t, app, "trust", trustInput{CampusID: 1, Host: "fremd.invalid"}); err != nil {
		t.Fatal(err)
	}
	if cfg, err := config.LoadFile(configPath); err != nil || len(cfg.TrustedHosts) != 1 {
		t.Errorf("%v, %v", cfg.TrustedHosts, err)
	}
}

func TestTemplateInCampusDirectoryIsRelative(t *testing.T) {
	root := t.TempDir()
	c, err := workspace.Create(root, workspace.DefaultSettings(1, "Standort A"), []byte("x"))
	if err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(root, "v.potx")
	for path, want := range map[string]string{outside: outside, filepath.Join(c.Dir, "neu.potx"): "neu.potx"} {
		if err := c.SetTemplate(path); err != nil {
			t.Fatal(err)
		}
		found, _, err := workspace.Find(root, 1)
		if err != nil || found.Settings.Template != want || found.TemplatePath() != path {
			t.Errorf("%+v, %v", found, err)
		}
	}
	if err := c.SetTemplate("relativ.potx"); err == nil {
		t.Error("relative path accepted")
	}
}

func TestSources(t *testing.T) {
	dir := setup(t, &fake{campusID: 1, group: "Folieneditoren", agenda: testAgenda})
	app := newWebApp("1.2.3")
	if _, err := call[*done](t, app, "setup", setupInput{CampusID: 1, Group: "Folieneditoren", Template: filepath.Join(dir, "Vorlage.potx")}); err != nil {
		t.Fatal(err)
	}
	if out, err := call[*groupsOutput](t, app, "groups", campusInput{1}); err != nil || !slices.Equal(out.Groups, []string{"Geburtstag ja", "Pfarrer"}) {
		t.Errorf("groups: %+v, %v", out, err)
	}
	if _, err := call[*groupsOutput](t, app, "groups", campusInput{99}); err == nil {
		t.Error("groups of a campus that is not set up")
	}
	if _, err := call[*done](t, app, "sources", sourcesInput{CampusID: 1, BirthdayGroup: "Gibt es nicht"}); err == nil {
		t.Error("unknown group accepted")
	}
	in := sourcesInput{CampusID: 1, BirthdayGroup: " Geburtstag ja ", PastorGroup: "Pfarrer", WithoutConsent: true, GroupCalendars: []string{"", " Jugend, Kinder "}}
	if _, err := call[*done](t, app, "sources", in); err != nil {
		t.Fatal(err)
	}
	state, err := call[*stateOutput](t, app, "state", stateInput{})
	if err != nil || state.BirthdayGroup != "Geburtstag ja" || state.PastorGroup != "Pfarrer" || !state.WithoutConsent || !slices.Equal(state.GroupCalendars, []string{"Jugend, Kinder"}) ||
		state.Template != filepath.Join(dir, "Vorlage.potx") || state.KeepMonths != 6 {
		t.Errorf("%+v, %v", state, err)
	}
}

func TestRuleEditor(t *testing.T) {
	dir := setup(t, &fake{campusID: 1, group: "Folieneditoren", agenda: testAgenda})
	app := newWebApp("1.2.3")
	if _, err := call[*done](t, app, "setup", setupInput{CampusID: 1, Group: "Folieneditoren", Template: filepath.Join(dir, "Vorlage.potx")}); err != nil {
		t.Fatal(err)
	}
	out, err := call[*rulesOutput](t, app, "rules", campusInput{1})
	if err != nil || out.Note != "" || len(out.Templates) < 4 || len(out.Rows) != 7 {
		t.Fatalf("%+v, %v", out, err)
	}
	if got := strings.Join(out.Recent, ","); got != "Lied,Beginn,Lesung" {
		t.Errorf("recent = %s", got)
	}

	path := filepath.Join(dir, "gemeinden", "standorta-1", "regeln.txt")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	in := saveRulesInput{CampusID: 1, Version: out.Version, Rows: out.Rows}
	for _, bad := range []rules.Row{
		{Position: "Gebet", Template: "gibt es nicht", Contents: []rules.Content{rules.Static}},
		{Position: "vor", Template: "Lesung", Contents: []rules.Content{rules.Reading}},
		{Position: "", Template: "Lesung", Contents: []rules.Content{rules.Reading}},
		{Position: "Gebet", Template: "Lesung"},
		{Position: "Gebet", Contents: []rules.Content{rules.Pull}},
		{Position: "Gebet", Contents: []rules.Content{"Vorziehen-gibt es nicht"}},
		{Position: "Gebet", Template: "Lesung", Contents: []rules.Content{rules.NoSlide}},
		{Position: "Gebet", Contents: []rules.Content{rules.NoSlide, rules.Sermon}},
		{Position: "VOR", Template: "Lesung", Contents: []rules.Content{rules.Title}},
	} {
		in.Rows = append(slices.Clone(out.Rows), bad)
		if _, err := call[*done](t, app, "saveRules", in); err == nil || !strings.Contains(err.Error(), "Regel 8") {
			t.Errorf("%+v: %v", bad, err)
		}
	}
	if after, _ := os.ReadFile(path); string(after) != string(before) {
		t.Error("rejected rules changed the file")
	}
	in.Rows = append(slices.Clone(out.Rows), rules.Row{Position: "Beginn", Template: "Lesung", Contents: []rules.Content{rules.Static}},
		rules.Row{Position: "Gebet", Contents: []rules.Content{"Vorziehen-Trennfolie weiß"}},
		rules.Row{Position: "Stille", Contents: []rules.Content{rules.NoSlide}})
	if _, err := call[*done](t, app, "saveRules", in); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(path)
	if !strings.HasPrefix(string(after), string(before)) || !strings.Contains(string(after), "Statisch-Lesung") ||
		!strings.Contains(string(after), `"Vorziehen-Trennfolie weiß"`) || !strings.Contains(string(after), `"Keine Folie"`) {
		t.Errorf("file:\n%s", after)
	}
	if backup, _ := os.ReadFile(path + ".bak"); string(backup) != string(before) {
		t.Error("no backup of the former rules")
	}
	// The version is outdated now: somebody else's change must survive.
	if _, err := call[*done](t, app, "saveRules", in); err == nil || !strings.Contains(err.Error(), "inzwischen") {
		t.Errorf("outdated rules saved: %v", err)
	}
}

func TestRuleDebug(t *testing.T) {
	f := &fake{campusID: 1, group: "Folieneditoren", agenda: testAgenda}
	dir := setup(t, f)
	app := newWebApp("1.2.3")
	if _, err := call[*done](t, app, "setup", setupInput{CampusID: 1, Group: "Folieneditoren", Template: filepath.Join(dir, "Vorlage.potx")}); err != nil {
		t.Fatal(err)
	}
	out, err := call[*rulesOutput](t, app, "rules", campusInput{1})
	if err != nil {
		t.Fatal(err)
	}
	state, err := call[*stateOutput](t, app, "state", stateInput{CampusID: 1})
	if err != nil || len(state.Services) == 0 {
		t.Fatalf("%+v, %v", state, err)
	}
	// Unsaved: "Lied: Rückenwind" (item 4) gets a rule of its own in front.
	rows := append([]rules.Row{{Position: "Rückenwind", Template: "Lesung", Contents: []rules.Content{rules.Static}}}, out.Rows...)
	in := debugInput{jobInput: jobInput{CampusID: 1, EventID: state.Services[0].ID, Reload: true}, Rows: rows}
	loads := atomic.LoadInt32(&f.agendaLoads)
	got, err := call[*debugOutput](t, app, "debug", in)
	if err != nil || len(got.Items) != 4 || got.Error != "" {
		t.Fatalf("%+v, %v", got, err)
	}
	if item := got.Items[3]; fmt.Sprint(item.Rows) != "[0]" || len(item.Steps) != 1 || item.Steps[0] != "Lesung" {
		t.Errorf("item 4: %+v", item)
	}
	if item := got.Items[0]; !item.Header || item.Rows != nil || item.Suggestion != "Beginn" {
		t.Errorf("header without rule: %+v", item)
	}
	if len(got.Before) == 0 || len(got.After) == 0 || len(got.Items[1].Steps) == 0 {
		t.Errorf("slides missing: %+v", got)
	}
	// The next evaluation uses what was loaded; a faulty rule is reported.
	in.Reload = false
	in.Rows = append(slices.Clone(rows), rules.Row{Position: "VOR", Template: "Lesung", Contents: []rules.Content{rules.Reading}})
	got, err = call[*debugOutput](t, app, "debug", in)
	if err != nil || !strings.Contains(got.Error, "Regel "+fmt.Sprint(len(in.Rows))) || len(got.Items) != 4 {
		t.Errorf("%+v, %v", got, err)
	}
	if n := atomic.LoadInt32(&f.agendaLoads) - loads; n != 1 {
		t.Errorf("running plan loaded %d times", n)
	}
	if after, _ := os.ReadFile(filepath.Join(dir, "gemeinden", "standorta-1", "regeln.txt")); strings.Contains(string(after), "Rückenwind") {
		t.Error("debug view saved the rules")
	}
}

// day is a day from today on, as written in posts.
func day(days int) string { return time.Now().AddDate(0, 0, days).Format("02.01.") }

// shownDay is a day as the preview writes it, without leading zeros.
func shownDay(days int) string { return time.Now().AddDate(0, 0, days).Format("2.1.") }

// testPosts is the answer of /posts with a post "Gemeinde-News" for the
// services of the fake (in 2 and 9 days).
func testPosts(t *testing.T) string {
	t.Helper()
	content := "**Wochenprogramm " + day(2) + "-" + day(8) + "**\\\nMi 19:30 Uhr Hauskreis\n\n" +
		"**Vorschau**\\\n" + day(5) + " Kinderkino\\\n" + day(10) + " Ausflug: mit Picknick\n\n" +
		"**Terminvorschau**\\\n" + day(10) + " Ausflug ins Grüne\\\n" + day(20) + " Sommerfest\n\n" +
		"**Geburtstagskinder:**\\\n" + day(3) + " Person D"
	post, err := json.Marshal(map[string]any{"guid": "g1", "title": "Gemeinde-News Monat", "content": content,
		"publishedDate": time.Now().AddDate(0, 0, -1).UTC().Format(time.RFC3339)})
	if err != nil {
		t.Fatal(err)
	}
	return `{"data":[` + string(post) + `]}`
}

func TestWebLists(t *testing.T) {
	f := &fake{campusID: 1, group: "Folieneditoren", agenda: testAgenda, posts: testPosts(t)}
	dir := setup(t, f)
	app := newWebApp("1.2.3")
	if _, err := call[*done](t, app, "setup", setupInput{CampusID: 1, Group: "Folieneditoren", Template: filepath.Join(dir, "Vorlage.potx")}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "gemeinden", "standorta-1", "regeln.txt"), []byte(`"VOR" "Lesung" "Vorschau"`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state, err := call[*stateOutput](t, app, "state", stateInput{CampusID: 1})
	if err != nil || len(state.Services) == 0 || state.NewsTitle != "Gemeinde-News *" || state.BirthdayTitle != "Geburtstagskinder*" {
		t.Fatalf("%+v, %v", state, err)
	}
	in := jobInput{CampusID: 1, EventID: state.Services[0].ID}
	out, err := call[*jobOutput](t, app, "preview", in)
	if err != nil || len(out.Lists) != 1 {
		t.Fatalf("%+v, %v", out, err)
	}
	list := out.Lists[0]
	var shown []string
	for _, item := range list.Items {
		shown = append(shown, fmt.Sprintf("%v %v %s %v", item.Checked, item.Differs, item.Text, item.Sources))
	}
	want := []string{
		"false true " + shownDay(5) + " Kinderkino [Vorschau]",
		"true false " + shownDay(10) + " Ausflug ins Grüne [Terminvorschau Vorschau]",
		"true false " + shownDay(20) + " Sommerfest [Terminvorschau]",
	}
	if strings.Join(shown, "\n") != strings.Join(want, "\n") || list.Same || list.Content != "Vorschau" || len(list.Notes) != 1 {
		t.Errorf("list %+v:\n%s", list, strings.Join(shown, "\n"))
	}
	if len(out.Steps) != 1 || strings.Contains(out.Steps[0].Text, "Kinderkino") || !strings.Contains(out.Steps[0].Text, "Sommerfest") {
		t.Errorf("steps: %+v", out.Steps)
	}

	// The choice on the page counts, without asking ChurchTools again.
	asked := atomic.LoadInt32(&f.requests)
	in.Lists = map[string]bool{list.Items[0].Key: true, list.Items[2].Key: false}
	out, err = call[*jobOutput](t, app, "preview", in)
	if err != nil || len(out.Steps) != 1 || !strings.Contains(out.Steps[0].Text, "Kinderkino") || strings.Contains(out.Steps[0].Text, "Sommerfest") || !out.Lists[0].Items[0].Checked {
		t.Errorf("%+v, %v", out, err)
	}
	if n := atomic.LoadInt32(&f.requests) - asked; n != 0 {
		t.Errorf("%d requests to ChurchTools for a choice", n)
	}

	// Titles of the posts.
	sources := sourcesInput{CampusID: 1, NewsTitle: " Neuigkeiten* ", BirthdayTitle: ""}
	if _, err := call[*done](t, app, "sources", sources); err != nil {
		t.Fatal(err)
	}
	state, err = call[*stateOutput](t, app, "state", stateInput{CampusID: 1})
	if err != nil || state.NewsTitle != "Neuigkeiten*" || state.BirthdayTitle != "Geburtstagskinder*" {
		t.Errorf("%+v, %v", state, err)
	}
	sources.NewsTitle = strings.Repeat("x", 201)
	if _, err := call[*done](t, app, "sources", sources); err == nil {
		t.Error("long title accepted")
	}
	out, err = call[*jobOutput](t, app, "preview", in)
	if err != nil || len(out.Lists) != 1 || len(out.Lists[0].Items) != 0 || !strings.Contains(strings.Join(out.Warnings, " "), "Kein Beitrag") {
		t.Errorf("%+v, %v", out, err)
	}
}

func TestStreamProgress(t *testing.T) {
	f := &fake{campusID: 1, group: "Folieneditoren", agenda: testAgenda}
	dir := setup(t, f)
	app := newWebApp("1.2.3")
	if _, err := call[*done](t, app, "setup", setupInput{CampusID: 1, Group: "Folieneditoren", Template: filepath.Join(dir, "Vorlage.potx")}); err != nil {
		t.Fatal(err)
	}
	state, err := call[*stateOutput](t, app, "state", stateInput{CampusID: 1})
	if err != nil || len(state.Services) == 0 {
		t.Fatalf("%+v, %v", state, err)
	}
	run := func(name string, in jobInput) (*jobOutput, []string) {
		t.Helper()
		body, _ := json.Marshal(in)
		var notes []string
		out, err := app.server(8790).Streams[name](body, func(text string) { notes = append(notes, text) })
		if err != nil {
			t.Fatal(err)
		}
		return out.(*jobOutput), notes
	}
	in := jobInput{CampusID: 1, EventID: state.Services[0].ID, Reload: true}
	loads := atomic.LoadInt32(&f.agendaLoads)
	_, notes := run("preview", in)
	if !slices.Contains(notes, "Ablauf wird aus ChurchTools gelesen …") || !slices.Contains(notes, "Folien werden geplant …") {
		t.Errorf("preview: %q", notes)
	}
	// Creating uses what the preview loaded.
	in.Reload = false
	out, notes := run("create", in)
	joined := strings.Join(notes, "\n")
	if out.Slides == 0 || strings.Contains(joined, "Ablauf wird") || !strings.Contains(joined, "Folien erzeugt (Schritt 1 von") ||
		!strings.Contains(joined, fmt.Sprintf("Foliensatz mit %d Folien wird gespeichert", out.Slides)) {
		t.Errorf("create %d slides: %q", out.Slides, notes)
	}
	if n := atomic.LoadInt32(&f.agendaLoads) - loads; n != 1 {
		t.Errorf("running plan loaded %d times", n)
	}
}
