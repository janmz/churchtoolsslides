package pptx

import (
	"bytes"
	"encoding/xml"
	"errors"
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
	// heading is the fixed heading at the top, nil = none; decorated: layout
	// or master show other shapes than placeholders and the heading.
	heading   *layoutHeading
	decorated bool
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
	// sample is the format of the sample text, nil = none.
	sample *etree.Element
	// paragraph is the paragraph format of the sample text when the list
	// style of the box sets neither alignment nor bullets, nil = none.
	paragraph *etree.Element
}

// EMUPerCM converts centimetres to the unit of Open XML.
const EMUPerCM = 360000

// Paragraph is one line of text in a box.
type Paragraph struct {
	Text    string
	Right   bool // right-aligned instead of the layout's alignment
	Center  bool // centred
	Italic  bool
	Hanging int64 // hanging indent in EMU, 0 = layout
	Tabs    []Tab // tab stops, nil = layout
}

// Tab is a tab stop of a paragraph.
type Tab struct {
	Pos   int64 // EMU from the left edge of the text
	Right bool  // right-aligned instead of left-aligned
}

// columnGap is the space between two text columns (0.5 cm).
const columnGap = EMUPerCM / 2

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
	pkg    *Package
	layout *Layout
	part   string
	boxes  []slideBox
	// background is the relationship of the background picture, "" = layout.
	background string
	heading    *slideHeading // replaces the layout's fixed heading
}

type slideBox struct {
	paragraphs []Paragraph
	columns    int // 0 = layout
	fontSize   int // points, 0 = layout
	cover      *rect
	// parallel are texts side by side in copies of the box (SetParallel).
	parallel [][]Paragraph
	style    *etree.Element // run properties of a heading, nil = layout
}

// Layouts returns the slide layouts in template order.
func (p *Package) Layouts() []*Layout { return p.layouts }

// TitleBox returns the index of the title placeholder, -1 = none.
func (l *Layout) TitleBox() int {
	for i, b := range l.Boxes {
		for _, a := range b.ph {
			if a.Key == "type" && (a.Value == "title" || a.Value == "ctrTitle") {
				return i
			}
		}
	}
	return -1
}

func (p *Package) readLayouts() error {
	seen := map[string]bool{} // each layout once, also in damaged files
	for _, master := range p.masterParts() {
		doc, err := p.parsePart(master)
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
		masterDecorated := false
		if tree := descend(doc.Root(), "cSld", "spTree"); tree != nil {
			masterDecorated = decorated(tree)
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
			layout.decorated = layout.decorated || masterDecorated
			p.layouts = append(p.layouts, layout)
		}
	}
	p.findHeadingStyle()
	return nil
}

