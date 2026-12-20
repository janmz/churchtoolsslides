package rules

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/janmz/churchtools-utilities/textnorm"

	"github.com/janmz/churchtools-slides/internal/agenda"
)

// Row is a rule in the editor: one position, one template and the contents
// for it. A line that names several templates becomes several rows.
type Row struct {
	Line     int       `json:"line"` // line in the file, 0 = new
	Position string    `json:"position"`
	Template string    `json:"template"`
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
		{Reading, "Bibelstelle"},
		{Sermon, "Folie ohne Text"},
		{NextService, "Tag, Uhrzeit und Predigt"},
		{Static, "Folie ohne Text"},
	} {
		options = append(options, ContentOption{c.name, c.description, contentInfo[c.name].template, c.name.NeedsItem()})
	}
	return options
}

// NeedsItem reports whether the content takes its text from an item of the
// running plan.
func (c Content) NeedsItem() bool { return c == Song || c == Reading }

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
	isSong := item.Type == agenda.TypeSong || agenda.HasSongNumber(title)
	title = strings.TrimLeft(title, "0123456789.) ") // numbering
	cut := strings.IndexAny(title, ":(0123456789")
	for _, separator := range []string{" GB ", " – ", " - "} {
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
	if isSong && !strings.HasSuffix(words[0], "lied") {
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
		if n := len(rows) - 1; n >= 0 && rows[n].Template == a.Template {
			rows[n].Contents = append(rows[n].Contents, a.Content)
			continue
		}
		rows = append(rows, Row{Line: number, Position: r.position, Template: a.Template, Contents: []Content{a.Content}})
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
		if _, known := contentInfo[c]; !known {
			return "", fmt.Errorf("unbekannter Inhalt %q", c)
		}
		names[i] = string(c)
		// A comma separates contents; then the template column must do.
		if c == Static && !strings.Contains(r.Template, ",") {
			names[i] = "Statisch-" + r.Template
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
