// Package rules reads the rule file that assigns slides to the positions of a
// running plan. Each line has the form
//
//	"Ablaufposition/Name" "Folientemplate" "Inhaltsbeschreibung"
package rules

import (
	_ "embed" // default rule file
	"errors"
	"fmt"
	"path"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/janmz/churchtools-utilities/textnorm"

	"github.com/janmz/churchtools-slides/internal/agenda"
)

// DefaultFile is the commented rule file for a new campus.
//
//go:embed standard.txt
var DefaultFile []byte

// Content is one kind of slide content ("Inhaltsregel").
type Content string

// All known contents. To add a rule, extend this list and contentInfo, and
// handle it in package deck.
const (
	Verse       Content = "Tagesvers"
	SongList    Content = "Lieder"
	Song        Content = "Lied"
	Reading     Content = "Lesung"
	Sermon      Content = "Predigt"
	NextService Content = "NächsterGoDi"
	Static      Content = "Statisch"
)

// contentInfo holds the properties of a content.
var contentInfo = map[Content]struct {
	template string // default Folientemplate
	fills    bool   // fills a box of a shared slide instead of adding its own
}{
	Verse:       {"Begrüßung", true},
	SongList:    {"Begrüßung", true},
	Song:        {"Lied Gesangbuch", false},
	Reading:     {"Lesung", false},
	Sermon:      {"Predigt", false},
	NextService: {"Nächster Gottesdienst (Freitext)", true},
	Static:      {"", false},
}

// Fills reports whether the content fills a text box of a slide that it can
// share with other contents (e.g. Tagesvers and Lieder on the first slide).
func (c Content) Fills() bool { return contentInfo[c].fills }

// Action is one content to produce for a position.
type Action struct {
	Content  Content
	Template string
	Line     int
}

// Position keywords for rules outside the running plan.
const (
	Before = "VOR"
	After  = "NACH"
)

// group is all rules of one position, in file order.
type group struct {
	position string
	actions  []Action
}

// Set is a parsed rule file.
type Set struct {
	before, after []Action
	groups        []*group
}

const staticPrefix = "statisch-"

// Parse reads a rule file. All faulty lines are reported together.
func Parse(data []byte) (*Set, error) {
	if !utf8.Valid(data) {
		return nil, errors.New("regeldatei ist nicht UTF-8-kodiert (im Editor als UTF-8 speichern)")
	}
	set := &Set{}
	var errs []error
	text := strings.TrimPrefix(string(data), "\ufeff")
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if err := set.addLine(i+1, line); err != nil {
			errs = append(errs, fmt.Errorf("regeldatei Zeile %d: %w", i+1, err))
		}
	}
	if len(errs) == 0 && len(set.Actions()) == 0 {
		errs = append(errs, errors.New("regeldatei enthält keine Regeln"))
	}
	return set, errors.Join(errs...)
}

// rule is one parsed line.
type rule struct {
	position string
	actions  []Action
	comment  string // at the end of the line, with "#"
}

func parseRule(number int, line string) (rule, error) {
	fields, comment, err := splitFields(line)
	if err != nil {
		return rule{}, err
	}
	r := rule{position: fields[0], comment: comment}
	if r.position == "" {
		return r, errors.New("die Ablaufposition fehlt")
	}
	if len(foldWords(r.position)) == 0 {
		return r, fmt.Errorf("ablaufposition %q enthält keinen Namen", r.position)
	}
	r.actions, err = parseContents(fields[2], fields[1], number)
	return r, err
}

func (s *Set) addLine(number int, line string) error {
	r, err := parseRule(number, line)
	if err != nil {
		return err
	}
	position, actions := r.position, r.actions
	switch strings.ToUpper(position) {
	case Before:
		s.before = append(s.before, actions...)
		return nil
	case After:
		s.after = append(s.after, actions...)
		return nil
	}
	for _, g := range s.groups {
		if strings.EqualFold(g.position, position) {
			g.actions = append(g.actions, actions...)
			return nil
		}
	}
	s.groups = append(s.groups, &group{position: position, actions: actions})
	return nil
}

