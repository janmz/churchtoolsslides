package comfy

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// png is the beginning of a PNG picture.
var png = append([]byte("\x89PNG\r\n\x1a\n"), "Bild"...)

// fake answers like ComfyUI: the job is finished after polls questions.
type fake struct {
	mu       sync.Mutex
	workflow map[string]map[string]any
	polls    int
	fail     string // error message of the run, "" = success
	models   string // answer of /object_info
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch {
	case r.URL.Path == "/system_stats":
		_, _ = io.WriteString(w, `{"system":{}}`)
	case r.URL.Path == "/object_info/CheckpointLoaderSimple":
		_, _ = io.WriteString(w, f.models)
	case r.URL.Path == "/prompt" && r.Method == http.MethodPost:
		var body struct {
			Prompt map[string]map[string]any `json:"prompt"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if body.Prompt["1"]["inputs"].(map[string]any)["ckpt_name"] == "fehlt.safetensors" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":{"message":"Prompt outputs failed validation"},"node_errors":{"1":{"errors":[{"message":"Value not in list","details":"ckpt_name: 'fehlt.safetensors' not in [...]"}]}}}`)
			return
		}
		f.workflow = body.Prompt
		_, _ = io.WriteString(w, `{"prompt_id":"abc","number":1,"node_errors":{}}`)
	case r.URL.Path == "/queue":
		_, _ = io.WriteString(w, `{"queue_running":[],"queue_pending":[[1,"abc",{},{},["7"]]]}`)
	case r.URL.Path == "/history/abc":
		f.polls--
		switch {
		case f.polls > 0:
			_, _ = io.WriteString(w, `{}`)
		case f.fail != "":
			_, _ = io.WriteString(w, `{"abc":{"outputs":{},"status":{"status_str":"error","completed":false,"messages":[["execution_error",{"exception_message":"`+f.fail+`"}]]}}}`)
		default:
			_, _ = io.WriteString(w, `{"abc":{"outputs":{"7":{"images":[{"filename":"b.png","subfolder":"","type":"temp"}]}},"status":{"status_str":"success","completed":true,"messages":[]}}}`)
		}
	case r.URL.Path == "/view" && r.URL.Query().Get("filename") == "b.png" && r.URL.Query().Get("type") == "temp":
		_, _ = w.Write(png)
	default:
		http.NotFound(w, r)
	}
}

func TestGenerate(t *testing.T) {
	f := &fake{polls: 2}
	server := httptest.NewServer(f)
	defer server.Close()
	c := Client{URL: server.URL, Poll: time.Millisecond}
	var notes []string
	picture, err := c.Generate(context.Background(), Request{Model: "flux1-dev-fp8.safetensors", Prompt: "Ein Bild", Width: 1360, Height: 768}, func(s string) { notes = append(notes, s) })
	if err != nil {
		t.Fatal(err)
	}
	if string(picture) != string(png) {
		t.Errorf("picture %q", picture)
	}
	if len(notes) != 1 || !strings.Contains(notes[0], "wartet in ComfyUI auf 0 andere") {
		t.Errorf("progress %q", notes)
	}
	inputs := func(node string) map[string]any { return f.workflow[node]["inputs"].(map[string]any) }
	if inputs("2")["text"] != "Ein Bild" || inputs("4")["width"] != 1360.0 || inputs("5")["cfg"] != 1.0 || f.workflow["8"]["class_type"] != "FluxGuidance" {
		t.Errorf("workflow %v", f.workflow)
	}
	if seed := inputs("5")["seed"].(float64); seed <= 0 || seed > 1<<50 {
		t.Errorf("seed %v", seed)
	}

	// SDXL: sampler settings without guidance.
	f.polls = 1
	if _, err := c.Generate(context.Background(), Request{Model: "juggernautXL.safetensors", Prompt: "x", Width: 8, Height: 8}, nil); err != nil {
		t.Fatal(err)
	}
	if _, ok := f.workflow["8"]; ok || inputs("5")["cfg"] == 1.0 || inputs("3")["text"] == "" {
		t.Errorf("SDXL workflow %v", f.workflow)
	}
}

func TestGenerateErrors(t *testing.T) {
	f := &fake{polls: 1, fail: "out of memory"}
	server := httptest.NewServer(f)
	defer server.Close()
	c := Client{URL: server.URL, Poll: time.Millisecond}
	if _, err := c.Generate(context.Background(), Request{Model: "m"}, nil); err == nil || !strings.Contains(err.Error(), "out of memory") {
		t.Errorf("failed run: %v", err)
	}
	if _, err := c.Generate(context.Background(), Request{Model: "fehlt.safetensors"}, nil); err == nil || !strings.Contains(err.Error(), "Value not in list") {
		t.Errorf("unknown model: %v", err)
	}
	server.Close()
	if err := c.Available(context.Background()); err == nil || !strings.Contains(err.Error(), "nicht erreichbar") {
		t.Errorf("stopped ComfyUI: %v", err)
	}
}

func TestModels(t *testing.T) {
	f := &fake{}
	server := httptest.NewServer(f)
	defer server.Close()
	c := Client{URL: server.URL}
	for _, answer := range []string{
		`{"CheckpointLoaderSimple":{"input":{"required":{"ckpt_name":[["a.safetensors","b.safetensors"],{}]}}}}`,
		`{"CheckpointLoaderSimple":{"input":{"required":{"ckpt_name":["COMBO",{"options":["a.safetensors","b.safetensors"]}]}}}}`,
	} {
		f.models = answer
		models, err := c.Models(context.Background())
		if err != nil || strings.Join(models, ",") != "a.safetensors,b.safetensors" {
			t.Errorf("models %q, %v", models, err)
		}
	}
}

func TestValidURL(t *testing.T) {
	for address, ok := range map[string]bool{
		"http://127.0.0.1:8188": true, "https://gpu.local": true, "ftp://x": false, "http://": false,
		"http://user:pw@host": false, "127.0.0.1:8188": false, "http://host/?a=1": false,
	} {
		if err := ValidURL(address); (err == nil) != ok {
			t.Errorf("ValidURL(%q) = %v", address, err)
		}
	}
}

// TestRealComfyUI creates a picture with the ComfyUI of this computer, only
// with CT_SLIDES_COMFY=1 (model: CT_SLIDES_COMFY_MODEL, default the Flux
// model). With CT_SLIDES_OUT=<directory> the picture is written there.
func TestRealComfyUI(t *testing.T) {
	if os.Getenv("CT_SLIDES_COMFY") != "1" {
		t.Skip("CT_SLIDES_COMFY=1 erzeugt ein Bild mit dem echten ComfyUI")
	}
	model := os.Getenv("CT_SLIDES_COMFY_MODEL")
	if model == "" {
		model = "flux1-dev-fp8.safetensors"
	}
	c := Client{}
	models, err := c.Models(context.Background())
	if err != nil || !slices.Contains(models, model) {
		t.Fatalf("models %q, %v", models, err)
	}
	picture, err := c.Generate(context.Background(), Request{
		Model: model, Width: 1360, Height: 768,
		Prompt: "Erstelle ein Bild als Hintergrundfolie für eine Predigt zu Jeremia 41, 10. Auf dem Bild soll kein Text zu sehen sein.",
	}, func(s string) { t.Log(s) })
	if err != nil {
		t.Fatal(err)
	}
	if dir := os.Getenv("CT_SLIDES_OUT"); dir != "" {
		if err := os.WriteFile(filepath.Join(dir, "predigtbild.png"), picture, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("%d bytes", len(picture))
}