func (p *Package) readLayout(part string) (*Layout, error) {
	doc, err := p.parsePart(part)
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
	others := 0 // visible shapes other than placeholders
	for _, sp := range tree.ChildElements() {
		switch sp.Tag {
		case "sp":
		case "nvGrpSpPr", "grpSpPr", "extLst":
			continue
		default:
			others++
			continue
		}
		position, hasRect := shapeRect(sp)
		text := shapeText(sp)
		ph := descend(sp, "nvSpPr", "nvPr", "ph")
		if ph == nil {
			others++
			if hasRect && text != "" {
				layout.labels = append(layout.labels, position)
				if position.Y <= headingTop && (layout.heading == nil || position.Y < layout.heading.rect.Y) {
					layout.heading = &layoutHeading{rect: position, run: firstRun(sp)}
				}
			}
			continue
		}
		switch plainAttr(ph, "type") {
		case "", "title", "ctrTitle", "subTitle", "body", "obj":
		default: // date, footer, slide number, picture …
			continue
		}
		box := LayoutBox{Prompt: text, rect: position, hasRect: hasRect, sample: firstRun(sp), paragraph: sampleParagraph(sp)}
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
	if layout.heading != nil {
		others--
	}
	layout.decorated = others > 0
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
	s := &Slide{pkg: p, layout: layout, part: p.freePart("ppt/slides", "slide", ".xml"), boxes: make([]slideBox, len(layout.Boxes))}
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
	box := &s.boxes[index]
	box.paragraphs = paragraphs
	box.fontSize = s.layout.Boxes[index].fittingSize(paragraphs, box.columns)
	return nil
}

// SetColumns divides text box index into n columns (0 or 1 = layout).
func (s *Slide) SetColumns(index, n int) error {
	if index < 0 || index >= len(s.boxes) {
		return fmt.Errorf("folientemplate %q hat kein %d. Textfeld (vorhanden: %d)", s.layout.Name, index+1, len(s.boxes))
	}
	box := &s.boxes[index]
	box.columns = n
	box.fontSize = s.layout.Boxes[index].fittingSize(box.paragraphs, n)
	return nil
}

// fittingSize estimates the largest font size (points) at which the text fits
// into the box (divided into columns), at least half of the layout size.
// 0 means: keep the layout.
func (b LayoutBox) fittingSize(paragraphs []Paragraph, columns int) int {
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
	if columns > 1 {
		width = (width - float64(columnGap*(columns-1))/emuPerPoint) / float64(columns)
		height *= float64(columns)
	}
	full := int(b.fontSize / 100)
	for size := full; size > full/2; size -= 2 {
		lines := 0
		for _, p := range paragraphs {
			indent := float64(p.Hanging) / emuPerPoint
			lines += wrappedLines(p.Text, int((width-indent)/(charWidth*float64(size))))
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

// SetParallel fills text box index with texts side by side, e.g. two
// translations: each text gets a copy of the box, as wide as its share of the
// box, and all use the same font size.
func (s *Slide) SetParallel(index int, texts [][]Paragraph) error {
	if index < 0 || index >= len(s.boxes) {
		return fmt.Errorf("folientemplate %q hat kein %d. Textfeld (vorhanden: %d)", s.layout.Name, index+1, len(s.boxes))
	}
	layout := s.layout.Boxes[index]
	if !layout.hasRect {
		return fmt.Errorf("position des %d. Textfelds in %q unbekannt, die Texte können nicht nebeneinander stehen", index+1, s.layout.Name)
	}
	part := layout
	part.rect.CX = parallelWidth(layout.rect.CX, len(texts))
	full := int(layout.fontSize / 100)
	size := full
	for _, text := range texts {
		fitting := part.fittingSize(text, 0)
		if fitting == 0 {
			fitting = full
		}
		size = min(size, fitting)
	}
	if size == full {
		size = 0
	}
	s.boxes[index] = slideBox{parallel: texts, fontSize: size}
	return nil
}

// parallelWidth is the width of one of n texts side by side.
func parallelWidth(width int64, n int) int64 {
	if n < 1 {
		return width
	}
	return (width - columnGap*int64(n-1)) / int64(n)
}

// SetBackground fills the whole slide with a picture (PNG or JPEG); the
// shapes of layout and master stay in front of it.
func (s *Slide) SetBackground(data []byte) error {
	ext, contentType := imageType(data)
	if ext == "" {
		return errors.New("das Hintergrundbild ist kein PNG- oder JPEG-Bild")
	}
	p := s.pkg
	part := p.freePart("ppt/media", "image", "."+ext)
	p.parts[part] = data
	if p.defaults[ext] == "" {
		p.defaults[ext] = contentType
	} else {
		p.setContentType(part, contentType)
	}
	rels, err := p.readRels(s.part)
	if err != nil {
		return err
	}
	id := nextRelID(rels)
	rels = append(rels, relationship{ID: id, Type: relImage, Target: relativeTarget(s.part, part)})
	if err := p.writeRels(s.part, rels); err != nil {
		return err
	}
	s.background = id
	return nil
}

// imageType recognises PNG and JPEG pictures by their first bytes.
func imageType(data []byte) (ext, contentType string) {
	switch {
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		return "png", "image/png"
	case bytes.HasPrefix(data, []byte{0xff, 0xd8, 0xff}):
		return "jpeg", "image/jpeg"
	}
	return "", ""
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
	b.WriteString(`<p:sld xmlns:a="` + nsA + `" xmlns:r="` + nsR + `" xmlns:p="` + nsP + `"`)
	if s.heading != nil && !s.layout.decorated {
		b.WriteString(` showMasterSp="0"`) // hides the old heading
	}
	b.WriteString(`><p:cSld>`)
	if s.background != "" {
		fmt.Fprintf(&b, `<p:bg><p:bgPr><a:blipFill dpi="0" rotWithShape="1"><a:blip r:embed="%s"/><a:srcRect/><a:stretch><a:fillRect/></a:stretch></a:blipFill><a:effectLst/></p:bgPr></p:bg>`, s.background)
	}
	b.WriteString(`<p:spTree>`)
	b.WriteString(`<p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr>`)
	b.WriteString(`<p:grpSpPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="0" cy="0"/><a:chOff x="0" y="0"/><a:chExt cx="0" cy="0"/></a:xfrm></p:grpSpPr>`)
	id := 2
	for i, lb := range s.layout.Boxes {
		box := s.boxes[i]
		if len(box.parallel) > 0 {
			width := parallelWidth(lb.rect.CX, len(box.parallel))
			for k, text := range box.parallel {
				r := lb.rect
				r.X += int64(k) * (width + columnGap)
				r.CX = width
				name := lb.name
				if k > 0 {
					name = fmt.Sprintf("%s %d", lb.name, k+1)
				}
				writeShape(&b, id, name, &lb, &r, false, 0, box.fontSize, nil, text)
				id++
			}
			continue
		}
		writeShape(&b, id, lb.name, &lb, box.cover, box.cover != nil, box.columns, box.fontSize, box.style, box.paragraphs)
		id++
	}
	if s.heading != nil {
		s.writeHeading(&b, id)
	}
	b.WriteString(`</p:spTree></p:cSld><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:sld>`)
	return b.Bytes()
}

// writeShape writes a placeholder shape of the layout box lb. position (nil =
// layout) is filled with the background colour when cover is set; style (nil
// = layout) formats the text.
func writeShape(b *bytes.Buffer, id int, name string, lb *LayoutBox, position *rect, cover bool, columns, fontSize int, style *etree.Element, paragraphs []Paragraph) {
	fmt.Fprintf(b, `<p:sp><p:nvSpPr><p:cNvPr id="%d" name="%s"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr><p:nvPr><p:ph`, id, escape(name))
	for _, a := range lb.ph {
		fmt.Fprintf(b, ` %s="%s"`, a.Key, escape(a.Value))
	}
	b.WriteString(`/></p:nvPr></p:nvSpPr>`)
	switch {
	case position == nil:
		b.WriteString(`<p:spPr/>`)
	case cover:
		fmt.Fprintf(b, `<p:spPr><a:xfrm><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></a:xfrm><a:solidFill><a:schemeClr val="bg1"/></a:solidFill></p:spPr>`, position.X, position.Y, position.CX, position.CY)
	default:
		fmt.Fprintf(b, `<p:spPr><a:xfrm><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></a:xfrm></p:spPr>`, position.X, position.Y, position.CX, position.CY)
	}
	if columns > 1 {
		fmt.Fprintf(b, `<p:txBody><a:bodyPr numCol="%d" spcCol="%d"/><a:lstStyle/>`, columns, columnGap)
	} else {
		b.WriteString(`<p:txBody><a:bodyPr/><a:lstStyle/>`)
	}
	if len(paragraphs) == 0 {
		b.WriteString(`<a:p><a:endParaRPr lang="de-DE"/></a:p>`)
	}
	for _, para := range paragraphs {
		b.WriteString(`<a:p>`)
		writeParagraphProperties(b, para, lb.paragraph)
		fmt.Fprintf(b, `<a:r>%s<a:t>%s</a:t></a:r></a:p>`, runXML(style, para.Italic, fontSize), escape(para.Text))
	}
	b.WriteString(`</p:txBody></p:sp>`)
}

// writeParagraphProperties writes a:pPr when the paragraph differs from the
// layout; base (nil = none) is the format of the layout's sample paragraph,
// which the settings of para change.
func writeParagraphProperties(b *bytes.Buffer, para Paragraph, base *etree.Element) {
	if base != nil {
		b.WriteString(basedParagraph(para, base))
		return
	}
	if !para.Right && !para.Center && para.Hanging == 0 && len(para.Tabs) == 0 {
		return
	}
	b.WriteString(`<a:pPr`)
	switch {
	case para.Right:
		b.WriteString(` algn="r"`)
	case para.Center:
		b.WriteString(` algn="ctr"`)
	}
	if para.Hanging > 0 {
		fmt.Fprintf(b, ` marL="%d" indent="%d"`, para.Hanging, -para.Hanging)
	}
	if len(para.Tabs) == 0 {
		b.WriteString(`/>`)
		return
	}
	b.WriteString(`><a:tabLst>`)
	for _, t := range para.Tabs {
		align := "l"
		if t.Right {
			align = "r"
		}
		fmt.Fprintf(b, `<a:tab pos="%d" algn="%s"/>`, t.Pos, align)
	}
	b.WriteString(`</a:tabLst></a:pPr>`)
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
