package pptx

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"regexp"
	"strings"
	"testing"

	"github.com/beevik/etree"

	"github.com/janmz/churchtools-slides/internal/pptx/pptxtest"
)

func open(t *testing.T, data []byte) *Package {
	t.Helper()
	p, err := Open(data)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func template(t *testing.T) *Package {
	t.Helper()
	p := open(t, pptxtest.File(pptxtest.Options{Template: true, Theme: "T", Picture: "muster", Slides: []string{"Muster A", "Muster B"}}))
	p.RemoveSlides()
	return p
}

// reopen saves, opens again and checks the integrity of the file.
func reopen(t *testing.T, p *Package) *Package {
	t.Helper()
	data, err := p.Save()
	if err != nil {
		t.Fatal(err)
	}
	saved := open(t, data)
	ids := map[string]bool{}
	for _, master := range saved.masterParts() {
		doc, err := parseXML(saved.parts[master])
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range child(doc.Root(), "sldLayoutIdLst").ChildElements() {
			if id := plainAttr(l, "id"); ids[id] {
				t.Errorf("layout ID %s used twice", id)
			} else {
				ids[id] = true
			}
		}
	}
	for _, m := range child(saved.pres.Root(), "sldMasterIdLst").ChildElements() {
		if id := plainAttr(m, "id"); ids[id] {
			t.Errorf("master ID %s used twice", id)
		} else {
			ids[id] = true
		}
	}
	for name := range saved.parts {
		if name != contentTypesPart && saved.contentType(name) == "" {
			t.Errorf("%s has no content type", name)
		}
		if strings.HasSuffix(name, ".rels") {
			continue
		}
		rels, err := saved.readRels(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range rels {
			if _, ok := saved.parts[resolveTarget(name, r.Target)]; !ok {
				t.Errorf("%s refers to missing %s", name, r.Target)
			}
		}
	}
	return saved
}

func slideXML(p *Package, index int) string { return string(p.parts[p.slideParts()[index]]) }

func TestSlidesFromLayouts(t *testing.T) {
	p := template(t)
	names := []string{}
	for _, l := range p.Layouts() {
		names = append(names, l.Name)
	}
	if strings.Join(names, "|") != strings.Join(pptxtest.LayoutNames, "|") {
		t.Fatalf("layouts = %v", names)
	}
	if n := len(p.Layouts()[2].Boxes); n != 1 {
		t.Fatalf("slide number counted as text box: %d", n)
	}
	s, err := p.AddSlide(p.Layouts()[1])
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetText(0, Lines("Lied <5> & \"mehr\"\x00", "Strophen\t1-3")); err != nil {
		t.Fatal(err)
	}
	if err := s.SetText(2, nil); err == nil {
		t.Error("third box accepted")
	}
	saved := reopen(t, p)
	if saved.SlideCount() != 1 || saved.contentType(saved.presPart) != ctPresentation {
		t.Fatalf("slides = %d, type %s", saved.SlideCount(), saved.contentType(saved.presPart))
	}
	doc, err := parseXML([]byte(slideXML(saved, 0)))
	if err != nil {
		t.Fatal(err)
	}
	var texts []string
	for _, el := range doc.FindElements("//t") {
		texts = append(texts, el.Text())
	}
	if got := strings.Join(texts, "|"); got != "Lied <5> & \"mehr\"|Strophen\t1-3" {
		t.Errorf("texts = %q", got)
	}
	for name := range saved.parts {
		if strings.Contains(name, "notesSlide") || strings.Contains(name, "media") || strings.Contains(name, "docProps") || name == "ppt/slides/slide2.xml" {
			t.Errorf("part of the sample slides left: %s", name)
		}
	}
	if strings.Contains(string(saved.parts[saved.presPart]), "sectionLst") {
		t.Error("section list left")
	}
}

func TestParagraphFormat(t *testing.T) {
	p := template(t)
	s, err := p.AddSlide(p.Layouts()[1])
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetText(0, []Paragraph{{Text: "Spruch"}, {Text: "Philipper 4, 4", Right: true, Italic: true}}); err != nil {
		t.Fatal(err)
	}
	xml := slideXML(reopen(t, p), 0)
	plain, reference := strings.Index(xml, ">Spruch<"), strings.Index(xml, ">Philipper 4, 4<")
	italic := strings.Index(xml, `i="1"`)
	if plain < 0 || reference < 0 || italic < plain || italic > reference || strings.Count(xml, `i="1"`) != 1 || strings.Count(xml, `algn="r"`) != 1 {
		t.Errorf("format of the paragraphs:\n%s", xml)
	}

	// Hanging indent, tab stops and columns.
	s, err = p.AddSlide(p.Layouts()[1])
	if err != nil {
		t.Fatal(err)
	}
	tabs := []Tab{{Pos: 5 * EMUPerCM, Right: true}, {Pos: 5.5 * EMUPerCM}}
	if err := s.SetText(0, []Paragraph{{Text: "\tSo 20.12.\tPerson A", Hanging: 5.5 * EMUPerCM, Tabs: tabs}}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetColumns(0, 2); err != nil {
		t.Fatal(err)
	}
	xml = slideXML(reopen(t, p), 1)
	for _, want := range []string{`numCol="2"`, `marL="1980000" indent="-1980000"`, `<a:tab pos="1800000" algn="r"/><a:tab pos="1980000" algn="l"/>`} {
		if !strings.Contains(xml, want) {
			t.Errorf("missing %s:\n%s", want, xml)
		}
	}
	if err := s.SetColumns(9, 2); err == nil {
		t.Error("columns of a missing box accepted")
	}
}

func TestHideLabel(t *testing.T) {
	p := template(t)
	s, _ := p.AddSlide(p.Layouts()[0])
	if err := s.HideLabel(1); err != nil {
		t.Fatal(err)
	}
	// From the left edge to the old right edge, over label and box.
	want := `<a:off x="0" y="4516244"/><a:ext cx="8999998" cy="595756"/></a:xfrm><a:solidFill>`
	if xml := slideXML(reopen(t, p), 0); !strings.Contains(xml, want) {
		t.Errorf("cover missing:\n%s", xml)
	}
	// Layout without label: nothing is covered.
	s, _ = p.AddSlide(p.Layouts()[1])
	if err := s.HideLabel(1); err != nil || s.boxes[1].cover != nil {
		t.Errorf("cover = %v, %v", s.boxes[1].cover, err)
	}
}

func TestAppendOneSlide(t *testing.T) {
	// A stored presentation made from the same template.
	stored := template(t)
	for i, layout := range []int{1, 2, 1} {
		s, err := stored.AddSlide(stored.Layouts()[layout])
		if err == nil {
			err = s.SetText(0, Lines(fmt.Sprintf("Text %d", i)))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	src := reopen(t, stored)
	if got := strings.Join(src.SlideLayouts(), "|"); got != "Lied Gesangbuch|Lesung|Lied Gesangbuch" {
		t.Errorf("layouts of the slides: %s", got)
	}
	p := template(t)
	if err := p.AppendSlide(src, 1); err != nil {
		t.Fatal(err)
	}
	if err := p.AppendSlide(src, 3); err == nil {
		t.Error("slide 4 of 3 copied")
	}
	saved := reopen(t, p)
	if saved.SlideCount() != 1 || !strings.Contains(slideXML(saved, 0), "Text 1") || len(saved.masterParts()) != 1 {
		t.Errorf("slides %d, masters %d:\n%s", saved.SlideCount(), len(saved.masterParts()), slideXML(saved, 0))
	}
	if got := saved.SlideLayouts(); len(got) != 1 || got[0] != "Lesung" {
		t.Errorf("layout of the copy: %v", got)
	}
}

func TestAppendKeepsDesignWithoutDuplicates(t *testing.T) {
	p := template(t)
	if _, err := p.AddSlide(p.Layouts()[3]); err != nil {
		t.Fatal(err)
	}
	same := pptxtest.File(pptxtest.Options{Theme: "T", Picture: "bild", Slides: []string{"Vers 1", "Vers 2"}})
	other := pptxtest.File(pptxtest.Options{Theme: "Anders", Picture: "bild", Slides: []string{"Fremd"}})
	for _, file := range [][]byte{same, other, other, same} {
		if _, err := p.Append(open(t, file)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := p.AddSlide(p.Layouts()[3]); err != nil {
		t.Fatal(err)
	}
	saved := reopen(t, p)
	if saved.SlideCount() != 8 {
		t.Fatalf("slides = %d", saved.SlideCount())
	}
	for i, want := range []string{"", "Vers 1", "Vers 2", "Fremd", "Fremd", "Vers 1", "Vers 2", ""} {
		if !strings.Contains(slideXML(saved, i), want) {
			t.Errorf("slide %d: %q missing", i+1, want)
		}
	}
	if n := len(saved.masterParts()); n != 2 {
		t.Errorf("masters = %d, want 2", n)
	}
	media, notes := 0, 0
	for name := range saved.parts {
		if isMedia(name) {
			media++
		}
		if strings.Contains(name, "notesSlide") {
			notes++
		}
	}
	if media != 1 || notes != 0 {
		t.Errorf("media = %d, notes = %d", media, notes)
	}
}

func TestActiveContentIsRefused(t *testing.T) {
	const rel = `<Relationship Id="rId9" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/%s" Target="%s" TargetMode="%s"/>`
	for _, tt := range []struct {
		kind, target, mode string
		ok                 bool
	}{
		{"hyperlink", "https://example.org/", "External", true},
		{"hyperlink", "file://example.org/a", "External", false},
		{"image", "https://example.org/a.png", "External", false},
		{"oleObject", "../media/image1.png", "Internal", false},
		{"package", "../media/image1.png", "Internal", false},
	} {
		file := pptxtest.File(pptxtest.Options{Slides: []string{"A"}, ExtraRel: fmt.Sprintf(rel, tt.kind, tt.target, tt.mode)})
		if _, err := template(t).Append(open(t, file)); (err == nil) != tt.ok {
			t.Errorf("%s %s: %v", tt.kind, tt.target, err)
		}
	}
}

func TestOpenRejectsManipulatedFiles(t *testing.T) {
	for _, name := range []string{"../x.xml", "ppt/../../x", `ppt\x`, "C:/x", "ppt/media/image1.png"} {
		if _, err := Open(pptxtest.File(pptxtest.Options{ExtraPart: name})); err == nil {
			t.Errorf("%q accepted", name)
		}
	}
	if _, err := parseXML(make([]byte, maxXMLBytes+1)); err == nil {
		t.Error("huge XML accepted")
	}
	// Many parts share the limit.
	p := &Package{parts: map[string][]byte{}, parsed: map[string]bool{}}
	var err error
	for i := range 5 {
		name := fmt.Sprint(i)
		p.parts[name] = []byte("<a>" + strings.Repeat(" ", maxXMLBytes/4) + "</a>")
		for range 2 { // reading again does not count
			if _, err = p.parsePart(name); err != nil && i < 3 {
				t.Fatal(i, err)
			}
		}
	}
	if err == nil {
		t.Error("huge XML in several parts accepted")
	}
}

func TestFittingSize(t *testing.T) {
	box := LayoutBox{hasRect: true, fontSize: 3600, rect: rect{CX: 8640000, CY: 2731421}}
	if size := box.fittingSize(Lines(strings.Repeat("Wort ", 20), "Stelle"), 0); size != 0 {
		t.Errorf("100 characters reduced to %d", size)
	}
	long := box.fittingSize(Lines(strings.Repeat("Wort ", 50), "Stelle"), 0)
	if long < 18 || long >= 36 {
		t.Errorf("250 characters: %d", long)
	}
	flat := LayoutBox{hasRect: true, fontSize: 3600, rect: rect{CX: 7059687, CY: 540000}}
	if size := flat.fittingSize(Lines("42, 279, 299"), 0); size != 0 {
		t.Errorf("single line reduced to %d", size)
	}
	if size := box.fittingSize(Lines(strings.Repeat("Wort ", 2000)), 0); size != 18 {
		t.Errorf("minimum = %d", size)
	}
	// Two columns hold more lines of short text.
	names := Lines(strings.Split(strings.Repeat("So 20.12. Person,", 12), ",")...)
	if one, two := box.fittingSize(names, 0), box.fittingSize(names, 2); one == 0 || two != 0 && two <= one {
		t.Errorf("one column %d, two columns %d", one, two)
	}
}

func TestOpenRejectsOtherFiles(t *testing.T) {
	for _, data := range [][]byte{nil, []byte("text"), {0xd0, 0xcf, 0x11, 0xe0}} {
		if _, err := Open(data); err == nil {
			t.Errorf("%q accepted", data)
		}
	}
}

func TestTargets(t *testing.T) {
	for _, tt := range [][3]string{
		{"ppt/slides/slide1.xml", "../media/a.png", "ppt/media/a.png"},
		{"ppt/presentation.xml", "slides/slide1.xml", "ppt/slides/slide1.xml"},
		{"ppt/slides/slide1.xml", "slide2.xml", "ppt/slides/slide2.xml"},
	} {
		if got := resolveTarget(tt[0], tt[1]); got != tt[2] {
			t.Errorf("resolve: %s", got)
		}
		if got := relativeTarget(tt[0], tt[2]); got != tt[1] {
			t.Errorf("relative: %s", got)
		}
	}
	if got := resolveTarget("ppt/slides/slide1.xml", "/ppt/media/a.png"); got != "ppt/media/a.png" {
		t.Errorf("absolute: %s", got)
	}
}

func TestMacroTemplate(t *testing.T) {
	p := open(t, pptxtest.File(pptxtest.Options{Macros: true, Slides: []string{"Muster"}}))
	if !p.Macros || len(p.Layouts()) == 0 {
		t.Fatalf("macros = %v, layouts = %d", p.Macros, len(p.Layouts()))
	}
	saved := reopen(t, p)
	if saved.Macros || saved.contentType(saved.presPart) != ctPresentation {
		t.Errorf("result is not a presentation without macros: %s", saved.contentType(saved.presPart))
	}
	for name := range saved.parts {
		if strings.Contains(name, "vbaProject") || strings.HasPrefix(name, "customUI/") {
			t.Errorf("%s still in the result", name)
		}
	}
	types := string(saved.parts[contentTypesPart])
	if strings.Contains(types, "vbaProject") {
		t.Errorf("content types still name macros: %s", types)
	}
	for _, rels := range []string{"_rels/.rels", "ppt/_rels/presentation.xml.rels"} {
		if content := string(saved.parts[rels]); strings.Contains(content, "vbaProject") || strings.Contains(content, "extensibility") {
			t.Errorf("%s: %s", rels, content)
		}
	}
}

func TestMacroPresentationRefused(t *testing.T) {
	file := pptxtest.File(pptxtest.Options{Slides: []string{"A"}})
	src, err := zip.NewReader(bytes.NewReader(file), int64(len(file)))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range src.File {
		r, _ := f.Open()
		content, _ := io.ReadAll(r)
		if f.Name == contentTypesPart {
			content = bytes.Replace(content, []byte(ctPresentation), []byte("application/vnd.ms-powerpoint.presentation.macroEnabled.main+xml"), 1)
		}
		w, _ := zw.Create(f.Name)
		_, _ = w.Write(content)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(buf.Bytes()); err == nil || !strings.Contains(err.Error(), "Makros") {
		t.Errorf("err = %v", err)
	}
}

func TestCheckSlideImport(t *testing.T) {
	const ole = `<Relationship Id="rId9" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/oleObject" Target="../media/image1.png"/>`
	src := open(t, pptxtest.File(pptxtest.Options{Slides: []string{"A", "B"}, ExtraRel: ole}))
	// Only the first slide holds the object.
	const second = "ppt/slides/_rels/slide2.xml.rels"
	src.parts[second] = bytes.Replace(src.parts[second], []byte(ole), nil, 1)
	if src.CheckImport() == nil || src.CheckSlideImport(0) == nil || src.CheckSlideImport(2) == nil {
		t.Error("object or missing slide accepted")
	}
	if err := src.CheckSlideImport(1); err != nil {
		t.Fatal(err)
	}
	p := template(t)
	if p.AppendSlide(src, 0) == nil {
		t.Error("slide with object copied")
	}
	if err := p.AppendSlide(src, 1); err != nil {
		t.Fatal(err)
	}
	if saved := reopen(t, p); saved.SlideCount() != 1 || !strings.Contains(slideXML(saved, 0), ">B<") {
		t.Errorf("copy: %d slides", saved.SlideCount())
	}
}

func TestOpenOutline(t *testing.T) {
	data := pptxtest.File(pptxtest.Options{Slides: []string{"A", "B"}})
	p, err := OpenOutline(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if p.SlideCount() != 2 || len(p.SlideLayouts()) != 2 || p.SlideLayouts()[0] == "" || p.CheckSlideImport(1) != nil {
		t.Errorf("outline: %d slides, layouts %v", p.SlideCount(), p.SlideLayouts())
	}
	if p.parts["ppt/media/image1.png"] != nil {
		t.Error("picture read")
	}
	if _, err := p.Save(); err == nil {
		t.Error("outline saved")
	}
	if template(t).AppendSlide(p, 0) == nil {
		t.Error("slide copied from an outline")
	}
}

func TestParallelTexts(t *testing.T) {
	p := template(t)
	s, err := p.AddSlide(p.Layouts()[1])
	if err != nil {
		t.Fatal(err)
	}
	long := strings.Repeat("Ein langer deutscher Text ", 12)
	if err := s.SetParallel(0, [][]Paragraph{Lines(long), Lines("Short English text")}); err != nil {
		t.Fatal(err)
	}
	xml := slideXML(reopen(t, p), 0)
	box := p.layouts[1].Boxes[0].rect
	width := (box.CX - columnGap) / 2
	for _, want := range []string{
		fmt.Sprintf(`<a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/>`, box.X, box.Y, width, box.CY),
		fmt.Sprintf(`<a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/>`, box.X+width+columnGap, box.Y, width, box.CY),
		">Short English text<",
	} {
		if !strings.Contains(xml, want) {
			t.Errorf("missing %s:\n%s", want, xml)
		}
	}
	// Both texts in the smaller size the long one needs.
	sizes := regexp.MustCompile(`sz="(\d+)"`).FindAllStringSubmatch(xml, -1)
	if len(sizes) != 2 || sizes[0][1] != sizes[1][1] || sizes[0][1] == "3600" {
		t.Errorf("font sizes %v:\n%s", sizes, xml)
	}
	if strings.Count(xml, "<p:sp>") != len(p.layouts[1].Boxes)+1 {
		t.Errorf("shapes:\n%s", xml)
	}
	if err := s.SetParallel(7, nil); err == nil {
		t.Error("missing box accepted")
	}
}

func TestBackground(t *testing.T) {
	p := template(t)
	s, _ := p.AddSlide(p.Layouts()[1])
	if err := s.SetBackground([]byte("kein Bild")); err == nil {
		t.Error("no picture accepted")
	}
	png := append([]byte("\x89PNG\r\n\x1a\n"), "Bilddaten"...)
	if err := s.SetBackground(png); err != nil {
		t.Fatal(err)
	}
	saved := reopen(t, p)
	xml := slideXML(saved, 0)
	if !strings.Contains(xml, `<p:cSld><p:bg><p:bgPr><a:blipFill dpi="0" rotWithShape="1"><a:blip r:embed="rId2"/>`) {
		t.Errorf("background missing:\n%s", xml)
	}
	rels, err := saved.readRels(saved.slideParts()[0])
	if err != nil {
		t.Fatal(err)
	}
	r, ok := findRel(rels, "rId2")
	media := resolveTarget(saved.slideParts()[0], r.Target)
	if !ok || r.Type != relImage || string(saved.parts[media]) != string(png) || saved.contentType(media) != "image/png" {
		t.Errorf("picture part %v %q %q", r, media, saved.contentType(media))
	}
}

func TestHeading(t *testing.T) {
	p := template(t)
	red := `b="1" lang="de-DE"><a:solidFill><a:srgbClr val="D20B37"/></a:solidFill>`
	// Title placeholder without its own format: centred in the format of the
	// fixed headings.
	s, _ := p.AddSlide(p.Layouts()[5])
	if err := s.SetHeading("Losungen"); err != nil {
		t.Fatal(err)
	}
	// Fixed heading: hidden with the layout's shapes, the new one in its place.
	s, _ = p.AddSlide(p.Layouts()[3])
	if err := s.SetHeading("Jeremia 41, 10"); err != nil {
		t.Fatal(err)
	}
	s, _ = p.AddSlide(p.Layouts()[3])
	if err := s.SetHeading(strings.Repeat("Ein sehr langer Titel ", 3)); err != nil {
		t.Fatal(err)
	}
	// Neither: the text goes into the first box.
	s, _ = p.AddSlide(p.Layouts()[1])
	if err := s.SetHeading("Ohne Titel"); err != nil {
		t.Fatal(err)
	}
	saved := reopen(t, p)

	title := regexp.MustCompile(`<p:ph type="title"/>.*?</p:sp>`).FindString(slideXML(saved, 0))
	for _, want := range []string{`<a:pPr algn="ctr"/>`, `lang="de-DE"`, `sz="5000"`, red, ">Losungen<"} {
		if !strings.Contains(title, want) {
			t.Errorf("title box: missing %s:\n%s", want, title)
		}
	}
	xml := slideXML(saved, 1)
	for _, want := range []string{`showMasterSp="0"`, `name="Überschrift"`, `<a:off x="0" y="-90000"/><a:ext cx="9144000" cy="864000"/>`, `<a:noFill/>`, `<a:pPr algn="ctr"/>`, red, ">Jeremia 41, 10<"} {
		if !strings.Contains(xml, want) {
			t.Errorf("heading: missing %s:\n%s", want, xml)
		}
	}
	if strings.Contains(xml, "dirty") {
		t.Errorf("editing marks copied:\n%s", xml)
	}
	if xml := slideXML(saved, 2); strings.Contains(xml, `sz="5000"`) || !strings.Contains(xml, `sz="`) {
		t.Errorf("long heading not smaller:\n%s", xml)
	}
	if xml := slideXML(saved, 3); !strings.Contains(xml, ">Ohne Titel<") || strings.Contains(xml, "Überschrift") {
		t.Errorf("text not in the first box:\n%s", xml)
	}

	// A master with its own shapes stays visible; the old heading is covered.
	p = open(t, pptxtest.File(pptxtest.Options{Template: true, Decorated: true}))
	s, _ = p.AddSlide(p.Layouts()[3])
	if err := s.SetHeading("Jeremia 41, 10"); err != nil {
		t.Fatal(err)
	}
	xml = slideXML(reopen(t, p), 0)
	if strings.Contains(xml, "showMasterSp") || !strings.Contains(xml, `<a:solidFill><a:schemeClr val="bg1"/></a:solidFill></p:spPr>`) {
		t.Errorf("decorated layout:\n%s", xml)
	}
}

// A layout box formatted only by its sample paragraph ("Kollektenlied" of the
// real template): the text gets that format instead of the master's bullets.
func TestSampleParagraphFormat(t *testing.T) {
	shape := func(lvl1 string) *etree.Element {
		doc, err := parseXML([]byte(`<p:sp xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"><p:txBody><a:bodyPr/><a:lstStyle>` + lvl1 +
			`</a:lstStyle><a:p><a:pPr marL="228600" indent="0" algn="ctr"><a:spcBef><a:spcPts val="751"/></a:spcBef><a:buNone/><a:tabLst><a:tab pos="0" algn="l"/></a:tabLst><a:defRPr/><a:extLst/></a:pPr><a:r><a:t>Titel</a:t></a:r></a:p></p:txBody></p:sp>`))
		if err != nil {
			t.Fatal(err)
		}
		return doc.Root()
	}
	if sampleParagraph(shape(`<a:lvl1pPr algn="ctr"/>`)) != nil || sampleParagraph(shape(`<a:lvl1pPr><a:buNone/></a:lvl1pPr>`)) != nil {
		t.Error("format of the list style replaced")
	}
	base := sampleParagraph(shape(`<a:lvl1pPr><a:defRPr sz="4800"/></a:lvl1pPr>`))
	if base == nil {
		t.Fatal("sample format not found")
	}
	p := template(t)
	p.layouts[1].Boxes[1].paragraph = base
	s, _ := p.AddSlide(p.Layouts()[1])
	if err := s.SetText(1, []Paragraph{{Text: "Komm her"}, {Text: "Links", Right: true, Hanging: 100, Tabs: []Tab{{Pos: 50, Right: true}}}}); err != nil {
		t.Fatal(err)
	}
	xml := slideXML(reopen(t, p), 0)
	for _, want := range []string{
		`<a:p><a:pPr marL="228600" indent="0" algn="ctr"><a:spcBef><a:spcPts val="751"/></a:spcBef><a:buNone/><a:tabLst><a:tab pos="0" algn="l"/></a:tabLst><a:defRPr/></a:pPr><a:r>`,
		`<a:pPr marL="100" indent="-100" algn="r"><a:spcBef><a:spcPts val="751"/></a:spcBef><a:buNone/><a:tabLst><a:tab pos="50" algn="r"/></a:tabLst><a:defRPr/></a:pPr>`,
	} {
		if !strings.Contains(xml, want) {
			t.Errorf("missing %s:\n%s", want, xml)
		}
	}
	// The other box keeps the format of its list style.
	if strings.Count(xml, "<a:pPr") != 2 {
		t.Errorf("paragraph formats:\n%s", xml)
	}
}
