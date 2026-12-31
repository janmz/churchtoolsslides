package rules

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/janmz/churchtools-utilities/textnorm"

	"github.com/janmz/churchtools-slides/internal/agenda"
)

// Row is a rule in the editor: one position, one template and the contents
// for it. A line that names several templates becomes several rows.
type Row struct {
	Line     int    `json:"line"` // line in the file, 0 = new
	Position string `json:"position"`
	Template string `json:"template"`
	// Contents of the row; "Vorziehen" carries its own template
	// ("Vorziehen-Hören", see Content.Split).
	Contents []Content `json:"contents"`
	// Raw and Error describe a line that is not a valid rule.
	Raw   string `json:"raw,omitempty"`
	Error string `json:"error,omitempty"`
}

// ContentOption describes a content in the editor.
type ContentOption struct {
	Name        Content `json:"name"`
	Description string  `json:"description"`
	Template    string  `json:"template"` // suggested template
	// NeedsItem: not possible in front of or behind the running plan.
	NeedsItem bool `json:"needsItem"`
	// OwnTemplate: the content names its template ("Vorziehen-Hören").
	OwnTemplate bool `json:"ownTemplate,omitempty"`
	// Alone: the content stands alone, without a template ("Keine Folie").
	Alone bool `json:"alone,omitempty"`
}

// ContentOptions lists all contents for the editor.
func ContentOptions() []ContentOption {
	var options []ContentOption
	for _, c := range []struct {
		name        Content
		description string
	}{
		{Verse, "Wochenspruch im 1. Textfeld"},
		{SongList, "alle Liednummern im 2. Textfeld"},
		{Song, "Nummer und Strophen oder eigene Liedfolien"},
		{SpecialSong, "Lied ohne Nummer: Text zwischen „ - “ und Bemerkung als Liedname"},
		{CollectionSong, "Nummer und Strophen im 1., Liedname im 2. Textfeld"},
		{Reading, "Bibelstelle"},
		{Sermon, "In der Vorschau wählbar: ohne Text, Titel, Bibeltext (auch zweisprachig) oder Bild"},
		{Title, "Titel des Ablaufpunkts im 1. Textfeld"},
		{NextService, "Tag, Uhrzeit und Predigt"},
		{Birthdays, "bis zum nächsten Gottesdienst, nur mit Zustimmung, und aus den Beiträgen"},
		{Activities, "Termine und Abwesenheiten der nächsten 7 Tage, auch aus dem Wochenprogramm der Gemeinde-News"},
		{Preview, "Termine nach dem Gottesdienst aus den Gemeinde-News"},
		{Static, "Folie ohne Text"},
		{CopyLast, "Folie dieses Templates aus dem zeitlich nächsten Foliensatz, sonst ohne Text"},
		{Pull, "Folie vorziehen, wenn noch nicht da"},
		{NoSlide, "für Ablaufpunkte, die keine Folie bekommen"},
	} {
		options = append(options, ContentOption{
			Name: c.name, Description: c.description, Template: contentInfo[c.name].template,
			NeedsItem: c.name.NeedsItem(), OwnTemplate: c.name == Pull, Alone: c.name == NoSlide,
		})
	}
	return options
}

// NeedsItem reports whether the content takes its text from an item of the
// running plan.
func (c Content) NeedsItem() bool {
	switch base, _ := c.Split(); base {
	case Song, SpecialSong, CollectionSong, Reading, Title:
		return true
	}
	return false
}

// Split separates the template of "Vorziehen-Hören" from the content.
func (c Content) Split() (Content, string) {
	if content, template, ok := templatePrefix(string(c)); ok && content == Pull {
		return Pull, template
	}
	return c, ""
}

// OwnTemplate reports whether all contents of the row name their template,
// so that the row needs none ("Vorziehen-Hören", "Keine Folie").
func (r Row) OwnTemplate() bool {
	for _, c := range r.Contents {
		if base, _ := c.Split(); base != Pull && base != NoSlide {
			return false
		}
	}
	return len(r.Contents) > 0
}

// CommonPositions are usual titles in running plans of church services.
var CommonPositions = []string{
	"Vorspiel", "Einzug", "Begrüßung", "Votum", "Eingangslied", "Wochenspruch", "Psalm", "Eingangsgebet", "Gebet",
	"Lobpreis", "Anbetung", "Loblied", "Lied", "Kyrie", "Gloria", "Lesung", "Schriftlesung", "Evangelium",
	"Glaubensbekenntnis", "Kindergeschichte", "Kindersegnung", "Moderation", "Interview", "Zeugnis", "Anspiel", "Video",
	"Musikbeitrag", "Musikstück", "Chor", "Predigtlied", "Predigt", "Stille", "Fürbitten", "Vaterunser", "Taufe",
	"Abendmahl", "Kollekte", "Gaben", "Bekanntmachungen", "Abkündigungen", "Informationen", "Zeit der Gemeinschaft",
	"Schlussgebet", "Schlusslied", "Segen", "Segenslied", "Nachspiel", "Kirchenkaffee",
}

