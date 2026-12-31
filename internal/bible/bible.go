// Package bible normalises Bible references to the form of the slides:
// the book written out ("2. Korinther"), chapter and verses separated by ", ",
// ranges with "-", further verses or ranges with "+" and a new chapter after
// "-" or "+": "Lukas 1, 21-2, 3+3, 10".
package bible

import (
	"regexp"
	"strings"
	"unicode"
)

// books maps the full name to its abbreviations (Loccum guidelines, common
// variants and the Latin names). Keys are compared without dots, spaces and
// case; numbers in front are added from the full name.
var books = [][]string{
	{"1. Mose", "1mo", "1mos", "gen", "genesis"},
	{"2. Mose", "2mo", "2mos", "ex", "exodus"},
	{"3. Mose", "3mo", "3mos", "lev", "levitikus"},
	{"4. Mose", "4mo", "4mos", "num", "numeri"},
	{"5. Mose", "5mo", "5mos", "dtn", "deuteronomium"},
	{"Josua", "jos"},
	{"Richter", "ri", "richt"},
	{"Rut", "ruth"},
	{"1. Samuel", "1sam", "1sa"},
	{"2. Samuel", "2sam", "2sa"},
	{"1. Könige", "1kön", "1kö", "1kon", "1koenige", "1kg"},
	{"2. Könige", "2kön", "2kö", "2kon", "2koenige", "2kg"},
	{"1. Chronik", "1chr", "1chron"},
	{"2. Chronik", "2chr", "2chron"},
	{"Esra", "esr"},
	{"Nehemia", "neh"},
	{"Ester", "est", "esther"},
	{"Hiob", "hi", "ijob", "job"},
	{"Psalm", "ps", "psalmen", "psa"},
	{"Sprüche", "spr", "sprueche", "sprichwörter"},
	{"Prediger", "pred", "koh", "kohelet"},
	{"Hoheslied", "hld", "hohelied"},
	{"Jesaja", "jes"},
	{"Jeremia", "jer"},
	{"Klagelieder", "klgl", "klag"},
	{"Hesekiel", "hes", "ez", "ezechiel"},
	{"Daniel", "dan", "da"},
	{"Hosea", "hos"},
	{"Joel", "joe"},
	{"Amos", "am"},
	{"Obadja", "obd", "ob"},
	{"Jona", "jon"},
	{"Micha", "mi", "mich"},
	{"Nahum", "nah"},
	{"Habakuk", "hab"},
	{"Zefanja", "zef", "zeph", "zephanja"},
	{"Haggai", "hag"},
	{"Sacharja", "sach"},
	{"Maleachi", "mal"},
	{"Judit", "jdt", "judith"},
	{"Weisheit", "weish"},
	{"Tobit", "tob"},
	{"Jesus Sirach", "sir", "sirach"},
	{"Baruch", "bar"},
	{"1. Makkabäer", "1makk", "1mak"},
	{"2. Makkabäer", "2makk", "2mak"},
	{"Matthäus", "mt", "matth", "mat", "matthaeus"},
	{"Markus", "mk", "mark", "mr"},
	{"Lukas", "lk", "luk"},
	{"Johannes", "joh", "jh"},
	{"Apostelgeschichte", "apg", "act"},
	{"Römer", "röm", "rom", "roem"},
	{"1. Korinther", "1kor", "1ko"},
	{"2. Korinther", "2kor", "2ko"},
	{"Galater", "gal"},
	{"Epheser", "eph"},
	{"Philipper", "phil", "php"},
	{"Kolosser", "kol"},
	{"1. Thessalonicher", "1thess", "1thes", "1th"},
	{"2. Thessalonicher", "2thess", "2thes", "2th"},
	{"1. Timotheus", "1tim", "1ti"},
	{"2. Timotheus", "2tim", "2ti"},
	{"Titus", "tit"},
	{"Philemon", "phlm", "philem", "phm"},
	{"1. Petrus", "1petr", "1pt", "1pe", "1petrus"},
	{"2. Petrus", "2petr", "2pt", "2pe", "2petrus"},
	{"1. Johannes", "1joh", "1jh"},
	{"2. Johannes", "2joh", "2jh"},
	{"3. Johannes", "3joh", "3jh"},
	{"Hebräer", "hebr", "heb", "hebraeer"},
	{"Jakobus", "jak", "jk"},
	{"Judas", "jud"},
	{"Offenbarung", "offb", "off", "apk", "offenbarungdesjohannes"},
}

// byKey finds the full name of a book by a folded key ("1kor", "psalmen").
var byKey = func() map[string]string {
	m := map[string]string{}
	for _, b := range books {
		m[foldBook(b[0])] = b[0]
		for _, key := range b[1:] {
			m[key] = b[0]
		}
	}
	return m
}()

