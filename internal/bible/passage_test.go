package bible

import (
	"reflect"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	for _, c := range []struct {
		in, want string
		ok       bool
	}{
		{"Jer 41,10", "Jeremia 41, 10", true},
		{"1. Kor 13, 4-7", "1. Korinther 13, 4-7", true},
		{"Jahreslosung 41,10", "Jahreslosung 41,10", false},
		{"", "", false},
	} {
		got, ok := Parse(c.in)
		if got != c.want || ok != c.ok {
			t.Errorf("Parse(%q) = %q, %v; want %q, %v", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestLink(t *testing.T) {
	for _, c := range []struct{ translation, ref, want string }{
		{German, "Jeremia 41, 10", "https://www.bibleserver.com/HFA/Jeremia41,10"},
		{English, "1. Korinther 13, 4-7+13", "https://www.bibleserver.com/NIV/1Korinther13,4-7.13"},
		{German, "Römer 8, 28", "https://www.bibleserver.com/HFA/R%C3%B6mer8,28"},
	} {
		if got := Link(c.translation, c.ref); got != c.want {
			t.Errorf("Link(%q) = %q, want %q", c.ref, got, c.want)
		}
	}
}

func TestVerses(t *testing.T) {
	got := Verses("9 Erster Vers mit 12 Steinen.\n10„Zweiter Vers.“ 11 Dritter\nVers. 1 Neues Kapitel.")
	want := []Verse{{9, "Erster Vers mit 12 Steinen."}, {10, "„Zweiter Vers.“"}, {11, "Dritter Vers."}, {1, "Neues Kapitel."}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q", got)
	}
	if got := Verses("Text ohne 3 Versnummern."); !reflect.DeepEqual(got, []Verse{{0, "Text ohne 3 Versnummern."}}) {
		t.Errorf("without numbers: %q", got)
	}
	if got := Verses(" \n "); got != nil {
		t.Errorf("empty: %q", got)
	}
}

func TestSplit(t *testing.T) {
	text := "Erster Satz ist hier. Zweiter Satz folgt gleich danach. Dritter Satz am Ende."
	parts := Split(text, 2)
	if len(parts) != 2 || !strings.HasSuffix(parts[0], ".") || strings.Join(parts, " ") != text {
		t.Errorf("split at a sentence: %q", parts)
	}
	words := strings.Repeat("Wort ", 40)
	parts = Split(words, 3)
	if len(parts) != 3 || strings.Join(parts, " ") != strings.TrimSpace(words) {
		t.Errorf("split between words: %q", parts)
	}
	if parts := Split("Einwort", 3); !reflect.DeepEqual(parts, []string{"Einwort"}) {
		t.Errorf("one word: %q", parts)
	}
}
