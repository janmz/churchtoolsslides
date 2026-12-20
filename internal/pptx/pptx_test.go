package pptx

import (
	"fmt"
	"strings"
	"testing"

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
	if size := box.fittingSize(Lines(strings.Repeat("Wort ", 20), "Stelle")); size != 0 {
		t.Errorf("100 characters reduced to %d", size)
	}
	long := box.fittingSize(Lines(strings.Repeat("Wort ", 50), "Stelle"))
	if long < 18 || long >= 36 {
		t.Errorf("250 characters: %d", long)
	}
	flat := LayoutBox{hasRect: true, fontSize: 3600, rect: rect{CX: 7059687, CY: 540000}}
	if size := flat.fittingSize(Lines("42, 279, 299")); size != 0 {
		t.Errorf("single line reduced to %d", size)
	}
	if size := box.fittingSize(Lines(strings.Repeat("Wort ", 2000))); size != 18 {
		t.Errorf("minimum = %d", size)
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
