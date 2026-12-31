package cmd

import (
	"encoding/json"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

// sermonAgenda has a sermon with a Bible passage in the title.
var sermonAgenda = strings.Replace(testAgenda, `{"id":4,`,
	`{"id":5,"type":"text","title":"Predigt zur Jahreslosung Jeremia 41,10","note":""},{"id":4,`, 1)

// comfyFake answers like ComfyUI and finishes every job at once.
func comfyFake(t *testing.T, prompts *[]string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/system_stats":
			_, _ = io.WriteString(w, `{}`)
		case "/object_info/CheckpointLoaderSimple":
			_, _ = io.WriteString(w, `{"CheckpointLoaderSimple":{"input":{"required":{"ckpt_name":[["flux1-dev-fp8.safetensors"],{}]}}}}`)
		case "/prompt":
			var body struct {
				Prompt map[string]struct {
					Inputs map[string]any `json:"inputs"`
				} `json:"prompt"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			*prompts = append(*prompts, body.Prompt["2"].Inputs["text"].(string))
			_, _ = io.WriteString(w, `{"prompt_id":"p1"}`)
		case "/history/p1":
			_, _ = io.WriteString(w, `{"p1":{"outputs":{"7":{"images":[{"filename":"a.png","subfolder":"","type":"temp"}]}},"status":{"status_str":"success","completed":true}}}`)
		case "/view":
			img := image.NewRGBA(image.Rect(0, 0, 136, 77))
			for i := range img.Pix {
				img.Pix[i] = uint8(180 + i%60)
			}
			_ = png.Encode(w, img)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestWebSermon(t *testing.T) {
	dir := setup(t, &fake{campusID: 1, group: "Folieneditoren", agenda: sermonAgenda})
	app := newWebApp("1.2.3")
	if _, err := call[*done](t, app, "setup", setupInput{CampusID: 1, Group: "Folieneditoren", Template: filepath.Join(dir, "Vorlage.potx")}); err != nil {
		t.Fatal(err)
	}
	state, err := call[*stateOutput](t, app, "state", stateInput{CampusID: 1})
	if err != nil || len(state.Services) == 0 {
		t.Fatalf("%+v, %v", state, err)
	}
	if state.ImageModel != "flux1-dev-fp8.safetensors" || !strings.Contains(state.ImagePrompt, "<bibelstelle>") || state.ComfyURL != "http://127.0.0.1:8188" {
		t.Errorf("image settings %q %q %q", state.ImageModel, state.ImagePrompt, state.ComfyURL)
	}
	// Never the ComfyUI of this computer: an address where nobody answers.
	stopped := httptest.NewServer(http.NotFoundHandler())
	stopped.Close()
	if _, err := call[*done](t, app, "image", imageInput{CampusID: 1, ComfyURL: stopped.URL}); err != nil {
		t.Fatal(err)
	}
	in := jobInput{CampusID: 1, EventID: state.Services[0].ID, Reload: true}
	out, err := call[*jobOutput](t, app, "preview", in)
	if err != nil {
		t.Fatal(err)
	}
	s := out.Sermon
	if s == nil || s.Passage != "Jeremia 41, 10" || strings.Join(s.Chosen, ",") != "fest" || s.GermanLink != "https://www.bibleserver.com/HFA/Jeremia41,10" ||
		s.EnglishLink != "https://www.bibleserver.com/NIV/Jeremia41,10" || len(s.Modes) != 5 {
		t.Fatalf("sermon %+v", s)
	}

	// The texts are stored for the service and fill the slides.
	in.Reload = false
	in.Sermon = &sermonInput{Modes: []string{"titel", "zweisprachig"}, German: "10 Fürchte dich nicht.", English: "10 So do not fear."}
	if _, err := call[*jobOutput](t, app, "preview", in); err != nil {
		t.Fatal(err)
	}
	in.Sermon = nil
	if out, err = call[*jobOutput](t, app, "preview", in); err != nil {
		t.Fatal(err)
	}
	if strings.Join(out.Sermon.Chosen, ",") != "titel,zweisprachig" || out.Sermon.English != "10 So do not fear." {
		t.Errorf("stored choice %+v", out.Sermon)
	}
	found := false
	for _, step := range out.Steps {
		found = found || strings.Contains(step.Text, "Jeremia 41, 10 | Fürchte dich nicht. / Hoffnung für alle / ‖ / So do not fear.")
	}
	if !found {
		t.Errorf("steps %+v", out.Steps)
	}
	if _, err := call[*jobOutput](t, app, "preview", jobInput{CampusID: 1, EventID: in.EventID, Sermon: &sermonInput{Modes: []string{"unbekannt"}}}); err == nil {
		t.Error("unknown mode accepted")
	}

	// Picture: ComfyUI is not running.
	in.Sermon = &sermonInput{Modes: []string{"bild"}}
	if out, err = call[*jobOutput](t, app, "preview", in); err != nil {
		t.Fatal(err)
	}
	if out.Sermon.ComfyError == "" || out.Sermon.Picture != "" || !strings.Contains(out.Sermon.PromptPreview, "Predigt zu Jeremia 41, 10.") {
		t.Errorf("without ComfyUI %+v", out.Sermon)
	}
	var prompts []string
	comfy := comfyFake(t, &prompts)
	if _, err := call[*done](t, app, "image", imageInput{CampusID: 1, ComfyURL: "ftp://x"}); err == nil {
		t.Error("bad address accepted")
	}
	if _, err := call[*done](t, app, "image", imageInput{CampusID: 1, ComfyURL: comfy.URL, Model: "flux1-dev-fp8.safetensors", Prompt: "Bild zu <bibelstelle>: <titel>"}); err != nil {
		t.Fatal(err)
	}
	models, err := call[*modelsOutput](t, app, "models", campusInput{CampusID: 1})
	if err != nil || strings.Join(models.Models, ",") != "flux1-dev-fp8.safetensors" {
		t.Errorf("models %+v, %v", models, err)
	}
	body, _ := json.Marshal(in)
	var notes []string
	painted, err := app.server(8790).Streams["paint"](body, func(text string) { notes = append(notes, text) })
	if err != nil {
		t.Fatal(err)
	}
	if painted.(*paintOutput).Picture == "" || len(prompts) != 1 || prompts[0] != "Bild zu Jeremia 41, 10: Predigt zur Jahreslosung Jeremia 41,10" {
		t.Errorf("painted %+v, prompts %q, notes %q", painted, prompts, notes)
	}
	if out, err = call[*jobOutput](t, app, "preview", in); err != nil {
		t.Fatal(err)
	}
	if out.Sermon.ComfyError != "" || out.Sermon.Picture == "" {
		t.Errorf("with picture %+v", out.Sermon)
	}
	picture, err := call[*pictureOutput](t, app, "picture", in)
	if err != nil || !strings.HasPrefix(picture.Data, "data:image/png;base64,iVBORw0KGg") {
		t.Errorf("picture %.40q, %v", picture.Data, err)
	}
}
