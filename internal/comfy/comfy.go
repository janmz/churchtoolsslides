// Package comfy creates pictures with a local ComfyUI
// (https://github.com/comfyanonymous/ComfyUI) through its HTTP interface:
// queue a workflow, wait for it and fetch the picture.
package comfy

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/janmz/churchtools-utilities/iolimit"
)

// DefaultURL is the address of a ComfyUI on this computer.
const DefaultURL = "http://127.0.0.1:8188"

// Limits of the answers.
const (
	maxAnswerBytes  = 16 << 20
	maxPictureBytes = 64 << 20
	// MaxWait is how long a picture may take, waiting in the queue included.
	MaxWait = 20 * time.Minute
)

// Client talks to one ComfyUI.
type Client struct {
	URL  string       // "" = DefaultURL
	HTTP *http.Client // nil = a client with a timeout per request
	// Poll is the time between two questions about the progress; 0 = 2 s.
	Poll time.Duration
}

func (c Client) client() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 30 * time.Second}
}

func (c Client) base() string {
	if c.URL == "" {
		return DefaultURL
	}
	return strings.TrimRight(c.URL, "/")
}

// ValidURL checks an address of ComfyUI given in the settings.
func ValidURL(address string) error {
	u, err := url.Parse(address)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf("%q ist keine Adresse wie %s", address, DefaultURL)
	}
	return nil
}

// get fetches a JSON answer.
func (c Client) get(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base()+path, nil)
	if err != nil {
		return err
	}
	return c.do(req, out)
}

