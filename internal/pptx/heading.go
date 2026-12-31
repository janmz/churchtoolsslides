package pptx

import (
	"bytes"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/beevik/etree"
)

// layoutHeading is the fixed heading of a layout ("Predigt"): a text shape
// at the top edge.
type layoutHeading struct {
	rect rect
	run  *etree.Element // run properties of its text, nil = none
}

// headingTop: a fixed text starting at most this far from the top (1 cm) is
// the heading of a layout.
const headingTop = EMUPerCM

// firstRun returns the run properties of the first non-empty text of a
// shape, nil when it has none.
func firstRun(sp *etree.Element) *etree.Element {
	body := child(sp, "txBody")
	if body == nil {
		return nil
	}
	for _, r := range body.FindElements(".//r") {
		if t := child(r, "t"); t == nil || strings.TrimSpace(t.Text()) == "" {
			continue
		}
		if rPr := child(r, "rPr"); rPr != nil && rPr.Space == "a" {
			return rPr.Copy()
		}
		return nil
	}
	return nil
}

// formatted reports whether run properties set a size, a weight or a colour.
func formatted(run *etree.Element) bool {
	if run == nil {
		return false
	}
	return plainAttr(run, "sz") != "" || plainAttr(run, "b") == "1" || child(run, "solidFill") != nil
}

// decorated reports whether a shape tree has visible shapes other than
// placeholders.
func decorated(tree *etree.Element) bool {
	for _, el := range tree.ChildElements() {
		switch el.Tag {
		case "nvGrpSpPr", "grpSpPr", "extLst":
		case "sp":
			if descend(el, "nvSpPr", "nvPr", "ph") == nil {
				return true
			}
		default:
			return true
		}
	}
	return false
}

// findHeadingStyle chooses the format most fixed headings of the layouts
// share (in the template: bold, red, 50 pt).
func (p *Package) findHeadingStyle() {
	counts := map[string]int{}
	byText := map[string]*etree.Element{}
	best := ""
	for _, l := range p.layouts {
		if l.heading == nil || !formatted(l.heading.run) {
			continue
		}
		key := runXML(l.heading.run, false, 0)
		counts[key]++
		byText[key] = l.heading.run
		if best == "" || counts[key] > counts[best] {
			best = key
		}
	}
	p.headingStyle = byText[best]
}

// SetHeading writes a heading in the format of the template's headings,
// centred: into the title placeholder, otherwise in place of the fixed
// heading of the layout, which is hidden. A layout with neither gets the text
// in its first box.
func (s *Slide) SetHeading(text string) error {
	if i := s.layout.TitleBox(); i >= 0 {
		box := s.layout.Boxes[i]
		style := box.sample
		if !formatted(style) {
			style = s.pkg.headingStyle
		}
		s.boxes[i] = slideBox{paragraphs: []Paragraph{{Text: text, Center: true}}, style: style, fontSize: headingSize(style, box.rect, text)}
		return nil
	}
	if h := s.layout.heading; h != nil {
		style := h.run
		if !formatted(style) {
			style = s.pkg.headingStyle
		}
		s.heading = &slideHeading{text: text, style: style, size: headingSize(style, h.rect, text)}
		return nil
	}
	return s.SetText(0, Lines(text))
}

// slideHeading replaces the fixed heading of the layout on one slide.
type slideHeading struct {
	text  string
	style *etree.Element
	size  int // points, 0 = style
}

// headingSize reduces the size of a heading that would not fit into one line
// of the width, down to half; 0 = the size of the style.
func headingSize(style *etree.Element, r rect, text string) int {
	if style == nil || r.CX == 0 {
		return 0
	}
	full := int(intAttr(style, "sz") / 100)
	if full == 0 {
		return 0
	}
	const charWidth = 0.52 // average width of a bold character / font size
	width := float64(r.CX)/12700 - 14.4
	length := float64(len([]rune(text)))
	for size := full; size > full/2; size -= 2 {
		if length*charWidth*float64(size) <= width {
			if size == full {
				return 0
			}
			return size
		}
	}
	return full / 2
}

