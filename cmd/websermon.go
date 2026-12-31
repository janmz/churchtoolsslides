package cmd

import (
	"context"
	"encoding/base64"
	"errors"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/janmz/churchtools-utilities/ctconfig"
	"github.com/janmz/churchtools-utilities/iolimit"
	"github.com/janmz/churchtools-utilities/textnorm"

	"github.com/janmz/churchtools-slides/internal/bible"
	"github.com/janmz/churchtools-slides/internal/comfy"
	"github.com/janmz/churchtools-slides/internal/config"
	"github.com/janmz/churchtools-slides/internal/deck"
	"github.com/janmz/churchtools-slides/internal/webui"
)

// sermonInput is the choice of the page for the sermon slides.
type sermonInput struct {
	Modes   []string `json:"modes"` // one after another; none = fixed text
	German  string   `json:"german"`
	English string   `json:"english"`
}

// sermonOutput describes the sermon of the service for the page.
type sermonOutput struct {
	Title   string   `json:"title"`    // title of the position
	Passage string   `json:"passage"`  // "" = no Bible passage recognised
	Modes   []string `json:"modes"`    // all modes, in order
	Chosen  []string `json:"selected"` // the chosen ones
	German  string   `json:"german"`
	English string   `json:"english"`
	// Links open the passage on bibleserver.com, to copy the texts.
	GermanLink    string `json:"germanLink"`
	EnglishLink   string `json:"englishLink"`
	GermanName    string `json:"germanName"`
	EnglishName   string `json:"englishName"`
	Picture       string `json:"picture"`    // version of the stored picture, "" = none
	ComfyError    string `json:"comfyError"` // "" = ComfyUI answers
	PromptPreview string `json:"prompt"`     // the prompt for the picture
}

// comfyURL is the ComfyUI of this computer.
func comfyURL(cfg config.Config) string {
	if cfg.ComfyURL != "" {
		return cfg.ComfyURL
	}
	return comfy.DefaultURL
}

// comfyCheck is how long the preview waits for an answer of ComfyUI.
const comfyCheck = 1500 * time.Millisecond

// sermonOutput describes the sermon position of a planned job; nil = none.
func (s *session) sermonOutput(j *job) *sermonOutput {
	if j.sermon == nil {
		return nil
	}
	out := &sermonOutput{
		Title: textnorm.Printable(j.sermon.Title), Modes: deck.SermonModes, Chosen: j.choice.Modes,
		German: j.choice.German, English: j.choice.English, GermanName: bible.German, EnglishName: bible.English,
	}
	passage, ok := j.sermon.Passage()
	if !ok {
		return out
	}
	out.Passage = passage
	out.GermanLink, out.EnglishLink = bible.Link(bible.German, passage), bible.Link(bible.English, passage)
	out.Picture = pictureVersion(s.campus.SermonPicture(j.start))
	_, prompt := s.campus.Settings.ImageSettings()
	out.PromptPreview = textnorm.Printable(sermonPrompt(prompt, passage, j.sermon.Title, j.choice.German))
	ctx, cancel := context.WithTimeout(context.Background(), comfyCheck)
	defer cancel()
	if err := (comfy.Client{URL: comfyURL(s.cfg)}).Available(ctx); err != nil {
		out.ComfyError = "ComfyUI antwortet unter " + comfyURL(s.cfg) + " nicht. Bitte ComfyUI starten oder die Adresse in den Einstellungen prüfen."
	}
	return out
}

// pictureVersion changes when the picture changes, "" = none.
func pictureVersion(path string) string {
	if path == "" {
		return ""
	}
	info, err := os.Stat(path)
	if err != nil {
		return ""
	}
	return strconv.FormatInt(info.ModTime().UnixMilli(), 36)
}

// maxPromptText limits the Bible text in a prompt.
const maxPromptText = 1500

// sermonPrompt fills the placeholders of the prompt.
func sermonPrompt(prompt, passage, title, text string) string {
	return strings.NewReplacer(
		"<bibelstelle>", passage,
		"<titel>", strings.TrimSpace(title),
		"<bibeltext>", iolimit.Truncate(strings.Join(strings.Fields(text), " "), maxPromptText),
	).Replace(prompt)
}

// pictureHeight is the height of a created picture in pixels; the width
// follows the format of the slides.
const pictureHeight = 768

// pictureSize fits the picture to the slides, in multiples of 8 pixels.
func pictureSize(cx, cy int64) (width, height int) {
	if cx <= 0 || cy <= 0 {
		return 1360, pictureHeight
	}
	return int(math.Round(float64(pictureHeight)*float64(cx)/float64(cy)/8)) * 8, pictureHeight
}

type paintOutput struct {
	Picture string `json:"picture"`
}

