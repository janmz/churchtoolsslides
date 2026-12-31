package agenda

import (
	"encoding/json"
	"reflect"
	"strings"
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
		{"EB like GB", "Lied: EB 42,1-4 Schöpfer der Welt", "", "", []Song{{"42", "1-4", "Schöpfer der Welt"}}},
		{"EB behind", "Schöpfer der Welt (42 EB)", "", "", []Song{{"42", "", "Schöpfer der Welt"}}},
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
		{"number in note", "Eröffnungslied: Es ist ein Ros entsprungen", "164, 1 - 3", "", []Song{{"164", "1-3", "Es ist ein Ros entsprungen"}}},
		{"number in note, hyphen", "Lobpreis-Lied: Ein Licht geht uns auf in der Dunkelheit", "Orgel\n257, 1 - 4", "", []Song{{"257", "1-4", "Ein Licht geht uns auf in der Dunkelheit"}}},
		{"number in note, verse list", "Lied: Sonne", "42,1+3", "", []Song{{"42", "1, 3", "Sonne"}}},
		{"number in note, no verses", "Schlusslied: Sonne", "42", "", []Song{{"42", "", "Sonne"}}},
		{"verses in note", "Lied: Rückenwind", "1-3", "", []Song{{"", "1-3", "Rückenwind"}}},
		{"number in note, no song title", "Gebet", "164, 1-3", "", []Song{{"", "", "Gebet"}}},
		{"linked, number in note", "Eröffnungslied: Es ist ein Ros", "164, 1 - 3", "Es ist ein Ros entsprungen", []Song{{"164", "1-3", "Es ist ein Ros entsprungen"}}},
		{"linked, number in note, plain title", "Lied", "Orgel\n42,1+3", "Schöpfer der Welt", []Song{{"42", "1, 3", "Schöpfer der Welt"}}},
		{"linked, bare number in note", "Lied", "164", "Es ist ein Ros entsprungen", []Song{{"164", "", "Es ist ein Ros entsprungen"}}},
		{"linked, verse list in note", "Lied", "1, 3", "Schöpfer der Welt", []Song{{"", "1, 3", "Schöpfer der Welt"}}},
		{"linked, single verse in note", "Lied", "2", "Schöpfer der Welt", []Song{{"", "2", "Schöpfer der Welt"}}},
		{"linked, verses in note", "Lied", "1-3", "Schöpfer der Welt", []Song{{"", "1-3", "Schöpfer der Welt"}}},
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

func TestWithoutNumbering(t *testing.T) {
	tests := map[string]string{
		"3. Eingangslied GB 42,1-3": "Eingangslied GB 42,1-3",
		"12.  Predigt":              "Predigt",
		"1. Korinther 13":           "1. Korinther 13",
		"2. Kor 5,17":               "2. Kor 5,17",
		"7. Johannes 3,16":          "Johannes 3,16",
		"3.Lied":                    "3.Lied",
		"Lesung: 1. Joh 4":          "Lesung: 1. Joh 4",
		"2026. Jahreslosung":        "2026. Jahreslosung",
	}
	for in, want := range tests {
		if got := withoutNumbering(in); got != want {
			t.Errorf("withoutNumbering(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseRemovesNumbering(t *testing.T) {
	body := []byte(`{"data":{"items":[{"id":1,"type":"normal","title":"3. Eingangslied GB 42,1-3","note":"Orgel\n  leise"}]}}`)
	items, err := Parse(body, 7)
	if err != nil {
		t.Fatal(err)
	}
	item := items[0]
	if item.Title != "Eingangslied GB 42,1-3" || item.Original != "3. Eingangslied GB 42,1-3" {
		t.Fatalf("title = %q, original = %q", item.Title, item.Original)
	}
	if songs := item.SongbookSongs(); len(songs) != 1 || songs[0].Number != "42" || songs[0].Verses != "1-3" {
		t.Errorf("songs = %+v", songs)
	}
	if got, want := item.Exact(), "3. Eingangslied GB 42,1-3 · Bemerkung: Orgel leise"; got != want {
		t.Errorf("Exact = %q, want %q", got, want)
	}
}

func TestSpecialSong(t *testing.T) {
	for _, tt := range []struct {
		item Item
		want string
	}{
		{Item{Title: "Lied: - instrumental -"}, "instrumental"},
		{Item{Title: "Lied: – Klavier –", Note: "Person A"}, "Klavier|Person A"},
		{Item{Title: "Musik - Orgel"}, "Orgel"},
		{Item{Title: "Lied: Musikstück", Note: "Chor\n\nBand"}, "Chor|Band"},
		{Item{Title: "Lied: Musikstück"}, "Musikstück"},
		{item("Lied:", "", "Rückenwind GB 3"), "Rückenwind"},
		{Item{Title: "Eingangs-Lied:"}, ""},
	} {
		if got := strings.Join(tt.item.SpecialSong(), "|"); got != tt.want {
			t.Errorf("%q / %q: %q, want %q", tt.item.Title, tt.item.Note, got, tt.want)
		}
	}
}

func TestCollectionSong(t *testing.T) {
	for _, tt := range []struct {
		item       Item
		collection bool
		want       string // songs: number/verses/name
	}{
		{Item{Type: "text", Title: "Lied: Großer Gott GB 331", Note: "Kollekte"}, true, "331//Großer Gott"},
		{Item{Type: "text", Title: "Kollektenlied: Großer Gott", Note: "331, 1-3"}, true, "331/1-3/Großer Gott"},
		{Item{Type: "text", Title: "Lied zur Kollekte: Großer Gott", Note: "331, 1-3"}, true, "331/1-3/Großer Gott"},
		{Item{Type: "text", Title: "Großer Gott GB 331,1-3 (Kollekte)"}, true, "331/1-3/Großer Gott"},
		{Item{Type: "text", Title: "Kollektenlied GB 331"}, true, "331//"},
		{Item{Type: "text", Title: "Kollektelied: Rückenwind", Note: "zur Kollekte\nStrophe 2"}, true, "/2/Rückenwind"},
		{Item{Type: "text", Title: "Großer Gott GB 331 (Gemeinde)"}, false, ""},
		{Item{Type: "text", Title: "Kollekte", Note: "Kollekte für die Diakonie"}, false, ""},
		{Item{Type: "text", Title: "Lied: Kollekte im Herzen"}, false, ""},
	} {
		if got := tt.item.IsCollectionSong(); got != tt.collection {
			t.Errorf("%q / %q: IsCollectionSong = %v", tt.item.Title, tt.item.Note, got)
			continue
		}
		if !tt.collection {
			continue
		}
		var songs []string
		for _, s := range tt.item.CollectionSongs() {
			songs = append(songs, s.Number+"/"+s.Verses+"/"+s.Name)
		}
		if got := strings.Join(songs, "|"); got != tt.want {
			t.Errorf("%q / %q: %q, want %q", tt.item.Title, tt.item.Note, got, tt.want)
		}
	}
}

func TestIsSong(t *testing.T) {
	for title, want := range map[string]bool{
		"Eröffnungslied: Es ist ein Ros entsprungen": true,
		"Lobpreis-Lied: Ein Licht":                   true,
		"Lied: Rückenwind":                           true,
		"Eingangslied GB 42":                         true,
		"Eröffnungslied":                             false,
		"Begrüßung: Liedblatt":                       false,
		"Lesung: Jes 60":                             false,
		"Lied zur Kollekte: Großer Gott":             true,
		"Liedblatt: Großer Gott":                     false,
	} {
		if got := (Item{Type: "text", Title: title}).IsSong(); got != want {
			t.Errorf("IsSong(%q) = %v", title, got)
		}
	}
}

func TestPassage(t *testing.T) {
	for _, c := range []struct {
		title, note, want string
		ok                bool
	}{
		{"Predigt zur Jahreslosung Jeremia 41,10", "", "Jeremia 41, 10", true},
		{"Predigt", "Text: 1. Kor 13,4-7", "1. Korinther 13, 4-7", true},
		{"Predigt", "Losung 2027 zu 41,10", "", false},
		{"Predigt zu Psalm 23", "", "", false}, // whole chapters are not enough
	} {
		got, ok := item(c.title, c.note, "").Passage()
		if got != c.want || ok != c.ok {
			t.Errorf("Passage(%q, %q) = %q, %v; want %q, %v", c.title, c.note, got, ok, c.want, c.ok)
		}
	}
}
