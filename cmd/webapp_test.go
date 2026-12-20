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
// It ends when the file "ende" appears in the working directory.
func TestWebInterfaceInBrowser(t *testing.T) {
	port, _ := strconv.Atoi(os.Getenv("CT_SLIDES_UI"))
	if port == 0 {
		t.Skip("CT_SLIDES_UI nicht gesetzt")
	}
	dir := setup(t, &fake{campusID: 1, group: "Folieneditoren", agenda: testAgenda})
	cfg, err := config.LoadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(configPath); err != nil {
		t.Fatal(err)
	}
	writeSong(t, filepath.Join(dir, "Beispiellied.pptx"))
	server := newWebApp("Test").server(port)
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
	} {
		in.Rows = append(slices.Clone(out.Rows), bad)
		if _, err := call[*done](t, app, "saveRules", in); err == nil || !strings.Contains(err.Error(), "Regel 8") {
			t.Errorf("%+v: %v", bad, err)
		}
	}
	if after, _ := os.ReadFile(path); string(after) != string(before) {
		t.Error("rejected rules changed the file")
	}
	in.Rows = append(slices.Clone(out.Rows), rules.Row{Position: "Beginn", Template: "Lesung", Contents: []rules.Content{rules.Static}})
	if _, err := call[*done](t, app, "saveRules", in); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(path)
	if !strings.HasPrefix(string(after), string(before)) || !strings.Contains(string(after), "Statisch-Lesung") {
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
