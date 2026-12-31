package bible

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Translations whose texts the preview links to. The texts are pasted by the
// user: bibleserver.com has no interface for them and its licences cover only
// its own pages.
const (
	German  = "HFA" // Hoffnung für alle
	English = "NIV" // New International Version
)

// Names of the translations, shown below their texts.
const (
	GermanName  = "Hoffnung für alle"
	EnglishName = "New International Version"
)

// Link opens a reference on bibleserver.com in a translation.
func Link(translation, reference string) string {
	compact := strings.Map(func(r rune) rune {
		switch r {
		case ' ', '.':
			return -1
		case '+':
			return '.'
		}
		return r
	}, reference)
	// The comma separates chapter and verse; it may stay in a path.
	return "https://www.bibleserver.com/" + translation + "/" + strings.ReplaceAll(url.PathEscape(compact), "%2C", ",")
}

// Verse is one verse of a pasted passage.
type Verse struct {
	Number int // 0 = the text has no verse numbers
	Text   string
}

// verseMark is a verse number in front of a word: "10 Fürchte", "11„Wer".
var verseMark = regexp.MustCompile(`(?:^|\s)(\d{1,3})\s*[\p{L}„“"‚'»«(\[]`)

// Verses splits a pasted passage at its verse numbers. A number counts only
// when the text begins with one and it continues the counting (or begins a
// new chapter with 1), so that numbers inside the text stay. Line breaks
// become spaces.
func Verses(text string) []Verse {
	text = strings.Join(strings.Fields(text), " ")
	if text == "" {
		return nil
	}
	var verses []Verse
	start, number := 0, 0
	for _, m := range verseMark.FindAllStringSubmatchIndex(text, -1) {
		n, _ := strconv.Atoi(text[m[2]:m[3]])
		switch {
		case verses == nil && number == 0 && m[2] == 0:
		case number > 0 && (n == number+1 || n == 1 && number > 1):
		default:
			continue
		}
		if number > 0 {
			verses = append(verses, Verse{number, strings.TrimSpace(text[start:m[0]])})
		}
		number, start = n, m[3]
	}
	if number == 0 {
		return []Verse{{0, text}}
	}
	return append(verses, Verse{number, strings.TrimSpace(text[start:])})
}

// Length counts the characters of a text.
func Length(text string) int { return utf8.RuneCountInString(text) }

// Split divides a text into n parts of about equal length, at the end of a
// sentence when there is one near, otherwise between words.
func Split(text string, n int) []string {
	text = strings.TrimSpace(text)
	var parts []string
	for ; n > 1 && text != ""; n-- {
		target := len(text) / n
		cut := bestCut(text, target)
		if cut <= 0 || cut >= len(text) {
			break
		}
		parts = append(parts, strings.TrimSpace(text[:cut]))
		text = strings.TrimSpace(text[cut:])
	}
	if text != "" {
		parts = append(parts, text)
	}
	return parts
}

// bestCut finds the position after a space near target: after a sentence if
// one ends within half of the target, otherwise the nearest space.
func bestCut(text string, target int) int {
	best, sentence := -1, -1
	for i := 1; i < len(text); i++ {
		if text[i] != ' ' {
			continue
		}
		if best < 0 || abs(i-target) < abs(best-target) {
			best = i
		}
		if strings.ContainsRune(".!?;:", rune(text[i-1])) && abs(i-target) <= target/2 &&
			(sentence < 0 || abs(i-target) < abs(sentence-target)) {
			sentence = i
		}
	}
	if sentence > 0 {
		return sentence + 1
	}
	return best + 1
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
