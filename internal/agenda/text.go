package agenda

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/janmz/churchtools-slides/internal/bible"
)

// Song is a song of the running plan.
type Song struct {
	Number string // song book number, "" when not from the song book
	Verses string // normalised, e.g. "1-3" or "1, 3, 5"; "" = not given
	Name   string
}

// InSongbook reports whether the song has a song book number.
func (s Song) InSongbook() bool { return s.Number != "" }

// SingleVerse reports whether exactly one verse is given.
func (s Song) SingleVerse() bool { return s.Verses != "" && !strings.ContainsAny(s.Verses, "-,") }

const verseList = `\d{1,2}[a-z]?(?:\s*(?:-|–|\+|,|&|und\b|u\.)\s*\d{1,2}[a-z]?)*`

var (
	songbookMark  = regexp.MustCompile(`(?i)GB|EB|Gesangbuch`)
	numberBefore  = regexp.MustCompile(`(?i)(\d{1,4}[a-z]?)\s*[-.]?\s*\(?$`)
	numberAfter   = regexp.MustCompile(`(?i)^\s*(?:Nr\.?|Nummer)?\s*[-:.]?\s*(\d{1,4}[a-z]?)`)
	closingMark   = regexp.MustCompile(`^\s*\)`)
	versesAfter   = regexp.MustCompile(`(?i)^\s*[,:/]?\s*\(?\s*(` + verseList + `)\s*\)?`)
	versesKeyword = regexp.MustCompile(`(?i)(?:^|[^\p{L}])\(?(?:Strophen?|Str\.?|Verse?|Vv?\.)\s*:?\s*(` + verseList + `)\s*\)?`)
	versesOnly    = regexp.MustCompile(`(?i)^\s*(` + verseList + `)\s*$`)
	verseSplit    = regexp.MustCompile(`(?i)\s*(?:\+|,|&|und\b|u\.)\s*`)
	verseRange    = regexp.MustCompile(`\s*[-–]\s*`)
	// "Lied:", "Eingangslied -", "Lied 2:" or the bare word in front of a name.
	songLabel = regexp.MustCompile(`(?i)^\s*(?:[\p{L}-]*lied(?:er)?(?:\s+\d+)?\s*(?:[:–-]|$)|lied(?:er)?\s)`)
	// songTitle marks a song by its title: "Eröffnungslied: Name",
	// "Lobpreis-Lied: Name", "Lied zur Kollekte: Name".
	songTitle = regexp.MustCompile(`(?i)^[^:]*lied(?:\s[^:]*)?:\s*\S`)
	// noteNumber is a note with only a song book number and verses, e.g.
	// "164, 1 - 3".
	noteNumber = regexp.MustCompile(`^\s*(\d{1,4})\s*(?:,\s*(` + verseList + `)?)?\s*$`)
	// The text in front of a number is only a label ("Eingangslied GB 42").
	songLabelOnly = regexp.MustCompile(`(?i)^\s*[\p{L}-]*lied(?:er)?(?:\s+\d+)?\s*[:–-]?\s*\(?$`)
)

// songRef is a song book reference found in a text.
type songRef struct {
	number, verses string
	start, end     int
}

func isWordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

// runeBefore and runeAt return the characters around byte position i.
func runeBefore(text string, i int) rune {
	r, _ := utf8.DecodeLastRuneInString(text[:i])
	return r
}

func runeAt(text string, i int) rune {
	r, _ := utf8.DecodeRuneInString(text[i:])
	return r
}

// findRefs finds "GB 42" ("EB" is the same), "42 GB", "GB 42,1-4", "42 GB 1-3" …
func findRefs(text string) []songRef {
	var refs []songRef
	consumed := 0
	for _, mark := range songbookMark.FindAllStringIndex(text, -1) {
		start, end := mark[0], mark[1]
		if start < consumed || unicode.IsLetter(runeBefore(text, start)) || unicode.IsLetter(runeAt(text, end)) {
			continue
		}
		before := numberBefore.FindStringSubmatchIndex(text[consumed:start])
		if before != nil && isWordRune(runeBefore(text[consumed:start], before[2])) {
			before = nil // digits are the tail of a word or longer number
		}
		after := numberAfter.FindStringSubmatchIndex(text[end:])
		if after != nil && isWordRune(runeAt(text, end+after[1])) {
			after = nil
		}
		if before != nil && after != nil {
			// "42 GB 1-3": the list behind the mark are verses.
			if v := versesAfter.FindStringSubmatch(text[end:]); v != nil && strings.ContainsAny(v[1], "-–") {
				after = nil
			} else {
				before = nil
			}
		}
		ref := songRef{start: start, end: end}
		switch {
		case after != nil:
			ref.number = text[end+after[2] : end+after[3]]
			ref.end = end + after[1]
		case before != nil:
			ref.number = text[consumed+before[2] : consumed+before[3]]
			ref.start = consumed + before[2]
		default:
			continue
		}
		if m := closingMark.FindStringIndex(text[ref.end:]); m != nil {
			ref.end += m[1]
		}
		if verses, length := leadingVerses(text[ref.end:]); length > 0 {
			ref.verses = verses
			ref.end += length
		}
		refs = append(refs, ref)
		consumed = ref.end
	}
	return refs
}

