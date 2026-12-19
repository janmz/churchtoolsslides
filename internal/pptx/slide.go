package pptx

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/beevik/etree"
)

// rect is a position on the slide in EMU.
type rect struct{ X, Y, CX, CY int64 }

// Layout is a slide layout of the template ("Folientemplate").
type Layout struct {
	Name   string
	Boxes  []LayoutBox // fillable text boxes in layout order
	labels []rect      // fixed text shapes
	part   string
}

// LayoutBox is a text placeholder of a layout.
type LayoutBox struct {
	Prompt  string // sample text of the template
	name    string
	ph      []etree.Attr
	rect    rect
	hasRect bool
	// fontSize of the first level in 1/100 pt, 0 = defined by the master.
	fontSize int64
}

// Paragraph is one line of text in a box.
type Paragraph struct {
	Text  string
	Right bool // right-aligned instead of the layout's alignment
}

// Lines converts plain text lines to paragraphs.
func Lines(lines ...string) []Paragraph {
	out := make([]Paragraph, 0, len(lines))
	for _, l := range lines {
		out = append(out, Paragraph{Text: l})
	}
	return out
}

// Slide is a new slide based on a layout.
type Slide struct {
	layout *Layout
	part   string
	boxes  []slideBox
}

type slideBox struct {
	paragraphs []Paragraph
	fontSize   int // points, 0 = layout
	cover      *rect
}

// Layouts returns the slide layouts in template order.
func (p *Package) Layouts() []*Layout { return p.layouts }

func (p *Package) readLayouts() error {
	seen := map[string]bool{} // each layout once, also in damaged files
	for _, master := range p.masterParts() {
		doc, err := parseXML(p.parts[master])
		if err != nil {
			return fmt.Errorf("folienmaster unlesbar: %w", err)
		}
		rels, err := p.readRels(master)
		if err != nil {
			return err
		}
		list := child(doc.Root(), "sldLayoutIdLst")
		if list == nil {
			continue
		}
		for _, el := range list.ChildElements() {
			rel, ok := findRel(rels, relAttr(el, "id"))
			part := resolveTarget(master, rel.Target)
			if !ok || seen[part] {
				continue
			}
			seen[part] = true
			layout, err := p.readLayout(part)
			if err != nil {
				return err
			}
			p.layouts = append(p.layouts, layout)
		}
	}
	return nil
}

func (p *Package) readLayout(part string) (*Layout, error) {
	doc, err := parseXML(p.parts[part])
	if err != nil {
		return nil, fmt.Errorf("folienlayout %s unlesbar: %w", part, err)
	}
	cSld := child(doc.Root(), "cSld")
	if cSld == nil {
		return nil, fmt.Errorf("folienlayout %s ohne Inhalt", part)
	}
	layout := &Layout{Name: strings.TrimSpace(plainAttr(cSld, "name")), part: part}
	tree := child(cSld, "spTree")
	if tree == nil {
		return layout, nil
	}
	for _, sp := range tree.ChildElements() {
		if sp.Tag != "sp" {
			continue
		}
		position, hasRect := shapeRect(sp)
		text := shapeText(sp)
		ph := descend(sp, "nvSpPr", "nvPr", "ph")
		if ph == nil {
			if hasRect && text != "" {
				layout.labels = append(layout.labels, position)
			}
			continue
		}
		switch plainAttr(ph, "type") {
		case "", "title", "ctrTitle", "subTitle", "body", "obj":
		default: // date, footer, slide number, picture …
			continue
		}
		box := LayoutBox{Prompt: text, rect: position, hasRect: hasRect}
		if font := descend(sp, "txBody", "lstStyle", "lvl1pPr", "defRPr"); font != nil {
			box.fontSize = intAttr(font, "sz")
		}
		if nv := descend(sp, "nvSpPr", "cNvPr"); nv != nil {
			box.name = plainAttr(nv, "name")
		}
		for _, a := range ph.Attr {
			if a.Key != "hasCustomPrompt" && a.Space == "" {
				box.ph = append(box.ph, a)
			}
		}
		layout.Boxes = append(layout.Boxes, box)
	}
	return layout, nil
}