// foldBook lowercases a book name and removes dots and spaces; roman numbers
// in front become digits ("II Kor" → "2kor").
func foldBook(name string) string {
	name = strings.TrimSpace(name)
	for roman, digit := range map[string]string{"III": "3", "II": "2", "I": "1"} {
		if rest, ok := strings.CutPrefix(name, roman); ok && rest != "" && (rest[0] == '.' || rest[0] == ' ') {
			name = digit + rest
			break
		}
	}
	return strings.Map(func(r rune) rune {
		if r == '.' || unicode.IsSpace(r) {
			return -1
		}
		return unicode.ToLower(r)
	}, name)
}

var (
	// bookAt reads a book at the start: number, one or two words.
	bookAt = regexp.MustCompile(`^((?:[1-5]|I{1,3})\.?\s*)?(\p{L}+\.?(?:\s+\p{L}+\.?)?)\s*`)
	// verse is a verse number with letters behind ("15b", "16f").
	verse = `\d{1,3}[a-z]{0,2}`
	// token splits the numbers part into numbers and separators.
	token = regexp.MustCompile(`^(?:(` + verse + `)|([,:.+\-–]))`)
)

// Book returns the full name of a book, "" when unknown.
func Book(name string) string { return byKey[foldBook(name)] }

// Normalize writes a reference in the form of the slides. A reference that
// cannot be read completely is returned unchanged (without outer spaces).
func Normalize(reference string) string {
	normalized, _ := Parse(reference)
	return normalized
}

// Parse is Normalize; ok is false when the reference could not be read
// completely (known book, chapter and verses), and then it is returned
// unchanged.
func Parse(reference string) (normalized string, ok bool) {
	reference = strings.TrimSpace(reference)
	var out strings.Builder
	book := ""
	for i, part := range strings.Split(reference, ";") {
		part = strings.TrimSpace(part)
		name := book
		if m := bookAt.FindStringSubmatch(part); m != nil {
			full := Book(m[1] + m[2])
			if full == "" && strings.Contains(m[2], " ") {
				// Only the first word is the book: "Mt 5" + no second word.
				first := strings.Fields(m[2])[0]
				if full = Book(m[1] + first); full != "" {
					m[0] = strings.TrimSpace(m[1]+first) + " "
				}
			}
			if full == "" {
				return reference, false
			}
			name, part = full, strings.TrimSpace(part[len(m[0]):])
		}
		if name == "" {
			return reference, false
		}
		numbers, ok := normalizeNumbers(part)
		if !ok {
			return reference, false
		}
		switch {
		case i == 0:
			out.WriteString(name + " " + numbers)
		case name == book:
			out.WriteString("+" + numbers)
		default:
			out.WriteString("; " + name + " " + numbers)
		}
		book = name
	}
	return out.String(), true
}

// normalizeNumbers rewrites "4,4.5b", "1,21-2,3" or "23" ("23-24" are
// chapters).
func normalizeNumbers(text string) (string, bool) {
	var tokens []string
	rest := strings.Join(strings.Fields(text), "")
	for rest != "" {
		m := token.FindStringSubmatch(rest)
		if m == nil {
			return "", false
		}
		t := m[0]
		switch t {
		case ":":
			t = ","
		case "–":
			t = "-"
		case ".":
			t = "+"
		}
		tokens = append(tokens, t)
		rest = rest[len(m[0]):]
	}
	isNumber := func(i int) bool { return i < len(tokens) && tokens[i][0] >= '0' && tokens[i][0] <= '9' }
	isChapter := func(i int) bool { return isNumber(i) && strings.IndexFunc(tokens[i], unicode.IsLetter) < 0 }
	if !isChapter(0) {
		return "", false
	}
	var b strings.Builder
	b.WriteString(tokens[0])
	i := 1
	// Only chapters: "23" or "23-24".
	if i == len(tokens) {
		return b.String(), true
	}
	if tokens[i] == "-" && isChapter(i+1) && i+2 == len(tokens) {
		return tokens[0] + "-" + tokens[i+1], true
	}
	if tokens[i] != "," || !isNumber(i+1) {
		return "", false
	}
	b.WriteString(", " + tokens[i+1])
	i += 2
	for i < len(tokens) {
		sep := tokens[i]
		if sep != "-" && sep != "+" || !isNumber(i+1) {
			return "", false
		}
		b.WriteString(sep)
		// A new chapter: "-2,3" or "+3,10".
		if i+3 < len(tokens) && tokens[i+2] == "," && isChapter(i+1) && isNumber(i+3) {
			b.WriteString(tokens[i+1] + ", " + tokens[i+3])
			i += 4
			continue
		}
		b.WriteString(tokens[i+1])
		i += 2
	}
	return b.String(), true
}
