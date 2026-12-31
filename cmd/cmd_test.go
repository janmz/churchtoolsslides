package cmd

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/janmz/churchtools-utilities/ctconfig"

	"github.com/janmz/churchtools-slides/internal/config"
	"github.com/janmz/churchtools-slides/internal/pptx"
	"github.com/janmz/churchtools-slides/internal/pptx/pptxtest"
)

// fake is a small ChurchTools with two campuses. The person's campus and
// groups can be changed by the tests.
type fake struct {
	campusID int
	group    string
	agenda   string
	// posts is the answer of /posts, "" = none.
	posts string
	// agendaLoads counts the requests of the running plan.
	agendaLoads int32
	// requests counts all requests.
	requests int32
}

func (f *fake) handler() http.Handler {
	mux := http.NewServeMux()
	reply := func(path string, body func() string) {
		mux.HandleFunc(path, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, body())
		})
	}
	fixed := func(body string) func() string { return func() string { return body } }
	reply("/api/csrftoken", fixed(`{"data":"token"}`))
	reply("/api/whoami", func() string {
		return fmt.Sprintf(`{"data":{"id":5,"firstName":"Person","lastName":"A","campusId":%d}}`, f.campusID)
	})
	reply("/api/campuses", fixed(`{"data":[{"id":1,"name":"Standort A"},{"id":2,"name":"Standort B"}]}`))
	reply("/api/calendars", fixed(`{"data":[{"id":10,"name":"A","campusId":1},{"id":20,"name":"B","campusId":2}]}`))
	reply("/api/services", fixed(`{"data":[{"id":7,"name":"Predigt A","serviceGroupId":1},{"id":8,"name":"Technik","serviceGroupId":1}]}`))
	reply("/api/persons/5/groups", func() string {
		return fmt.Sprintf(`{"data":[{"group":{"title":%q,"domainIdentifier":"9","apiUrl":"https://x.example/api/groups/9"}}],"meta":{"pagination":{"current":1,"lastPage":1}}}`, f.group)
	})
	reply("/api/posts", func() string {
		if f.posts == "" {
			return `{"data":[]}`
		}
		return f.posts
	})
	reply("/api/groups", fixed(`{"data":[{"id":30,"name":"Geburtstag ja"},{"id":31,"name":"Pfarrer"}]}`))
	reply("/api/events", func() string {
		event := func(id, calendar int, name string, days int, services string) string {
			start := time.Now().UTC().AddDate(0, 0, days).Truncate(time.Hour)
			return fmt.Sprintf(`{"id":%d,"name":%q,"startDate":%q,"endDate":%q,"isCanceled":false,"calendar":{"title":"K","domainIdentifier":"%d"},"eventServices":[%s]}`,
				id, name, start.Format(time.RFC3339), start.Add(time.Hour).Format(time.RFC3339), calendar, services)
		}
		return `{"data":[` + strings.Join([]string{
			event(103, 10, "Gottesdienst", 9, `{"id":1,"serviceId":7,"name":null,"person":{"title":"Person B","domainIdentifier":"6"},"isValid":true,"isAccepted":true},{"id":2,"serviceId":8,"name":"Person C","person":null,"isValid":true,"isAccepted":true}`),
			event(99, 10, "Gottesdienst", -1, ""),
			event(100, 20, "Gottesdienst", 1, ""),
			event(101, 10, "Chorprobe", 1, ""),
			event(102, 10, "Abendgottesdienst", 2, ""),
		}, ",") + `]}`
	})
	mux.HandleFunc("/api/events/102/agenda", func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&f.agendaLoads, 1)
		if f.agenda == "" {
			http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
			return
		}
		fmt.Fprint(w, f.agenda)
	})
	mux.HandleFunc("/kirchenjahr/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/tag/") {
			fmt.Fprint(w, `<h3><span>Spruch der Woche</span></h3><div>"Freuet euch" | Phil 4,4</div>`)
			return
		}
		for d := -10; d <= 10; d++ {
			fmt.Fprintf(w, `<a href="http://%s/kirchenjahr/tag/" data-holiday-date="%s" data-holiday-title="Tag">`, r.Host, time.Now().AddDate(0, 0, d).Format("02.01.2006"))
		}
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&f.requests, 1)
		mux.ServeHTTP(w, r)
	})
}

const testAgenda = `{"data":{"items":[
	{"id":1,"type":"header","title":"Beginn","startTimes":[]},
	{"id":2,"type":"song","title":"Lied","note":"1-3","song":{"title":"Schöpfer der Welt GB 42","arrangement":"Standard"}},
	{"id":3,"type":"text","title":"Lesung: Jesaja 60,1-3","note":"","startTimes":{"102":"2026-01-01T10:00:00Z"}},
	{"id":4,"type":"text","title":"Lied: Rückenwind","note":""}
]}}`

// setup starts the fake server and prepares login and working directory.
func setup(t *testing.T, f *fake) (dir string) {
	t.Helper()
	srv := httptest.NewServer(f.handler())
	t.Cleanup(srv.Close)
	home := t.TempDir()
	ctconfig.SetTestEnvironment(home)
	configPath = filepath.Join(home, "profil", "config.json")
	if err := config.Save(configPath, config.Config{BaseURL: srv.URL, LoginTokenPassword: "geheim"}); err != nil {
		t.Fatal(err)
	}
	verseURL = srv.URL + "/kirchenjahr/"
	workDir, campusFlag, dateFlag, dryRun = t.TempDir(), "", "", false
	if err := os.WriteFile(filepath.Join(workDir, "Vorlage.potx"), pptxtest.File(pptxtest.Options{Template: true, Slides: []string{"Muster"}}), 0o600); err != nil {
		t.Fatal(err)
	}
	return workDir
}