func shapeRect(sp *etree.Element) (rect, bool) {
	xfrm := descend(sp, "spPr", "xfrm")
	off, ext := child(xfrm, "off"), child(xfrm, "ext")
	if off == nil || ext == nil {
		return rect{}, false
	}
	return rect{X: intAttr(off, "x"), Y: intAttr(off, "y"), CX: intAttr(ext, "cx"), CY: intAttr(ext, "cy")}, true
}

// shapeText joins the non-empty paragraphs of a shape with " / ".
func shapeText(sp *etree.Element) string {
	body := child(sp, "txBody")
	if body == nil {
		return ""
	}
	var lines []string
	for _, para := range body.ChildElements() {
		if para.Tag != "p" {
			continue
		}
		var line strings.Builder
		for _, t := range para.FindElements(".//t") {
			line.WriteString(t.Text())
		}
		if text := strings.Join(strings.Fields(line.String()), " "); text != "" {
			lines = append(lines, text)
		}
	}
	return strings.Join(lines, " / ")
}

// AddSlide appends a slide based on a layout of this package.
func (p *Package) AddSlide(layout *Layout) (*Slide, error) {
	s := &Slide{layout: layout, part: p.freePart("ppt/slides", "slide", ".xml"), boxes: make([]slideBox, len(layout.Boxes))}
	p.parts[s.part] = s.render() // reserves the name; Save writes the final text
	p.setContentType(s.part, ctSlide)
	err := p.writeRels(s.part, []relationship{{ID: "rId1", Type: relLayout, Target: relativeTarget(s.part, layout.part)}})
	if err != nil {
		return nil, err
	}
	p.appendSlidePart(s.part)
	p.slides = append(p.slides, s)
	return s, nil
}

// SetText fills text box index (0 = first). The font is reduced when the text
// would not fit into the box.
func (s *Slide) SetText(index int, paragraphs []Paragraph) error {
	if index < 0 || index >= len(s.boxes) {
		return fmt.Errorf("folientemplate %q hat kein %d. Textfeld (vorhanden: %d)", s.layout.Name, index+1, len(s.boxes))
	}
	s.boxes[index].paragraphs = paragraphs
	s.boxes[index].fontSize = s.layout.Boxes[index].fittingSize(paragraphs)
	return nil
}

// fittingSize estimates the largest font size (points) at which the text fits
// into the box, at least half of the layout size. 0 means: keep the layout.
func (b LayoutBox) fittingSize(paragraphs []Paragraph) int {
	const (
		emuPerPoint = 12700
		charWidth   = 0.48 // average width of a character / font size
		lineHeight  = 1.1  // line spacing / font size
		tolerance   = 1.05 // the last line may touch the inner margin
	)
	if !b.hasRect || b.fontSize == 0 {
		return 0
	}
	// Default inner margins: 7.2 pt left and right, 3.6 pt top and bottom.
	width := float64(b.rect.CX)/emuPerPoint - 14.4
	height := (float64(b.rect.CY)/emuPerPoint - 7.2) * tolerance
	full := int(b.fontSize / 100)
	for size := full; size > full/2; size -= 2 {
		lines := 0
		for _, p := range paragraphs {
			lines += wrappedLines(p.Text, int(width/(charWidth*float64(size))))
		}
		// One line always fits: the box was drawn for at least that.
		if lines <= 1 || float64(lines)*lineHeight*float64(size) <= height {
			if size == full {
				return 0
			}
			return size
		}
	}
	return full / 2
}

// wrappedLines counts the lines of a text wrapped at word boundaries.
func wrappedLines(text string, perLine int) int {
	lines, used := 1, 0
	for _, word := range strings.Fields(text) {
		n := utf8.RuneCountInString(word)
		if used > 0 && used+1+n > perLine {
			lines++
			used = 0
		}
		if used > 0 {
			used++
		}
		used += n
	}
	return lines
}