// leadingVerses reads a verse list at the start of rest, e.g. ",1-4 Name". A
// single number needs a separator, otherwise it belongs to the name
// ("GB 42 10 Gebote").
func leadingVerses(rest string) (verses string, length int) {
	v := versesAfter.FindStringSubmatchIndex(rest)
	if v == nil || isWordRune(runeAt(rest, v[3])) || songFollows(rest[v[1]:]) {
		return "", 0
	}
	verses = normalizeVerses(rest[v[2]:v[3]])
	if strings.TrimSpace(rest[:v[2]]) == "" && !strings.ContainsAny(verses, "-,") {
		return "", 0
	}
	return verses, v[1]
}

// songFollows reports whether the number just read belongs to the next mark
// ("GB 42, 43 GB").
func songFollows(rest string) bool {
	rest = strings.TrimLeft(rest, " (")
	m := songbookMark.FindStringIndex(rest)
	return m != nil && m[0] == 0
}

func normalizeVerses(list string) string {
	parts := verseSplit.Split(list, -1)
	for i, p := range parts {
		parts[i] = verseRange.ReplaceAllString(strings.TrimSpace(p), "-")
	}
	return strings.Join(parts, ", ")
}

// cleanName removes labels, verse lists and separators around a song name.
func cleanName(text string) string {
	text = versesKeyword.ReplaceAllString(text, " ")
	text = songLabel.ReplaceAllString(text, "")
	text = strings.Join(strings.Fields(text), " ")
	for _, quotes := range [][2]string{{"„", "“"}, {`"`, `"`}, {"»", "«"}} {
		if strings.HasPrefix(text, quotes[0]) && strings.HasSuffix(text, quotes[1]) && len(text) > len(quotes[0])+len(quotes[1]) {
			text = text[len(quotes[0]) : len(text)-len(quotes[1])]
		}
	}
	return strings.TrimSpace(strings.Trim(text, " \t:,;-–/|()"))
}

// refsWithoutLabel finds the song numbers and cuts off a label in front.
func refsWithoutLabel(text string) (string, []songRef) {
	refs := findRefs(text)
	if len(refs) > 0 && songLabelOnly.MatchString(text[:refs[0].start]) {
		text = text[refs[0].start:]
		refs = findRefs(text)
	}
	return text, refs
}

// songsIn extracts all song book songs of one line.
func songsIn(line string) []Song {
	line, refs := refsWithoutLabel(line)
	songs := make([]Song, 0, len(refs))
	// Names stand in front of the numbers when there is text before the first
	// one ("Großer Gott GB 42"), otherwise behind them.
	nameBefore := len(refs) > 0 && cleanName(line[:refs[0].start]) != ""
	for i, ref := range refs {
		from, to := ref.end, len(line)
		if i+1 < len(refs) {
			to = refs[i+1].start
		}
		if nameBefore {
			from, to = 0, ref.start
			if i > 0 {
				from = refs[i-1].end
			}
		}
		name := line[from:to]
		if len(refs) == 1 {
			name = line[:ref.start] + " " + line[ref.end:]
		}
		song := Song{Number: ref.number, Verses: ref.verses, Name: cleanName(name)}
		if song.Verses == "" && len(refs) == 1 {
			song.Verses = keywordVerses(line)
		}
		songs = append(songs, song)
	}
	return songs
}

func keywordVerses(text string) string {
	if m := versesKeyword.FindStringSubmatch(text); m != nil {
		return normalizeVerses(m[1])
	}
	return ""
}

// IsSong reports whether the item is a song: a song item, a title with a song
// book number or a title like "Eröffnungslied: Name".
func (i Item) IsSong() bool {
	return i.Type == TypeSong || HasSongNumber(i.Title) || songTitle.MatchString(i.Title)
}