func run(t *testing.T) (string, error) {
	t.Helper()
	var out bytes.Buffer
	createCmd.SetOut(&out)
	err := runCreate(createCmd)
	return out.String(), err
}

func TestCreateEndToEnd(t *testing.T) {
	dir := setup(t, &fake{campusID: 1, group: "Folieneditoren", agenda: testAgenda})
	songs := filepath.Join(dir, "gemeinden", "standorta-1", "lieder")
	dryRun = true // creates the campus, but no presentation
	if out, err := run(t); err != nil || strings.Contains(out, "Fertig") {
		t.Fatalf("%v\n%s", err, out)
	}
	if err := os.WriteFile(filepath.Join(songs, "Rückenwind.pptx"), pptxtest.File(pptxtest.Options{Theme: "Lied", Slides: []string{"Vers 1", "Vers 2"}}), 0o600); err != nil {
		t.Fatal(err)
	}
	dryRun = false
	out, err := run(t)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Standort A: Abendgottesdienst", "Freuet euch / Philipper 4, 4 | 42", "Lied 42 / Strophen 1-3 | Schöpfer der Welt",
		"Lesung: Jesaja 60,1-3", "Rückenwind.pptx", "Predigt: Person B", "Fertig: 6 Folien"} {
		if !strings.Contains(out, want) {
			t.Errorf("%q missing in:\n%s", want, out)
		}
	}
	files, _ := filepath.Glob(filepath.Join(dir, "gemeinden", "standorta-1", "foliensaetze", "*.pptx"))
	if len(files) != 1 {
		t.Fatalf("files = %v", files)
	}
	data, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	if p, err := pptx.Open(data); err != nil || p.SlideCount() != 6 {
		t.Errorf("presentation: %v", err)
	}
}

func TestCreateWithMacroTemplate(t *testing.T) {
	dir := setup(t, &fake{campusID: 1, group: "Folieneditoren", agenda: testAgenda})
	if err := os.Remove(filepath.Join(dir, "Vorlage.potx")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "Vorlage.potm"), pptxtest.File(pptxtest.Options{Macros: true, Slides: []string{"Muster"}}), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := run(t); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	campus := filepath.Join(dir, "gemeinden", "standorta-1")
	if _, err := os.Stat(filepath.Join(campus, "vorlage.potm")); err != nil {
		t.Errorf("copy of the template: %v", err)
	}
	files, _ := filepath.Glob(filepath.Join(campus, "foliensaetze", "*.pptx"))
	if len(files) != 1 {
		t.Fatalf("files = %v", files)
	}
	data, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	if p, err := pptx.Open(data); err != nil || p.Macros || bytes.Contains(data, []byte("vbaProject")) {
		t.Errorf("presentation: %v", err)
	}
}

func TestCreateErrors(t *testing.T) {
	for _, tt := range []struct {
		name, want string
		fake       fake
		campus     string
		date       string
	}{
		{"not in group", "nicht Mitglied", fake{campusID: 1, group: "Andere"}, "", ""},
		{"no campus", "--campus", fake{group: "Folieneditoren"}, "", ""},
		{"no agenda", "noch keinen Ablauf", fake{campusID: 2, group: "Folieneditoren"}, "Standort A", ""},
		{"no service on date", "keinen Gottesdienst", fake{campusID: 1, group: "Folieneditoren"}, "", "2020-01-01"},
		{"bad date", "JJJJ-MM-TT", fake{campusID: 1, group: "Folieneditoren"}, "", "1.1.2027"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := setup(t, &tt.fake)
			campusFlag, dateFlag = tt.campus, tt.date
			if _, err := run(t); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want %q", err, tt.want)
			}
			if tt.name == "not in group" {
				if _, err := os.Stat(filepath.Join(dir, "gemeinden")); err == nil {
					t.Error("directory created without permission")
				}
			}
		})
	}
}

func TestDateAndNextService(t *testing.T) {
	setup(t, &fake{campusID: 1, group: "Folieneditoren", agenda: testAgenda})
	s, err := openSession()
	if err != nil {
		t.Fatal(err)
	}
	current, next, err := s.pickService(time.Now().UTC().AddDate(0, 0, 2).Truncate(time.Hour).In(s.loc).Format("2006-01-02"))
	if err != nil || current.ID != 102 || next == nil || next.ID != 103 {
		t.Fatalf("current %d, next %v, err %v", current.ID, next, err)
	}
	if service, err := s.nextService(*next); err != nil || service.Preacher != "Person B" || !service.Confirmed {
		t.Errorf("service = %+v", service)
	}
}

func TestCleanPath(t *testing.T) {
	for in, want := range map[string]string{
		` "C:\Lieder\A b.pptx" `: `C:\Lieder\A b.pptx`,
		`& 'C:\Lieder\A.pptx'`:   `C:\Lieder\A.pptx`,
		``:                       ``,
	} {
		if got := cleanPath(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}