// PositionName shortens the title of an item to a name that fits the next
// service as well: "Eingangslied GB 42,1-4" → "Eingangslied", "Lesung:
// Jesaja 60" → "Lesung". It is "" when the title is only the name of a song.
func PositionName(item agenda.Item) string {
	title := strings.TrimSpace(item.Title)
	isSong := item.IsSong()
	title = strings.TrimLeft(title, "0123456789.) ") // numbering
	cut := strings.IndexAny(title, ":(0123456789")
	for _, separator := range []string{" GB ", " EB ", " – ", " - "} {
		if i := strings.Index(title, separator); i >= 0 && (cut < 0 || i < cut) {
			cut = i
		}
	}
	if cut >= 0 {
		title = title[:cut]
	}
	words := foldWords(title)
	if textnorm.FoldAlnum(title) == "" {
		return ""
	}
	if isSong && !strings.HasSuffix(words[len(words)-1], "lied") {
		return ""
	}
	return strings.Trim(title, " \t,;.-–")
}

// lines splits a file into lines without line endings.
func lines(data []byte) []string {
	text := strings.ReplaceAll(strings.TrimPrefix(string(data), "\ufeff"), "\r\n", "\n")
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}

// isRule reports whether a line is neither empty nor a comment.
func isRule(line string) bool {
	line = strings.TrimSpace(line)
	return line != "" && !strings.HasPrefix(line, "#")
}

// Rows returns the rules of a file for the editor, faulty lines included.
func Rows(data []byte) []Row {
	rows := []Row{}
	for i, line := range lines(data) {
		if isRule(line) {
			rows = append(rows, lineRows(i+1, line)...)
		}
	}
	return rows
}

func lineRows(number int, line string) []Row {
	r, err := parseRule(number, strings.TrimSpace(line))
	if err != nil {
		return []Row{{Line: number, Raw: line, Error: err.Error()}}
	}
	var rows []Row
	for _, a := range r.actions {
		n := len(rows) - 1
		switch {
		case a.Content == Pull:
			// The pulled template belongs to the content, not to the row.
			content := Content(string(Pull) + "-" + a.Template)
			if n >= 0 {
				rows[n].Contents = append(rows[n].Contents, content)
				continue
			}
			rows = append(rows, Row{Line: number, Position: r.position, Contents: []Content{content}})
		case n >= 0 && (rows[n].Template == a.Template || rows[n].Template == "" && rows[n].OwnTemplate()):
			rows[n].Template = a.Template
			rows[n].Contents = append(rows[n].Contents, a.Content)
		default:
			rows = append(rows, Row{Line: number, Position: r.position, Template: a.Template, Contents: []Content{a.Content}})
		}
	}
	return rows
}

func equalRows(a, b []Row) bool {
	return slices.EqualFunc(a, b, func(x, y Row) bool {
		return x.Position == y.Position && textnorm.FoldAlnum(x.Template) == textnorm.FoldAlnum(y.Template) && slices.Equal(x.Contents, y.Contents) && x.Raw == y.Raw
	})
}

// Render writes the edited rows back into the file. Lines that did not change
// are kept literally. Comments directly above a rule belong to it: they move
// and disappear with it; all other comments stay.
func Render(old []byte, rows []Row) ([]byte, error) {
	original := lines(old)
	above := map[int][]string{} // rule line → lines directly above
	var head, between []string
	first := true
	used := map[int]bool{}
	for _, row := range rows {
		used[row.Line] = true
	}
	for i, line := range original {
		if !isRule(line) {
			between = append(between, line)
			continue
		}
		// Up to the last empty line the text stands for itself.
		start := len(between)
		for start > 0 && strings.TrimSpace(between[start-1]) != "" {
			start--
		}
		free, attached := slices.Clip(between[:start]), between[start:]
		switch {
		case first:
			head = free
			above[i+1] = attached
		case used[i+1]:
			above[i+1] = between
		default:
			if hasText(free) {
				head = append(head, free...)
			}
		}
		first, between = false, nil
	}

	out := head
	written := map[int]bool{}
	for i := 0; i < len(rows); {
		end := i + 1
		for end < len(rows) && rows[i].Line != 0 && rows[end].Line == rows[i].Line {
			end++
		}
		part, number := rows[i:end], rows[i].Line
		i = end
		comment := ""
		if number > 0 && number <= len(original) && isRule(original[number-1]) && !written[number] {
			written[number] = true
			out = append(out, above[number]...)
			line := original[number-1]
			if equalRows(part, lineRows(number, line)) {
				out = append(out, line)
				continue
			}
			if r, err := parseRule(number, strings.TrimSpace(line)); err == nil && r.comment != "" {
				comment = " " + r.comment
			}
		}
		for _, row := range part {
			line, err := row.format()
			if err != nil {
				return nil, err
			}
			out = append(out, line+comment)
			comment = ""
		}
	}
	out = append(out, between...)
	newline := "\n"
	if strings.Contains(string(old), "\r\n") {
		newline = "\r\n"
	}
	return []byte(strings.Join(out, newline) + newline), nil
}