// splitFields splits a line into its three quoted fields and the comment
// behind them. A quote inside a field is written twice.
func splitFields(line string) (fields []string, comment string, err error) {
	rest := line
	for rest = strings.TrimSpace(rest); rest != "" && !strings.HasPrefix(rest, "#"); rest = strings.TrimSpace(rest) {
		if rest[0] != '"' {
			return nil, "", fmt.Errorf("erwartet werden drei Angaben in geraden Anführungszeichen (\"…\" \"…\" \"…\"), gefunden: %s", rest)
		}
		var field strings.Builder
		i := 1
		for {
			end := strings.IndexByte(rest[i:], '"')
			if end < 0 {
				return nil, "", errors.New("schließendes Anführungszeichen fehlt")
			}
			field.WriteString(rest[i : i+end])
			i += end + 1
			if i >= len(rest) || rest[i] != '"' {
				break
			}
			field.WriteByte('"')
			i++
		}
		fields = append(fields, strings.TrimSpace(field.String()))
		rest = rest[i:]
	}
	if len(fields) != 3 {
		return nil, "", fmt.Errorf("drei Angaben erwartet (Ablaufposition, Folientemplate, Inhalt), gefunden: %d", len(fields))
	}
	return fields, rest, nil
}

func parseContents(list, template string, line int) ([]Action, error) {
	var actions []Action
	for _, name := range strings.Split(list, ",") {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		action := Action{Template: template, Line: line}
		if len(name) >= len(staticPrefix) && strings.EqualFold(name[:len(staticPrefix)], staticPrefix) {
			action.Content = Static
			action.Template = strings.TrimSpace(name[len(staticPrefix):])
		} else {
			for content := range contentInfo {
				if textnorm.FoldAlnum(name) == textnorm.FoldAlnum(string(content)) {
					action.Content = content
				}
			}
			if action.Content == "" {
				return nil, fmt.Errorf("unbekannter Inhalt %q (möglich: %s, %s, %s, %s, %s, %s, Statisch-<Folientemplate>)",
					name, Verse, SongList, Song, Reading, Sermon, NextService)
			}
			if action.Template == "" {
				action.Template = contentInfo[action.Content].template
			}
		}
		if action.Template == "" {
			return nil, fmt.Errorf("zu %q fehlt das Folientemplate", name)
		}
		actions = append(actions, action)
	}
	if len(actions) == 0 {
		return nil, errors.New("die Inhaltsbeschreibung fehlt")
	}
	return actions, nil
}

// Before returns the actions in front of the first position.
func (s *Set) Before() []Action { return s.before }

// After returns the actions behind the last position.
func (s *Set) After() []Action { return s.after }

// Actions returns all actions, e.g. to check their templates.
func (s *Set) Actions() []Action {
	all := append([]Action{}, s.before...)
	for _, g := range s.groups {
		all = append(all, g.actions...)
	}
	return append(all, s.after...)
}

// For returns the actions of an item. The first position in the file that
// fits wins; all its rules apply.
func (s *Set) For(item agenda.Item) []Action {
	for _, g := range s.groups {
		if matches(g.position, item) {
			return g.actions
		}
	}
	return nil
}

// matches compares a rule position with an item:
//   - a number means the position in the plan,
//   - otherwise the words must occur in the title ("*" is a wildcard),
//   - "Lied" also fits linked songs and titles with a song book number.
func matches(position string, item agenda.Item) bool {
	if n, err := strconv.Atoi(position); err == nil {
		return n > 0 && n == item.Number
	}
	want := foldWords(position)
	if len(want) == 1 && want[0] == "lied" && (item.Type == agenda.TypeSong || agenda.HasSongNumber(item.Title)) {
		return true
	}
	have := foldWords(strings.ReplaceAll(item.Title, "*", " "))
	for start := 0; start+len(want) <= len(have); start++ {
		ok := true
		for i, pattern := range want {
			if fits, _ := path.Match(pattern, have[start+i]); !fits {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

// foldWords splits text into comparable words and keeps "*".
func foldWords(text string) []string {
	var words []string
	for _, word := range strings.FieldsFunc(text, func(r rune) bool {
		return strings.ContainsRune(" \t\r\n:;,.-–/()\"„“", r)
	}) {
		parts := strings.Split(word, "*")
		for i, p := range parts {
			parts[i] = textnorm.FoldAlnum(p)
		}
		if folded := strings.Join(parts, "*"); folded != "" {
			words = append(words, folded)
		}
	}
	return words
}