// HasSongNumber reports whether a text names a song book number.
func HasSongNumber(text string) bool { return len(findRefs(text)) > 0 }

// SongbookSongs returns the song book songs of an item. The number may be in
// the title, in the linked song (name or arrangement) or in the note.
func (i Item) SongbookSongs() []Song {
	sources := []string{i.Title}
	if i.Song != nil {
		sources = append(sources, i.Song.Title, i.Song.Arrangement)
	}
	sources = append(sources, strings.Split(i.Note, "\n")...)
	for _, source := range sources {
		songs := songsIn(source)
		if len(songs) == 0 {
			continue
		}
		if len(songs) == 1 {
			i.complete(&songs[0])
		}
		return songs
	}
	// "Eröffnungslied: Name" or a linked song with the note "164, 1 - 3": the
	// bare number is from the song book. With a linked song only when it
	// cannot be a verse (see numberNotVerse).
	if i.Song != nil || songTitle.MatchString(i.Title) {
		lines := strings.Split(i.Note, "\n")
		for n, line := range lines {
			if m := noteNumber.FindStringSubmatch(line); m != nil && (i.Song == nil || numberNotVerse(m[1], m[2])) {
				song := Song{Number: m[1], Verses: normalizeVerses(m[2])}
				// The number is no verse: complete from the other lines.
				rest := i
				rest.Note = strings.Join(append(lines[:n:n], lines[n+1:]...), "\n")
				rest.complete(&song)
				return []Song{song}
			}
		}
	}
	return nil
}

var (
	// collectionMark: "Kollekte", "Kollektenlied", "zur Kollekte" ...
	collectionMark = regexp.MustCompile(`(?i)kollekte`)
	// trailingBrackets is the text in brackets at the end of a title.
	trailingBrackets = regexp.MustCompile(`\s*\(([^()]*)\)\s*$`)
)

// collectionLabel returns the part of the title in front of the colon when it
// names the collection ("Lied zur Kollekte: Name"); without a colon a first
// word like "Kollektenlied".
func (i Item) collectionLabel() (label string, ok bool) {
	title := strings.TrimSpace(i.Title)
	if before, _, found := strings.Cut(title, ":"); found {
		return before, collectionMark.MatchString(before)
	}
	if first, _, _ := strings.Cut(title, " "); collectionMark.MatchString(first) {
		return first, true
	}
	return "", false
}

// IsCollectionSong reports whether a song is sung during the collection:
// "Kollekte" in the note, in front of the colon of the title or in brackets at
// its end ("Großer Gott GB 331 (Kollekte)").
func (i Item) IsCollectionSong() bool {
	if !i.IsSong() {
		return false
	}
	if _, ok := i.collectionLabel(); ok || collectionMark.MatchString(i.Note) {
		return true
	}
	m := trailingBrackets.FindStringSubmatch(i.Title)
	return m != nil && collectionMark.MatchString(m[1])
}

// CollectionSongs returns the songs of a collection song without the marks of
// the collection in name and verses.
func (i Item) CollectionSongs() []Song {
	clean := i
	if m := trailingBrackets.FindStringSubmatchIndex(clean.Title); m != nil && collectionMark.MatchString(clean.Title[m[2]:m[3]]) {
		clean.Title = clean.Title[:m[0]]
	}
	if label, ok := clean.collectionLabel(); ok {
		// Keep a label, so that "Lied: Name" with the note "164" still works.
		clean.Title = "Lied" + strings.TrimPrefix(strings.TrimSpace(clean.Title), label)
		if !strings.Contains(clean.Title, ":") {
			clean.Title = "Lied:" + strings.TrimPrefix(clean.Title, "Lied")
		}
	}
	var note []string
	for _, line := range strings.Split(clean.Note, "\n") {
		if !collectionMark.MatchString(line) {
			note = append(note, line)
		}
	}
	clean.Note = strings.Join(note, "\n")
	return clean.Songs()
}

// betweenDashes finds the text between " - " and " - " (or the end):
// "Lied: - instrumental -" → "instrumental".
var betweenDashes = regexp.MustCompile(`(?:^|\s)[-–]\s+(.+?)\s*(?:\s[-–](?:\s|$)|[-–]$|$)`)