func (c Client) do(req *http.Request, out any) error {
	resp, err := c.client().Do(req)
	if err != nil {
		return fmt.Errorf("ComfyUI unter %s nicht erreichbar: %w", c.base(), err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := iolimit.ReadAll(resp.Body, maxAnswerBytes)
	if err != nil {
		return fmt.Errorf("antwort von ComfyUI: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("ComfyUI meldet %s: %s", resp.Status, errorText(body))
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("unerwartete Antwort von ComfyUI: %w", err)
	}
	return nil
}

// errorText takes the message out of an error answer of ComfyUI.
func errorText(body []byte) string {
	var answer struct {
		Error struct {
			Message string `json:"message"`
			Details string `json:"details"`
		} `json:"error"`
		NodeErrors map[string]struct {
			Errors []struct {
				Message string `json:"message"`
				Details string `json:"details"`
			} `json:"errors"`
		} `json:"node_errors"`
	}
	if json.Unmarshal(body, &answer) != nil {
		return iolimit.Truncate(strings.TrimSpace(string(body)), 300)
	}
	parts := []string{answer.Error.Message}
	for _, node := range answer.NodeErrors {
		for _, e := range node.Errors {
			parts = append(parts, strings.TrimSpace(e.Message+" "+e.Details))
		}
	}
	return iolimit.Truncate(strings.Join(parts, "; "), 300)
}

// Available reports whether ComfyUI answers.
func (c Client) Available(ctx context.Context) error {
	var stats map[string]any
	return c.get(ctx, "/system_stats", &stats)
}

// Models lists the checkpoints ComfyUI can load.
func (c Client) Models(ctx context.Context) ([]string, error) {
	var info map[string]struct {
		Input struct {
			Required struct {
				Name []json.RawMessage `json:"ckpt_name"`
			} `json:"required"`
		} `json:"input"`
	}
	if err := c.get(ctx, "/object_info/CheckpointLoaderSimple", &info); err != nil {
		return nil, err
	}
	field := info["CheckpointLoaderSimple"].Input.Required.Name
	if len(field) == 0 {
		return nil, errors.New("ComfyUI nennt keine Modelle")
	}
	// Older versions send the list itself, newer ones "COMBO" with options.
	var names []string
	if json.Unmarshal(field[0], &names) == nil {
		return names, nil
	}
	if len(field) > 1 {
		var combo struct {
			Options []string `json:"options"`
		}
		if json.Unmarshal(field[1], &combo) == nil {
			return combo.Options, nil
		}
	}
	return nil, errors.New("ComfyUI nennt die Modelle in einer unbekannten Form")
}

// Request describes the picture.
type Request struct {
	Model         string // checkpoint file, e.g. flux1-dev-fp8.safetensors
	Prompt        string
	Width, Height int
	Seed          uint64 // 0 = random
}

// workflow builds the workflow in the API format of ComfyUI. Flux models
// need guidance instead of a negative prompt; SDXL and others get the usual
// sampler settings.
func workflow(r Request) map[string]any {
	node := func(class string, inputs map[string]any) map[string]any {
		return map[string]any{"class_type": class, "inputs": inputs}
	}
	model := strings.ToLower(r.Model)
	flux := strings.Contains(model, "flux")
	steps, cfg, sampler, scheduler := 30, 6.0, "dpmpp_2m", "karras"
	negative := "text, letters, words, watermark, logo, signature"
	if flux {
		steps, cfg, sampler, scheduler, negative = 20, 1.0, "euler", "simple", ""
		if strings.Contains(model, "schnell") {
			steps = 4
		}
	}
	positive := []any{"2", 0}
	w := map[string]any{
		"1": node("CheckpointLoaderSimple", map[string]any{"ckpt_name": r.Model}),
		"2": node("CLIPTextEncode", map[string]any{"text": r.Prompt, "clip": []any{"1", 1}}),
		"3": node("CLIPTextEncode", map[string]any{"text": negative, "clip": []any{"1", 1}}),
		"4": node("EmptyLatentImage", map[string]any{"width": r.Width, "height": r.Height, "batch_size": 1}),
		"6": node("VAEDecode", map[string]any{"samples": []any{"5", 0}, "vae": []any{"1", 2}}),
		// PreviewImage keeps the picture in the temporary folder of ComfyUI,
		// not among the user's own pictures.
		"7": node("PreviewImage", map[string]any{"images": []any{"6", 0}}),
	}
	if flux {
		w["8"] = node("FluxGuidance", map[string]any{"conditioning": []any{"2", 0}, "guidance": 3.5})
		positive = []any{"8", 0}
	}
	w["5"] = node("KSampler", map[string]any{
		"model": []any{"1", 0}, "seed": r.Seed, "steps": steps, "cfg": cfg, "sampler_name": sampler, "scheduler": scheduler,
		"positive": positive, "negative": []any{"3", 0}, "latent_image": []any{"4", 0}, "denoise": 1.0,
	})
	return w
}

// Generate creates a picture and returns it as PNG. progress (nil = none)
// gets what happens, about every few seconds.
func (c Client) Generate(ctx context.Context, r Request, progress func(string)) ([]byte, error) {
	if r.Seed == 0 {
		var b [8]byte
		_, _ = rand.Read(b[:])
		r.Seed = binary.LittleEndian.Uint64(b[:]) >> 14 // ComfyUI accepts up to 2^50
	}
	note := func(text string) {
		if progress != nil {
			progress(text)
		}
	}
	ctx, cancel := context.WithTimeout(ctx, MaxWait)
	defer cancel()
	body, err := json.Marshal(map[string]any{"prompt": workflow(r), "client_id": "churchtools-slides"})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base()+"/prompt", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	var queued struct {
		ID string `json:"prompt_id"`
	}
	if err := c.do(req, &queued); err != nil {
		return nil, err
	}
	if queued.ID == "" {
		return nil, errors.New("ComfyUI hat den Auftrag nicht angenommen")
	}
	started := time.Now()
	poll := c.Poll
	if poll == 0 {
		poll = 2 * time.Second
	}
	for {
		image, done, err := c.finished(ctx, queued.ID)
		if err != nil || done {
			return image, err
		}
		note(c.status(ctx, queued.ID, time.Since(started)))
		select {
		case <-ctx.Done():
			c.cancel(queued.ID)
			return nil, fmt.Errorf("ComfyUI hat das Bild nicht in %d Minuten erzeugt", int(MaxWait.Minutes()))
		case <-time.After(poll):
		}
	}
}

// image is a picture in an answer of ComfyUI.
type image struct {
	Filename  string `json:"filename"`
	Subfolder string `json:"subfolder"`
	Type      string `json:"type"`
}

// finished checks the history: done with the picture, or an error.
func (c Client) finished(ctx context.Context, id string) ([]byte, bool, error) {
	var history map[string]struct {
		Outputs map[string]struct {
			Images []image `json:"images"`
		} `json:"outputs"`
		Status struct {
			Status    string            `json:"status_str"`
			Completed bool              `json:"completed"`
			Messages  []json.RawMessage `json:"messages"`
		} `json:"status"`
	}
	if err := c.get(ctx, "/history/"+url.PathEscape(id), &history); err != nil {
		return nil, false, err
	}
	entry, ok := history[id]
	if !ok {
		return nil, false, nil
	}
	if entry.Status.Status == "error" {
		return nil, true, fmt.Errorf("ComfyUI konnte das Bild nicht erzeugen: %s", executionError(entry.Status.Messages))
	}
	if !entry.Status.Completed {
		return nil, false, nil
	}
	for _, out := range entry.Outputs {
		for _, img := range out.Images {
			data, err := c.picture(ctx, img)
			return data, true, err
		}
	}
	return nil, true, errors.New("ComfyUI hat kein Bild geliefert")
}

// executionError finds the message of a failed run.
func executionError(messages []json.RawMessage) string {
	for _, m := range messages {
		var pair []json.RawMessage
		if json.Unmarshal(m, &pair) != nil || len(pair) != 2 {
			continue
		}
		var details struct {
			Message string `json:"exception_message"`
		}
		if json.Unmarshal(pair[1], &details) == nil && details.Message != "" {
			return iolimit.Truncate(strings.TrimSpace(details.Message), 300)
		}
	}
	return "unbekannter Fehler (siehe Fenster von ComfyUI)"
}

// status describes where the job is.
func (c Client) status(ctx context.Context, id string, waited time.Duration) string {
	clock := fmt.Sprintf("%d:%02d", int(waited.Minutes()), int(waited.Seconds())%60)
	var queue struct {
		Running [][]json.RawMessage `json:"queue_running"`
		Pending [][]json.RawMessage `json:"queue_pending"`
	}
	if c.get(ctx, "/queue", &queue) == nil {
		for i, job := range queue.Pending {
			if len(job) > 1 && string(job[1]) == `"`+id+`"` {
				return fmt.Sprintf("Bild wartet in ComfyUI auf %d andere Aufträge (%s) …", len(queue.Running)+i, clock)
			}
		}
	}
	return "Bild wird von ComfyUI erzeugt (" + clock + ") …"
}

// cancel removes the job from the queue, or stops it.
func (c Client) cancel(id string) {
	ctx, done := context.WithTimeout(context.Background(), 5*time.Second)
	defer done()
	body, _ := json.Marshal(map[string]any{"delete": []string{id}})
	if req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base()+"/queue", bytes.NewReader(body)); err == nil {
		var ignored any
		_ = c.do(req, &ignored)
	}
	if req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base()+"/interrupt", nil); err == nil {
		var ignored any
		_ = c.do(req, &ignored)
	}
}

// picture fetches a created picture.
func (c Client) picture(ctx context.Context, img image) ([]byte, error) {
	query := url.Values{"filename": {img.Filename}, "subfolder": {img.Subfolder}, "type": {img.Type}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base()+"/view?"+query.Encode(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.client().Do(req)
	if err != nil {
		return nil, fmt.Errorf("bild von ComfyUI nicht abrufbar: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("bild von ComfyUI nicht abrufbar: %s", resp.Status)
	}
	data, err := iolimit.ReadAll(resp.Body, maxPictureBytes)
	if err != nil {
		return nil, fmt.Errorf("bild von ComfyUI: %w", err)
	}
	if !bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) {
		return nil, errors.New("ComfyUI hat kein PNG-Bild geliefert")
	}
	return data, nil
}