// paintStream creates the picture of the sermon. The lock of the actions is
// held only while planning and saving: ComfyUI may take minutes, the page
// stays usable meanwhile.
func (w *webApp) paintStream(body []byte, progress func(string)) (any, error) {
	in, err := webui.Decode[jobInput](body)
	if err != nil {
		return nil, err
	}
	w.mu.Lock()
	if w.painting {
		w.mu.Unlock()
		return nil, errors.New("es wird schon ein Bild erzeugt – bitte warten")
	}
	s, j, _, err := w.plan(in, nil, w.cacheFor(in.EventID, in.Reload), progress)
	if err == nil && j.sermon == nil {
		err = errors.New("für diesen Gottesdienst gilt keine Regel mit dem Inhalt „Predigt“")
	}
	var passage string
	if err == nil {
		var ok bool
		if passage, ok = j.sermon.Passage(); !ok {
			err = errors.New("im Titel und in der Bemerkung der Predigt steht keine vollständige Bibelstelle")
		}
	}
	if err != nil {
		w.mu.Unlock()
		return nil, err
	}
	w.painting = true
	model, prompt := s.campus.Settings.ImageSettings()
	width, height := pictureSize(j.template.Size())
	request := comfy.Request{Model: model, Prompt: sermonPrompt(prompt, passage, j.sermon.Title, j.choice.German), Width: width, Height: height}
	client := comfy.Client{URL: comfyURL(s.cfg)}
	w.mu.Unlock()

	progress("Bild wird bei ComfyUI in Auftrag gegeben (Modell " + model + ") …")
	picture, err := client.Generate(context.Background(), request, progress)

	w.mu.Lock()
	defer w.mu.Unlock()
	w.painting = false
	if err != nil {
		return nil, err
	}
	progress("Bild wird gespeichert …")
	path, err := s.campus.SaveSermonPicture(j.start, picture)
	if err != nil {
		return nil, err
	}
	return &paintOutput{Picture: pictureVersion(path)}, nil
}

type pictureOutput struct {
	Data string `json:"data"` // data: URL of the picture, "" = none
}

// sermonPicture returns the stored picture of the service, to show it.
func (w *webApp) sermonPicture(in jobInput) (*pictureOutput, error) {
	s, err := w.existing(in.CampusID)
	if err != nil {
		return nil, err
	}
	start, err := s.serviceStart(in.From, in.EventID)
	if err != nil {
		return nil, err
	}
	if s.campus.SermonPicture(start) == "" {
		return &pictureOutput{}, nil
	}
	data, err := s.campus.ReadSermonPicture(start)
	if err != nil {
		return nil, err
	}
	return &pictureOutput{Data: "data:image/png;base64," + base64.StdEncoding.EncodeToString(data)}, nil
}

// serviceStart finds the start of a service in the list from a day on.
func (s *session) serviceStart(from string, eventID int) (time.Time, error) {
	services, err := s.servicesFrom(from)
	if err != nil {
		return time.Time{}, err
	}
	for _, e := range services {
		if e.ID == eventID {
			return e.StartDate.In(s.loc), nil
		}
	}
	return time.Time{}, errors.New("der Gottesdienst ist nicht mehr in der Liste – bitte neu laden")
}

type modelsOutput struct {
	Models []string `json:"models"`
	Error  string   `json:"error"`
}

// comfyModels lists the models of ComfyUI on this computer for the settings.
func (w *webApp) comfyModels(in campusInput) (*modelsOutput, error) {
	a, err := w.open()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	models, err := (comfy.Client{URL: comfyURL(a.cfg)}).Models(ctx)
	if err != nil {
		return &modelsOutput{Models: []string{}, Error: webui.PrintableLines(err.Error())}, nil
	}
	return &modelsOutput{Models: printable(models)}, nil
}

type imageInput struct {
	CampusID int    `json:"campusId"`
	ComfyURL string `json:"comfyUrl"`
	Model    string `json:"model"`
	Prompt   string `json:"prompt"`
}

// setImage stores the ComfyUI of this computer (personal) and model and
// prompt of the campus.
func (w *webApp) setImage(in imageInput) (*done, error) {
	s, err := w.existing(in.CampusID)
	if err != nil {
		return nil, err
	}
	address := strings.TrimRight(strings.TrimSpace(in.ComfyURL), "/")
	if address == comfy.DefaultURL {
		address = ""
	}
	if address != "" {
		if err := comfy.ValidURL(address); err != nil {
			return nil, err
		}
	}
	if address != s.cfg.ComfyURL {
		if err := ctconfig.SetJSONKey(configPath, config.KeyComfyURL, address); err != nil {
			return nil, err
		}
		s.cfg.ComfyURL = address
	}
	return &done{}, s.campus.SetImage(in.Model, in.Prompt)
}