// runXML writes run properties: those of style (nil = none) with the
// language of the program, italic and a size (points, 0 = style's).
func runXML(style *etree.Element, italic bool, size int) string {
	if style == nil {
		var b strings.Builder
		b.WriteString(`<a:rPr lang="de-DE"`)
		if italic {
			b.WriteString(` i="1"`)
		}
		if size > 0 {
			fmt.Fprintf(&b, ` sz="%d"`, size*100)
		}
		b.WriteString(`/>`)
		return b.String()
	}
	el := style.Copy()
	for _, key := range []string{"lang", "altLang", "dirty", "err", "noProof"} {
		el.RemoveAttr(key)
	}
	el.CreateAttr("lang", "de-DE")
	if italic {
		el.CreateAttr("i", "1")
	}
	if size > 0 {
		el.CreateAttr("sz", strconv.Itoa(size*100))
	}
	// Only DrawingML children: the slide declares no other prefixes.
	for _, c := range el.ChildElements() {
		if c.Space != "a" || c.Tag == "extLst" {
			el.RemoveChild(c)
		}
	}
	doc := etree.NewDocument()
	doc.SetRoot(el)
	var b bytes.Buffer
	_, _ = doc.WriteTo(&b) // a bytes.Buffer never fails
	return b.String()
}

// writeHeading writes the heading over the place of the layout's fixed one.
// When the layout shows other shapes as well, the old heading is covered
// with the background colour; otherwise the slide hides the layout's shapes.
func (s *Slide) writeHeading(b *bytes.Buffer, id int) {
	h := s.layout.heading
	fill := `<a:noFill/>`
	if s.layout.decorated {
		fill = `<a:solidFill><a:schemeClr val="bg1"/></a:solidFill>`
	}
	fmt.Fprintf(b, `<p:sp><p:nvSpPr><p:cNvPr id="%d" name="Überschrift"/><p:cNvSpPr txBox="1"/><p:nvPr/></p:nvSpPr>`, id)
	fmt.Fprintf(b, `<p:spPr><a:xfrm><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom>%s</p:spPr>`, h.rect.X, h.rect.Y, h.rect.CX, h.rect.CY, fill)
	fmt.Fprintf(b, `<p:txBody><a:bodyPr wrap="none" anchor="t"/><a:lstStyle/><a:p><a:pPr algn="ctr"/><a:r>%s<a:t>%s</a:t></a:r></a:p></p:txBody></p:sp>`,
		runXML(s.heading.style, false, s.heading.size), escape(s.heading.text))
}

// sampleParagraph returns the paragraph format of the sample text of a
// placeholder whose list style sets neither alignment nor bullets (then the
// layout looks as the sample does only through it); nil otherwise.
func sampleParagraph(sp *etree.Element) *etree.Element {
	body := child(sp, "txBody")
	if body == nil {
		return nil
	}
	if lvl1 := descend(body, "lstStyle", "lvl1pPr"); lvl1 != nil {
		if plainAttr(lvl1, "algn") != "" {
			return nil
		}
		for _, c := range lvl1.ChildElements() {
			if strings.HasPrefix(c.Tag, "bu") {
				return nil
			}
		}
	}
	p := child(body, "p")
	if p == nil {
		return nil
	}
	pPr := child(p, "pPr")
	if pPr == nil || pPr.Space != "a" {
		return nil
	}
	// Only a format that changes something: not just lvl="0".
	if len(pPr.ChildElements()) == 0 && !slices.ContainsFunc(pPr.Attr, func(a etree.Attr) bool { return a.Key != "lvl" }) {
		return nil
	}
	return pPr.Copy()
}

// basedParagraph writes the paragraph format base changed by the settings
// of para: alignment, hanging indent and tabs.
func basedParagraph(para Paragraph, base *etree.Element) string {
	el := base.Copy()
	for _, c := range el.ChildElements() {
		if c.Space != "a" || c.Tag == "extLst" {
			el.RemoveChild(c)
		}
	}
	switch {
	case para.Right:
		el.CreateAttr("algn", "r")
	case para.Center:
		el.CreateAttr("algn", "ctr")
	}
	if para.Hanging > 0 {
		el.CreateAttr("marL", strconv.FormatInt(para.Hanging, 10))
		el.CreateAttr("indent", strconv.FormatInt(-para.Hanging, 10))
	}
	if len(para.Tabs) > 0 {
		tabs := etree.NewElement("a:tabLst")
		for _, t := range para.Tabs {
			align := "l"
			if t.Right {
				align = "r"
			}
			tab := tabs.CreateElement("a:tab")
			tab.CreateAttr("pos", strconv.FormatInt(t.Pos, 10))
			tab.CreateAttr("algn", align)
		}
		// In its place in the order of the schema: before defRPr.
		if old := child(el, "tabLst"); old != nil {
			el.InsertChildAt(old.Index(), tabs)
			el.RemoveChild(old)
		} else if def := child(el, "defRPr"); def != nil {
			el.InsertChildAt(def.Index(), tabs)
		} else {
			el.AddChild(tabs)
		}
	}
	doc := etree.NewDocument()
	doc.SetRoot(el)
	var b bytes.Buffer
	_, _ = doc.WriteTo(&b) // a bytes.Buffer never fails
	return b.String()
}
