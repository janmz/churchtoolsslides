package agenda

import (
	"encoding/json"
	"reflect"
	"testing"
)

func item(title, note, song string) Item {
	i := Item{Type: "text", Title: title, Note: note}
	if song != "" {
		data, _ := json.Marshal(map[string]any{"type": "song", "title": title, "note": note, "song": map[string]string{"title": song, "arrangement": "Standard"}})
		if err := json.Unmarshal(data, &i); err != nil {
			panic(err)
		}
	}
	return i
}

func TestSongs(t *testing.T) {
	tests := []struct {
		name              string
		title, note, song string
		want              []Song
	}{
		{"number first", "Lied: GB 42,1-4 Schöpfer der Welt", "", "", []Song{{"42", "1-4", "Schöpfer der Welt"}}},
		{"mark behind", "Lied 42 GB, 1-3 Schöpfer der Welt", "", "", []Song{{"42", "1-3", "Schöpfer der Welt"}}},
		{"mark behind, verses without comma", "42 GB 1-3", "", "", []Song{{"42", "1-3", ""}}},
		{"name first", "Schöpfer der Welt (GB 42)", "", "", []Song{{"42", "", "Schöpfer der Welt"}}},
		{"no space", "GB42 Schöpfer", "", "", []Song{{"42", "", "Schöpfer"}}},
		{"verse list", "GB 42, 1+3+5 Schöpfer", "", "", []Song{{"42", "1, 3, 5", "Schöpfer"}}},
		{"keyword", "Schöpfer GB 42 Str. 1 und 3", "", "", []Song{{"42", "1, 3", "Schöpfer"}}},
		{"keyword range", "GB 42 Schöpfer, Strophen 1 – 3", "", "", []Song{{"42", "1-3", "Schöpfer"}}},
		{"single verse", "GB 42,2 Schöpfer", "", "", []Song{{"42", "2", "Schöpfer"}}},
		{"number in name", "GB 42 10 Gebote", "", "", []Song{{"42", "", "10 Gebote"}}},
		{"two songs", "GB 42 Schöpfer, GB 43 Sonne", "", "", []Song{{"42", "", "Schöpfer"}, {"43", "", "Sonne"}}},
		{"two songs, names first", "Schöpfer GB 42, Sonne GB 43", "", "", []Song{{"42", "", "Schöpfer"}, {"43", "", "Sonne"}}},
		{"two numbers, mark behind", "42 GB, 43 GB", "", "", []Song{{"42", "", ""}, {"43", "", ""}}},
		{"in note", "Eingangslied", "GB 42,1-4", "", []Song{{"42", "1-4", ""}}},
		{"in note with name", "Lied", "bitte zügig\nGB 42 Schöpfer, Str. 2", "", []Song{{"42", "2", "Schöpfer"}}},
		{"linked song", "Lied", "1-3", "Schöpfer der Welt GB 42", []Song{{"42", "1-3", "Schöpfer der Welt"}}},
		{"linked song, number in title", "GB 42", "Str. 1,2", "Schöpfer der Welt", []Song{{"42", "1, 2", "Schöpfer der Welt"}}},
		{"linked without number", "Rückenwind", "", "Rückenwind", []Song{{"", "", "Rückenwind"}}},
		{"free song", "Lied: Rückenwind", "Strophe 2", "", []Song{{"", "2", "Rückenwind"}}},
		{"other word", "EGB 42 Lied", "", "", []Song{{"", "", "EGB 42 Lied"}}},
		{"umlaut before mark", "Öffne GB 7 „Tür“", "", "", []Song{{"7", "", "Öffne „Tür“"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := item(tt.title, tt.note, tt.song).Songs(); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestReading(t *testing.T) {
	tests := []struct {
		title, note, want string
		exact             bool
	}{
		{"Lesung: Jesaja 60,1-3", "", "Jesaja 60,1-3", true},
		{"Lesung 1. Samuel 16, 1-13", "", "1. Samuel 16, 1-13", true},
		{"Lesung 1: Lk 2,1-14; 4,3", "", "Lk 2,1-14; 4,3", true},
		{"Schriftlesung", "Joh 3,16 (Person A)", "Joh 3,16", true},
		{"Lesung Psalm 23", "", "Psalm 23", true},
		{"Evangelium: Mt 5,3b-10", "", "Mt 5,3b-10", true},
		{"Lesung", "Person A", "", false},
	}
	for _, tt := range tests {
		if got, exact := item(tt.title, tt.note, "").Reading(); got != tt.want || exact != tt.exact {
			t.Errorf("%q/%q: got %q, %v", tt.title, tt.note, got, exact)
		}
	}
}

func TestParseHidesAndNumbers(t *testing.T) {
	// startTimes: null = hidden for the event; PHP sends [] when empty; texts
	// contain JSON escapes.
	body := []byte(`{"data":{"items":[
		{"id":1,"type":"header","title":"Beginn","startTimes":[]},
		{"id":2,"type":"text","title":"Begr\u00fc\u00dfung \"A\"","note":null,"startTimes":{"7":"2026-01-01T10:00:00Z"}},
		{"id":3,"type":"text","title":"Versteckt","startTimes":{"7":null,"8":"2026-01-01T10:00:00Z"}},
		{"id":4,"type":"song","title":"Lied","note":"a\nGB 5","song":null}
	]}}`)
	items, err := Parse(body, 7)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 || items[0].Number != 0 || items[1].Number != 1 || items[2].Number != 2 {
		t.Fatalf("items = %+v", items)
	}
	if items[1].Label() != `1. Begrüßung "A"` {
		t.Errorf("label = %q", items[1].Label())
	}
	if songs := items[2].SongbookSongs(); len(songs) != 1 || songs[0].Number != "5" {
		t.Errorf("songs = %+v", songs)
	}
}
