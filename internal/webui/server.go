// Package webui is the HTTP side of the local web interface: it delivers the
// embedded page and passes its requests to actions. It knows nothing about
// ChurchTools.
//
// The server listens only on this PC, but other programs, other users and web
// pages opened in the browser can reach it as well. The page itself is public;
// every action and download needs a key in a request header, a local host name
// (against DNS rebinding) and the same origin. The page gets the key once for
// the token in the link printed by the program. A cookie would not do: browsers
// send cookies to all ports of a host, so any other local server would see it.
package webui

import (
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/janmz/churchtools-utilities/textnorm"
)

const (
	maxBodyBytes = 1 << 20
	address      = "127.0.0.1"
)

//go:embed static
var staticFiles embed.FS

// Action answers a request of the page. body is a JSON object; the result is
// sent as JSON.
type Action func(body []byte) (any, error)

// Stream is an action that reports what it is doing: each call of progress
// sends a line {"progress": text}, the end {"result": …} or {"error": …}.
type Stream func(body []byte, progress func(text string)) (any, error)

// Server is the web interface.
type Server struct {
	Port    int
	Actions map[string]Action // POST /api/<name>
	Streams map[string]Stream // POST /stream/<name>, answered as JSON lines
	// Deck returns the path of a stored presentation for the download.
	Deck func(name string) (string, error)

	// NewLink is called with a new link when the last one was used.
	NewLink func(url string)

	mu    sync.Mutex
	token string // valid once
	key   string
}

// keyHeader carries the access key.
const keyHeader = "X-Slides-Key"

// Listen opens the port on this PC only and creates the access token.
func (s *Server) Listen() (net.Listener, error) {
	listener, err := net.Listen("tcp", net.JoinHostPort(address, strconv.Itoa(s.Port)))
	if err != nil {
		return nil, err
	}
	s.Port = listener.Addr().(*net.TCPAddr).Port
	s.token, s.key = rand.Text(), rand.Text()
	return listener, nil
}

// URL is the link that opens the page and grants access once. Browsers do not
// send the part after # to a server.
func (s *Server) URL() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return fmt.Sprintf("http://%s:%d/#%s", address, s.Port, s.token)
}

// HTTPServer returns the server for the listener.
func (s *Server) HTTPServer() *http.Server {
	return &http.Server{Handler: s.handler(), ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second}
}

func (s *Server) handler() http.Handler {
	static, err := fs.Sub(staticFiles, "static")
	if err != nil {
		panic(err) // embedded at build time
	}
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(static))
	mux.HandleFunc("POST /zugang", s.serveKey)
	mux.HandleFunc("POST /api/{action}", s.withKey(s.serveAction))
	mux.HandleFunc("POST /stream/{action}", s.withKey(s.serveStream))
	mux.HandleFunc("GET /foliensatz/{name}", s.withKey(s.serveDeck))
	return s.guard(http.NewCrossOriginProtection().Handler(mux))
}

// guard checks the host name and sets the security headers.
func (s *Server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src data:; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		if r.Host != fmt.Sprintf("%s:%d", address, s.Port) && r.Host != fmt.Sprintf("localhost:%d", s.Port) {
			http.Error(w, "Unbekannter Rechnername", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// serveKey exchanges the token of the link for the access key. Each token is
// valid once.
func (s *Server) serveKey(w http.ResponseWriter, r *http.Request) {
	token, _ := io.ReadAll(http.MaxBytesReader(w, r.Body, 100))
	s.mu.Lock()
	ok := equal(string(token), s.token)
	if ok {
		s.token = rand.Text()
	}
	s.mu.Unlock()
	if !ok {
		http.Error(w, "Dieser Link wurde schon benutzt. Bitte den neuesten Link aus dem Programmfenster öffnen.", http.StatusForbidden)
		return
	}
	if s.NewLink != nil {
		s.NewLink(s.URL())
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = io.WriteString(w, s.key)
}

// withKey refuses requests without the access key.
func (s *Server) withKey(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !equal(r.Header.Get(keyHeader), s.key) {
			http.Error(w, "Kein Zugriff. Bitte den neuesten Link aus dem Programmfenster von churchtools-slides öffnen.", http.StatusForbidden)
			return
		}
		next(w, r)
	}
}

func equal(got, want string) bool {
	return want != "" && subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

func (s *Server) serveAction(w http.ResponseWriter, r *http.Request) {
	action, ok := s.Actions[r.PathValue("action")]
	if !ok {
		http.NotFound(w, r)
		return
	}
	var body json.RawMessage
	var result any
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes)).Decode(&body)
	if err == nil {
		result, err = action(body)
	}
	status := http.StatusOK
	if err != nil {
		status = http.StatusUnprocessableEntity
		result = map[string]string{"error": PrintableLines(err.Error())}
	}
	data, err := json.Marshal(result)
	if err != nil {
		http.Error(w, "Antwort fehlerhaft", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(data)
}

// serveStream runs a Stream; once the first line is sent the status is 200,
// errors come as the last line.
func (s *Server) serveStream(w http.ResponseWriter, r *http.Request) {
	stream, ok := s.Streams[r.PathValue("action")]
	if !ok {
		http.NotFound(w, r)
		return
	}
	var body json.RawMessage
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes)).Decode(&body); err != nil {
		http.Error(w, "Anfrage fehlerhaft", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
	flusher, _ := w.(http.Flusher)
	send := func(line any) {
		data, err := json.Marshal(line)
		if err != nil {
			data, _ = json.Marshal(map[string]string{"error": "Antwort fehlerhaft"})
		}
		_, _ = w.Write(append(data, '\n'))
		if flusher != nil {
			flusher.Flush()
		}
	}
	result, err := stream(body, func(text string) { send(map[string]string{"progress": PrintableLines(text)}) })
	if err != nil {
		send(map[string]string{"error": PrintableLines(err.Error())})
		return
	}
	send(map[string]any{"result": result})
}

func (s *Server) serveDeck(w http.ResponseWriter, r *http.Request) {
	path, err := s.Deck(r.PathValue("name"))
	if err != nil {
		http.Error(w, textnorm.Printable(err.Error()), http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.presentationml.presentation")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filepath.Base(path)}))
	http.ServeFile(w, r, path)
}

// Decode reads the body of an action.
func Decode[T any](body []byte) (T, error) {
	var v T
	if err := json.Unmarshal(body, &v); err != nil {
		return v, errors.New("ungültige Anfrage")
	}
	return v, nil
}
