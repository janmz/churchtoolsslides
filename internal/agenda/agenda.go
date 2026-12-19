// Package agenda reads the running plan (Ablauf) of a ChurchTools event and
// extracts song numbers, verses and Bible references from its free texts.
package agenda

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/janmz/churchtools-utilities/ctapi"
)

// Item types of ChurchTools.
const (
	TypeHeader = "header"
	TypeSong   = "song"
)

// Item is one position of the running plan.
type Item struct {
	ID    int    `json:"id"`
	Type  string `json:"type"`
	Title string `json:"title"`
	Note  string `json:"note"`
	Song  *struct {
		Title       string `json:"title"`
		Arrangement string `json:"arrangement"`
	} `json:"song"`
	// StartTimes maps event ID → start; null marks an item hidden for that
	// event. PHP sends [] instead of {} when empty, hence the raw value.
	StartTimes json.RawMessage `json:"startTimes"`

	// Number is the position among the visible items without headers
	// (1 = first), 0 for headers.
	Number int `json:"-"`
}

// IsHeader reports whether the item is only a section heading.
func (i Item) IsHeader() bool { return i.Type == TypeHeader }

// Label names the item in messages.
func (i Item) Label() string {
	title := strings.TrimSpace(i.Title)
	if title == "" && i.Song != nil {
		title = i.Song.Title
	}
	if title == "" {
		title = "(ohne Titel)"
	}
	if i.Number > 0 {
		return fmt.Sprintf("%d. %s", i.Number, title)
	}
	return title
}

func (i Item) hiddenFor(eventID int) bool {
	var times map[string]*string
	if json.Unmarshal(i.StartTimes, &times) != nil {
		return false
	}
	start, ok := times[strconv.Itoa(eventID)]
	return ok && start == nil
}

// Load reads the visible items of an event's running plan.
func Load(client *ctapi.Client, eventID int) ([]Item, error) {
	status, body, err := client.CallAPI(http.MethodGet, fmt.Sprintf("/events/%d/agenda", eventID), nil, nil)
	if err != nil {
		return nil, err
	}
	switch status {
	case http.StatusOK:
		return Parse(body, eventID)
	case http.StatusNotFound:
		return nil, fmt.Errorf("zu diesem Gottesdienst gibt es in ChurchTools noch keinen Ablauf")
	case http.StatusForbidden:
		return nil, fmt.Errorf("keine Berechtigung, den Ablauf dieses Gottesdienstes zu lesen")
	default:
		return nil, ctapi.NewAPIError(status, "Ablauf nicht lesbar", body)
	}
}

// Parse decodes the API response and drops items hidden for the event.
func Parse(body []byte, eventID int) ([]Item, error) {
	var envelope struct {
		Data struct {
			Items []Item `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, fmt.Errorf("ablauf nicht lesbar: %w", err)
	}
	items := make([]Item, 0, len(envelope.Data.Items))
	number := 0
	for _, item := range envelope.Data.Items {
		if item.hiddenFor(eventID) {
			continue
		}
		if !item.IsHeader() {
			number++
			item.Number = number
		}
		items = append(items, item)
	}
	return items, nil
}
