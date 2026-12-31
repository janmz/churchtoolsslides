package webui

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// request sends a request through the handler; change adapts it.
func request(s *Server, method, target string, change func(*http.Request)) *http.Response {
	r := httptest.NewRequest(method, target, strings.NewReader(`{"a":1}`))
	r.Host = "127.0.0.1:8790"
	r.Header.Set(keyHeader, s.key)
	if change != nil {
		change(r)
	}
	w := httptest.NewRecorder()
	s.handler().ServeHTTP(w, r)
	return w.Result()
}

func testServer() *Server {
	return &Server{Port: 8790, token: "einmal", key: "geheim", Actions: map[string]Action{
		"echo": func(body []byte) (any, error) { return string(body), nil },
		"fail": func([]byte) (any, error) { return nil, errors.New("kaputt\x1b[0m") },
	}, Deck: func(string) (string, error) { return "", errors.New("fehlt") }}
}

func TestAccess(t *testing.T) {
	header := func(name, value string) func(*http.Request) {
		return func(r *http.Request) { r.Header.Set(name, value) }
	}
	for _, tt := range []struct {
		name, method, target string
		change               func(*http.Request)
		want                 int
	}{
		{"page", "GET", "/", nil, 200},
		{"script", "GET", "/app.js", nil, 200},
		{"localhost", "GET", "/", func(r *http.Request) { r.Host = "localhost:8790" }, 200},
		{"action", "POST", "/api/echo", nil, 200},
		{"own origin", "POST", "/api/echo", header("Origin", "http://127.0.0.1:8790"), 200},
		{"failing action", "POST", "/api/fail", nil, 422},
		{"unknown action", "POST", "/api/x", nil, 404},
		{"missing presentation", "GET", "/foliensatz/x.pptx", nil, 404},
		{"no key", "POST", "/api/echo", func(r *http.Request) { r.Header.Del(keyHeader) }, 403},
		{"wrong key", "POST", "/api/echo", header(keyHeader, "x"), 403},
		{"download without key", "GET", "/foliensatz/x.pptx", header(keyHeader, ""), 403},
		{"wrong token", "POST", "/zugang", nil, 403},
		{"rebinding", "GET", "/", func(r *http.Request) { r.Host = "example.org:8790" }, 403},
		{"other port", "POST", "/api/echo", header("Origin", "http://127.0.0.1:8080"), 403},
		{"other site", "POST", "/api/echo", header("Sec-Fetch-Site", "cross-site"), 403},
		{"action by GET", "GET", "/api/echo", nil, 404},
	} {
		if got := request(testServer(), tt.method, tt.target, tt.change); got.StatusCode != tt.want {
			t.Errorf("%s: %d, want %d", tt.name, got.StatusCode, tt.want)
		}
	}
	body, _ := io.ReadAll(request(testServer(), "POST", "/api/fail", nil).Body)
	if strings.Contains(string(body), "u001b") {
		t.Errorf("control character sent: %s", body)
	}
}

func TestTokenIsValidOnce(t *testing.T) {
	s := testServer()
	link := ""
	s.NewLink = func(url string) { link = url }
	exchange := func(token string) (int, string) {
		resp := request(s, "POST", "/zugang", func(r *http.Request) { r.Body = io.NopCloser(strings.NewReader(token)) })
		body, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(body)
	}
	if status, key := exchange("einmal"); status != 200 || key != "geheim" {
		t.Errorf("%d %s", status, key)
	}
	if status, _ := exchange("einmal"); status != 403 {
		t.Errorf("token valid twice: %d", status)
	}
	_, token, _ := strings.Cut(link, "#")
	if status, key := exchange(token); status != 200 || key != "geheim" {
		t.Errorf("new link: %d %s", status, key)
	}
}

func TestListenOnlyLocally(t *testing.T) {
	s := &Server{}
	l, err := s.Listen()
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if !strings.HasPrefix(l.Addr().String(), "127.0.0.1:") || len(s.token) < 20 || len(s.key) < 20 || s.key == s.token {
		t.Errorf("%s, %d, %d", l.Addr(), len(s.token), len(s.key))
	}
	if _, err := (&Server{Port: s.Port}).Listen(); err == nil {
		t.Error("port opened twice")
	}
}

func TestBrowse(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"b.POTX", "a.pptx", "~$a.pptx", ".x.potx", "c.docx"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "Zz"), 0o700); err != nil {
		t.Fatal(err)
	}
	names := func(path string, extensions ...string) string {
		list, err := Browse(path, extensions, nil)
		if err != nil {
			return err.Error()
		}
		if list.Path != dir || list.Parent != filepath.Dir(dir) {
			t.Errorf("path = %q, parent = %q", list.Path, list.Parent)
		}
		var result []string
		for _, e := range list.Entries {
			result = append(result, e.Name)
		}
		return strings.Join(result, " ")
	}
	if got := names(dir, ".potx", ".pptx"); got != "Zz a.pptx b.POTX" {
		t.Error(got)
	}
	if got := names(filepath.Join(dir, "a.pptx")); got != "Zz" { // file → its directory
		t.Error(got)
	}
	for _, bad := range []string{"relativ", filepath.Join(dir, "fehlt"), `\\.\pipe\x`} {
		if _, err := Browse(bad, nil, nil); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if list, err := Browse("", nil, []string{dir}); err != nil || len(list.Entries) < 2 || list.Entries[0].Path != dir {
		t.Errorf("start page: %+v, %v", list, err)
	}
}

func TestCheckOutputDir(t *testing.T) {
	dir := t.TempDir()
	if err := CheckOutputDir(dir); err != nil {
		t.Error(err)
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Error("test file left behind")
	}
	for _, bad := range []string{"relativ", filepath.Join(dir, "fehlt")} {
		if CheckOutputDir(bad) == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestStream(t *testing.T) {
	s := testServer()
	s.Streams = map[string]Stream{
		"count": func(body []byte, progress func(string)) (any, error) {
			progress("eins")
			progress("zwei\x1b[0m")
			return string(body), nil
		},
		"fail": func(_ []byte, progress func(string)) (any, error) {
			progress("eins")
			return nil, errors.New("kaputt")
		},
	}
	read := func(target string, change func(*http.Request)) (int, string) {
		resp := request(s, "POST", target, change)
		body, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(body)
	}
	if status, body := read("/stream/count", nil); status != 200 || body != "{\"progress\":\"eins\"}\n{\"progress\":\"zwei [0m\"}\n{\"result\":\"{\\\"a\\\":1}\"}\n" {
		t.Errorf("%d %q", status, body)
	}
	if status, body := read("/stream/fail", nil); status != 200 || !strings.HasSuffix(body, "{\"error\":\"kaputt\"}\n") {
		t.Errorf("%d %q", status, body)
	}
	if status, _ := read("/stream/x", nil); status != 404 {
		t.Errorf("unknown stream: %d", status)
	}
	if status, _ := read("/stream/count", func(r *http.Request) { r.Header.Del(keyHeader) }); status != 403 {
		t.Errorf("without key: %d", status)
	}
}