// HideLabel covers the fixed label left of text box index (e.g. "Lied-Nr."):
// the box is extended over the label to the left edge of the slide and filled
// with the background colour. Without such a label nothing happens.
func (s *Slide) HideLabel(index int) error {
	if err := s.SetText(index, nil); err != nil {
		return err
	}
	box := s.layout.Boxes[index]
	if !box.hasRect {
		return fmt.Errorf("position des %d. Textfelds in %q unbekannt, die Beschriftung bleibt sichtbar", index+1, s.layout.Name)
	}
	cover := box.rect
	found := false
	for _, label := range s.layout.labels {
		overlap := min(label.Y+label.CY, box.rect.Y+box.rect.CY) - max(label.Y, box.rect.Y)
		if label.X >= box.rect.X || overlap*2 < min(label.CY, box.rect.CY) {
			continue
		}
		found = true
		bottom := max(cover.Y+cover.CY, label.Y+label.CY)
		cover.Y = min(cover.Y, label.Y)
		cover.CY = bottom - cover.Y
	}
	if !found {
		return nil
	}
	cover.CX += cover.X
	cover.X = 0
	s.boxes[index].cover = &cover
	// A no-break space: empty placeholders are not drawn in the slide show.
	s.boxes[index].paragraphs = Lines("\u00a0")
	return nil
}

// render writes the slide XML.
func (s *Slide) render() []byte {
	var b bytes.Buffer
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	b.WriteString(`<p:sld xmlns:a="` + nsA + `" xmlns:r="` + nsR + `" xmlns:p="` + nsP + `"><p:cSld><p:spTree>`)
	b.WriteString(`<p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr>`)
	b.WriteString(`<p:grpSpPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="0" cy="0"/><a:chOff x="0" y="0"/><a:chExt cx="0" cy="0"/></a:xfrm></p:grpSpPr>`)
	for i, lb := range s.layout.Boxes {
		box := s.boxes[i]
		fmt.Fprintf(&b, `<p:sp><p:nvSpPr><p:cNvPr id="%d" name="%s"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr><p:nvPr><p:ph`, i+2, escape(lb.name))
		for _, a := range lb.ph {
			fmt.Fprintf(&b, ` %s="%s"`, a.Key, escape(a.Value))
		}
		b.WriteString(`/></p:nvPr></p:nvSpPr>`)
		if c := box.cover; c != nil {
			fmt.Fprintf(&b, `<p:spPr><a:xfrm><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></a:xfrm><a:solidFill><a:schemeClr val="bg1"/></a:solidFill></p:spPr>`, c.X, c.Y, c.CX, c.CY)
		} else {
			b.WriteString(`<p:spPr/>`)
		}
		b.WriteString(`<p:txBody><a:bodyPr/><a:lstStyle/>`)
		if len(box.paragraphs) == 0 {
			b.WriteString(`<a:p><a:endParaRPr lang="de-DE"/></a:p>`)
		}
		for _, para := range box.paragraphs {
			b.WriteString(`<a:p>`)
			if para.Right {
				b.WriteString(`<a:pPr algn="r"/>`)
			}
			b.WriteString(`<a:r><a:rPr lang="de-DE"`)
			if box.fontSize > 0 {
				fmt.Fprintf(&b, ` sz="%d"`, box.fontSize*100)
			}
			fmt.Fprintf(&b, `/><a:t>%s</a:t></a:r></a:p>`, escape(para.Text))
		}
		b.WriteString(`</p:txBody></p:sp>`)
	}
	b.WriteString(`</p:spTree></p:cSld><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:sld>`)
	return b.Bytes()
}

// escape makes text safe for XML; line breaks become spaces and other control
// characters (except tab) are dropped.
func escape(text string) string {
	text = strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\r':
			return ' '
		case r != '\t' && unicode.IsControl(r):
			return -1
		}
		return r
	}, text)
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(text)) // strings.Builder never fails
	return b.String()
}