// SpecialSong returns the name lines of a song without number: the text
// between " - " in the title and/or the lines of the note. Without both, the
// title without its label or the linked song.
func (i Item) SpecialSong() []string {
	var lines []string
	if m := betweenDashes.FindStringSubmatch(i.Title); m != nil {
		if name := strings.TrimSpace(m[1]); name != "" {
			lines = append(lines, name)
		}
	}
	for _, line := range strings.Split(i.Note, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	if len(lines) > 0 {
		return lines
	}
	name := nameWithoutRefs(i.Title)
	if name == "" && i.Song != nil {
		name = nameWithoutRefs(i.Song.Title)
	}
	if name == "" {
		return nil
	}
	return []string{name}
}

// maxVerses: a bare number above it in the note of a linked song is a song
// book number, not a verse.
const maxVerses = 20

// numberNotVerse reports whether the first number of a note of a linked song
// is a song book number: it is greater than the verse after it ("164, 1-3";
// verse lists ascend, so "1, 3" are verses), or alone and above maxVerses.
func numberNotVerse(number, verses string) bool {
	n, err := strconv.Atoi(number)
	if err != nil {
		return false
	}
	if verses == "" {
		return n > maxVerses
	}
	end := strings.IndexFunc(verses, func(r rune) bool { return !unicode.IsDigit(r) })
	if end < 0 {
		end = len(verses)
	}
	first, err := strconv.Atoi(verses[:end])
	return err == nil && n > first
}

// Songs returns the songs of an item that is known to be a song: the song
// book songs or, without a number, one song with its name.
func (i Item) Songs() []Song {
	if songs := i.SongbookSongs(); len(songs) > 0 {
		return songs
	}
	song := Song{}
	i.complete(&song)
	return []Song{song}
}

// complete adds name and verses from the other texts of the item.
func (i Item) complete(song *Song) {
	if i.Song != nil {
		// The song database has the authoritative name.
		if name := nameWithoutRefs(i.Song.Title); name != "" {
			song.Name = name
		}
	}
	if song.Name == "" {
		song.Name = nameWithoutRefs(i.Title)
	}
	if song.Verses == "" {
		song.Verses = keywordVerses(i.Title)
	}
	for _, line := range strings.Split(i.Note, "\n") {
		if song.Verses != "" {
			break
		}
		if m := versesOnly.FindStringSubmatch(line); m != nil {
			song.Verses = normalizeVerses(m[1])
		} else {
			song.Verses = keywordVerses(line)
		}
	}
}

func nameWithoutRefs(text string) string {
	text, refs := refsWithoutLabel(text)
	for i := len(refs) - 1; i >= 0; i-- {
		text = text[:refs[i].start] + " " + text[refs[i].end:]
	}
	return cleanName(text)
}

var (
	readingLabel = regexp.MustCompile(`(?i)^\s*(?:(?:\p{L}*lesung|Evangelium|Epistel|Predigttext|Text)(?:\s+\d+\s*:|\s*[:–-]|\s+|$))+`)
	bibleBook    = `(?:(?:[1-5]|I{1,3}|IV|V)\.?\s*)?\p{Lu}[\p{L}]*\.?\s*`
	bibleVerses  = `\d{1,3}\s*[,:]\s*\d{1,3}[a-z]{0,2}(?:\s*[-–.+]\s*\d{1,3}(?:\s*,\s*\d{1,3})?[a-z]{0,2})*`
	// Book, chapter and verse; further passages after ";".
	bibleRef = regexp.MustCompile(bibleBook + bibleVerses + `(?:\s*;\s*(?:` + bibleBook + `)?` + bibleVerses + `)*`)
	// Whole chapter, e.g. "Psalm 23".
	bibleChapter = regexp.MustCompile(bibleBook + `\d{1,3}`)
)

// Reading returns the Bible passage of an item. exact is false when no
// passage was recognised and the remaining title is returned instead.
func (i Item) Reading() (passage string, exact bool) {
	title := strings.TrimSpace(readingLabel.ReplaceAllString(i.Title, ""))
	for _, pattern := range []*regexp.Regexp{bibleRef, bibleChapter} {
		for _, text := range []string{title, i.Note} {
			if m := pattern.FindString(text); m != "" {
				return strings.Join(strings.Fields(m), " "), true
			}
		}
	}
	return title, false
}

// Passage returns the Bible passage named in the title or note of an item
// (e.g. a sermon "Predigt zur Jahreslosung Jeremia 41,10"), normalised by
// bible.Normalize. Only complete references with a known book count; ok is
// false without one.
func (i Item) Passage() (passage string, ok bool) {
	for _, text := range []string{i.Title, i.Note} {
		for _, m := range bibleRef.FindAllString(text, -1) {
			if passage, ok = bible.Parse(strings.Join(strings.Fields(m), " ")); ok {
				return passage, true
			}
		}
	}
	return "", false
}