func hasText(lines []string) bool {
	return slices.ContainsFunc(lines, func(line string) bool { return strings.TrimSpace(line) != "" })
}

// format writes a row as a line of the rule file.
func (r Row) format() (string, error) {
	if r.Error != "" || r.Raw != "" {
		return "", fmt.Errorf("fehlerhafte Zeile: %s", r.Raw)
	}
	names := make([]string, len(r.Contents))
	for i, c := range r.Contents {
		base, own := c.Split()
		if _, known := contentInfo[base]; !known {
			return "", fmt.Errorf("unbekannter Inhalt %q", c)
		}
		names[i] = string(c)
		switch {
		case base == Pull && (own == "" || strings.Contains(own, ",")):
			return "", fmt.Errorf("zu %q fehlt das Folientemplate, das vorgezogen wird", Pull)
		case base == Pull:
			names[i] = string(Pull) + "-" + own
		// A comma separates contents; then the template column must do.
		case base == Static && !strings.Contains(r.Template, ","):
			names[i] = string(c) + "-" + r.Template
		}
	}
	if strings.ContainsAny(r.Position+r.Template, "\r\n") {
		return "", errors.New("zeilenumbruch in Ablaufposition oder Folientemplate")
	}
	quote := func(s string) string { return `"` + strings.ReplaceAll(strings.TrimSpace(s), `"`, `""`) + `"` }
	line := fmt.Sprintf("%-10s %-35s %s", quote(r.Position), quote(r.Template), quote(strings.Join(names, ", ")))
	_, err := parseRule(0, line)
	return line, err
}

// Outside reports whether the row is in front of or behind the running plan.
func (r Row) Outside() bool {
	position := strings.ToUpper(strings.TrimSpace(r.Position))
	return position == Before || position == After
}

// ParseRows makes a rule set from the rows of the editor, to try rules that
// are not saved yet. Incomplete and faulty rows are left out; line n of the
// set is row n.
func ParseRows(rows []Row) (*Set, error) {
	lines := make([]string, len(rows))
	for i, row := range rows {
		if line, err := row.format(); err == nil {
			lines[i] = line
		}
	}
	return Parse([]byte(strings.Join(lines, "\n")))
}

// usable reports whether the row names a position inside the running plan.
func (r Row) usable() bool {
	return r.Error == "" && !r.Outside() && len(foldWords(r.Position)) > 0
}

// MatchRows returns the indexes of the rows that apply to an item, as
// Set.For does with these rows: all rows of the first fitting position.
// Incomplete rows count as well, so that a new rule shows where it fits.
func MatchRows(rows []Row, item agenda.Item) []int {
	tried := map[string]bool{}
	if !item.IsCollectionSong() {
		tried[strings.ToLower(CollectionPosition)] = true
	}
	// "Kollektelied" comes first, as in Set.For.
	ordered := slices.Clone(rows)
	slices.SortStableFunc(ordered, func(a, b Row) int {
		return boolOrder(isCollection(b.Position)) - boolOrder(isCollection(a.Position))
	})
	for _, row := range ordered {
		key := strings.ToLower(strings.TrimSpace(row.Position))
		if !row.usable() || tried[key] {
			continue
		}
		tried[key] = true
		if !matches(strings.TrimSpace(row.Position), item) {
			continue
		}
		var indexes []int
		for i, other := range rows {
			if other.usable() && strings.EqualFold(strings.TrimSpace(other.Position), strings.TrimSpace(row.Position)) {
				indexes = append(indexes, i)
			}
		}
		return indexes
	}
	return nil
}

func boolOrder(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Suggest returns a position for a new rule that fits the item: its name,
// "Kollektelied" or "Lied" for songs, or its number. "" when there is none.
func Suggest(item agenda.Item) string {
	if item.IsCollectionSong() {
		return CollectionPosition
	}
	if name := PositionName(item); name != "" && matches(name, item) {
		return name
	}
	if item.IsSong() {
		return "Lied"
	}
	if item.Number > 0 {
		return strconv.Itoa(item.Number)
	}
	return ""
}
