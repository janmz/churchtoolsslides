// Package pptx reads a PowerPoint template, creates slides from its layouts
// and appends the slides of other presentations. It works directly on the
// Open XML parts, so PowerPoint is not needed.
package pptx

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"path"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/beevik/etree"
)

// Limits against damaged or hostile files (zip bombs).
const (
	maxParts     = 20000
	maxFileBytes = 600 << 20 // all parts together, unpacked
	maxXMLBytes  = 16 << 20  // all parsed parts together; the XML trees need about 30 times as much
)

const (
	contentTypesPart = "[Content_Types].xml"
	rootRelsPart     = "_rels/.rels"

	ctRels          = "application/vnd.openxmlformats-package.relationships+xml"
	ctPresentation  = "application/vnd.openxmlformats-officedocument.presentationml.presentation.main+xml"
	ctTemplate      = "application/vnd.openxmlformats-officedocument.presentationml.template.main+xml"
	ctSlideshow     = "application/vnd.openxmlformats-officedocument.presentationml.slideshow.main+xml"
	ctMacroTemplate = "application/vnd.ms-powerpoint.template.macroEnabled.main+xml"
	ctSlide         = "application/vnd.openxmlformats-officedocument.presentationml.slide+xml"
	ctMaster        = "application/vnd.openxmlformats-officedocument.presentationml.slideMaster+xml"

	nsA    = "http://schemas.openxmlformats.org/drawingml/2006/main"
	nsP    = "http://schemas.openxmlformats.org/presentationml/2006/main"
	nsR    = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	nsRels = "http://schemas.openxmlformats.org/package/2006/relationships"
	nsCT   = "http://schemas.openxmlformats.org/package/2006/content-types"

	relSlide  = nsR + "/slide"
	relLayout = nsR + "/slideLayout"
	relMaster = nsR + "/slideMaster"
	relImage  = nsR + "/image"
)

// Package is an opened presentation.
type Package struct {
	parts     map[string][]byte
	parsed    map[string]bool // parts counted in xmlBytes
	xmlBytes  int
	defaults  map[string]string // extension → content type
	overrides map[string]string // part name → content type
	presPart  string
	pres      *etree.Document
	presRels  []relationship
	// Macros is true for a template with macros (.potm); they are never
	// written to the result.
	Macros  bool
	layouts []*Layout
	slides  []*Slide // created slides, rendered by Save
	// headingStyle is the format of the fixed headings of the layouts.
	headingStyle *etree.Element

	mediaByHash map[[32]byte]string // filled on the first import
	masters     []masterPrint       // known masters, to avoid duplicates
	outline     bool                // only the XML parts were read (OpenOutline)
}

// relationship is one entry of a .rels part.
type relationship struct {
	ID, Type, Target string
	External         bool
}

// Open reads a .pptx, .potx, .potm or .ppsx file from memory.
func Open(data []byte) (*Package, error) {
	return openZip(bytes.NewReader(data), int64(len(data)), false)
}

// OpenOutline reads only the XML parts of a presentation, without pictures and
// media, e.g. from a file on a network drive: enough for SlideLayouts and
// CheckSlideImport, but such a package can neither be saved nor copied from.
func OpenOutline(r io.ReaderAt, size int64) (*Package, error) { return openZip(r, size, true) }

func openZip(r io.ReaderAt, size int64, outline bool) (*Package, error) {
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return nil, errors.New("keine PowerPoint-Datei im Format .pptx/.potx (alte .ppt-Dateien bitte in PowerPoint als .pptx speichern)")
	}
	if len(zr.File) > maxParts {
		return nil, errors.New("PowerPoint-Datei enthält zu viele Bestandteile")
	}
	p := &Package{parts: map[string][]byte{}, parsed: map[string]bool{}, defaults: map[string]string{}, overrides: map[string]string{}, outline: outline}
	remaining := int64(maxFileBytes)
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, "/") {
			continue
		}
		name := strings.TrimPrefix(f.Name, "/")
		if _, duplicate := p.parts[name]; duplicate || !validPartName(name) {
			return nil, fmt.Errorf("PowerPoint-Datei beschädigt: unzulässiger Bestandteil %q", f.Name)
		}
		if outline && !strings.HasSuffix(name, ".xml") && !strings.HasSuffix(name, ".rels") {
			p.parts[name] = nil // known, not read
			continue
		}
		content, err := readZipFile(f, remaining)
		if err != nil {
			return nil, fmt.Errorf("PowerPoint-Datei nicht lesbar (%q): %w", f.Name, err)
		}
		remaining -= int64(len(content))
		p.parts[name] = content
	}
	if err := p.readContentTypes(); err != nil {
		return nil, err
	}
	if err := p.readPresentation(); err != nil {
		return nil, err
	}
	if err := p.readLayouts(); err != nil {
		return nil, err
	}
	return p, nil
}

// validPartName rejects names that could leave the directory when the file is
// unpacked by other tools.
func validPartName(name string) bool {
	return path.Clean(name) == name && !strings.HasPrefix(name, "../") && name != ".." &&
		!strings.ContainsAny(name, "\\:") && !strings.ContainsFunc(name, unicode.IsControl)
}

// parsePart parses a part; all parts of a file share one size limit.
func (p *Package) parsePart(name string) (*etree.Document, error) {
	data := p.parts[name]
	if !p.parsed[name] {
		p.parsed[name] = true
		p.xmlBytes += len(data)
	}
	if p.xmlBytes > maxXMLBytes {
		return nil, errors.New("PowerPoint-Datei enthält zu viel XML")
	}
	return parseXML(data)
}

func readZipFile(f *zip.File, limit int64) ([]byte, error) {
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	content, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(content)) > limit {
		return nil, errors.New("entpackt zu groß")
	}
	return content, nil
}

func (p *Package) readContentTypes() error {
	doc, err := p.parsePart(contentTypesPart)
	if err != nil {
		return fmt.Errorf("inhaltsverzeichnis der PowerPoint-Datei unlesbar: %w", err)
	}
	for _, el := range doc.Root().ChildElements() {
		ct := plainAttr(el, "ContentType")
		switch el.Tag {
		case "Default":
			p.defaults[strings.ToLower(plainAttr(el, "Extension"))] = ct
		case "Override":
			p.overrides[strings.TrimPrefix(plainAttr(el, "PartName"), "/")] = ct
		}
	}
	return nil
}

func (p *Package) readPresentation() error {
	rootRels, err := p.readRels("")
	if err != nil {
		return err
	}
	for _, r := range rootRels {
		if strings.HasSuffix(r.Type, "/officeDocument") {
			p.presPart = resolveTarget("", r.Target)
		}
	}
	switch ct := p.contentType(p.presPart); {
	case ct == ctPresentation, ct == ctTemplate, ct == ctSlideshow:
	case ct == ctMacroTemplate:
		p.Macros = true
	case strings.Contains(ct, "macroEnabled"):
		return errors.New("PowerPoint-Dateien mit Makros werden nur als Vorlage (.potm) unterstützt (bitte als .pptx/.potx speichern)")
	default:
		return errors.New("datei ist keine PowerPoint-Präsentation")
	}
	if p.pres, err = p.parsePart(p.presPart); err != nil {
		return fmt.Errorf("präsentation unlesbar: %w", err)
	}
	p.presRels, err = p.readRels(p.presPart)
	return err
}

// contentType returns the content type of a part.
func (p *Package) contentType(part string) string {
	if ct, ok := p.overrides[part]; ok {
		return ct
	}
	return p.defaults[extension(part)]
}

func extension(part string) string {
	return strings.ToLower(strings.TrimPrefix(path.Ext(part), "."))
}

// setContentType registers the type of a new part.
func (p *Package) setContentType(part, ct string) {
	if ct != "" && p.defaults[extension(part)] != ct {
		p.overrides[part] = ct
	}
}

// relsPart names the relationship part of a part ("" = package root).
func relsPart(part string) string {
	if part == "" {
		return rootRelsPart
	}
	return path.Join(path.Dir(part), "_rels", path.Base(part)+".rels")
}

func (p *Package) readRels(part string) ([]relationship, error) {
	if _, ok := p.parts[relsPart(part)]; !ok {
		return nil, nil
	}
	doc, err := p.parsePart(relsPart(part))
	if err != nil {
		return nil, fmt.Errorf("verknüpfungen von %s unlesbar: %w", part, err)
	}
	var rels []relationship
	for _, el := range doc.Root().ChildElements() {
		rels = append(rels, relationship{
			ID: plainAttr(el, "Id"), Type: plainAttr(el, "Type"), Target: plainAttr(el, "Target"),
			External: plainAttr(el, "TargetMode") == "External",
		})
	}
	return rels, nil
}

func (p *Package) writeRels(part string, rels []relationship) error {
	doc := newXML()
	root := doc.CreateElement("Relationships")
	root.CreateAttr("xmlns", nsRels)
	for _, r := range rels {
		el := root.CreateElement("Relationship")
		el.CreateAttr("Id", r.ID)
		el.CreateAttr("Type", r.Type)
		el.CreateAttr("Target", r.Target)
		if r.External {
			el.CreateAttr("TargetMode", "External")
		}
	}
	data, err := doc.WriteToBytes()
	if err != nil {
		return err
	}
	p.parts[relsPart(part)] = data
	return nil
}

// resolveTarget converts a relationship target to a part name.
func resolveTarget(source, target string) string {
	if i := strings.IndexByte(target, '#'); i >= 0 {
		target = target[:i]
	}
	if strings.HasPrefix(target, "/") {
		return strings.TrimPrefix(path.Clean(target), "/")
	}
	return path.Join(path.Dir(source), target)
}

// relativeTarget is the reverse of resolveTarget.
func relativeTarget(source, part string) string {
	from := strings.Split(path.Dir(source), "/")
	to := strings.Split(part, "/")
	i := 0
	for i < len(from) && i < len(to)-1 && from[i] == to[i] {
		i++
	}
	return strings.Repeat("../", len(from)-i) + strings.Join(to[i:], "/")
}

// nextRelID returns an unused relationship ID.
func nextRelID(rels []relationship) string {
	highest := 0
	for _, r := range rels {
		if n, err := strconv.Atoi(strings.TrimPrefix(r.ID, "rId")); err == nil && n > highest {
			highest = n
		}
	}
	return "rId" + strconv.Itoa(highest+1)
}

// freePart returns an unused part name like ppt/slides/slide7.xml.
func (p *Package) freePart(dir, base, ext string) string {
	for n := 1; ; n++ {
		name := fmt.Sprintf("%s/%s%d%s", dir, base, n, ext)
		if _, used := p.parts[name]; !used {
			return name
		}
	}
}

// slideParts lists the slide parts in presentation order.
func (p *Package) slideParts() []string {
	return p.listedParts("sldIdLst")
}

// masterParts lists the slide masters in presentation order.
func (p *Package) masterParts() []string {
	return p.listedParts("sldMasterIdLst")
}

// listedParts resolves an ID list of the presentation to part names. Parts
// listed repeatedly (damaged file) count once.
func (p *Package) listedParts(tag string) []string {
	list := child(p.pres.Root(), tag)
	if list == nil {
		return nil
	}
	var parts []string
	seen := map[string]bool{}
	for _, el := range list.ChildElements() {
		rel, ok := findRel(p.presRels, relAttr(el, "id"))
		if part := resolveTarget(p.presPart, rel.Target); ok && !seen[part] {
			seen[part] = true
			parts = append(parts, part)
		}
	}
	return parts
}

// SlideCount returns the number of slides.
func (p *Package) SlideCount() int { return len(p.slideParts()) }

// Size returns the slide size in EMU.
func (p *Package) Size() (cx, cy int64) {
	if el := child(p.pres.Root(), "sldSz"); el != nil {
		return intAttr(el, "cx"), intAttr(el, "cy")
	}
	return 0, 0
}

func findRel(rels []relationship, id string) (relationship, bool) {
	for _, r := range rels {
		if r.ID == id {
			return r, true
		}
	}
	return relationship{}, false
}

// RemoveSlides deletes all slides (the sample slides of a template). Parts
// used only by them disappear on Save.
func (p *Package) RemoveSlides() {
	root := p.pres.Root()
	if list := child(root, "sldIdLst"); list != nil {
		root.RemoveChild(list)
	}
	// Custom shows and sections reference the removed slides.
	if shows := child(root, "custShowLst"); shows != nil {
		root.RemoveChild(shows)
	}
	if ext := child(root, "extLst"); ext != nil {
		for _, el := range ext.ChildElements() {
			if child(el, "sectionLst") != nil {
				ext.RemoveChild(el)
			}
		}
		if len(ext.ChildElements()) == 0 {
			root.RemoveChild(ext)
		}
	}
	kept := make([]relationship, 0, len(p.presRels))
	for _, r := range p.presRels {
		if r.Type != relSlide {
			kept = append(kept, r)
		}
	}
	p.presRels = kept
	p.slides = nil
}

// appendSlidePart adds an existing slide part at the end of the show.
func (p *Package) appendSlidePart(part string) {
	root := p.pres.Root()
	list := child(root, "sldIdLst")
	if list == nil {
		list = etree.NewElement("p:sldIdLst")
		// Schema order: masters, notes masters, handout masters, slides.
		index := 0
		for _, el := range root.ChildElements() {
			switch el.Tag {
			case "sldMasterIdLst", "notesMasterIdLst", "handoutMasterIdLst":
				index = el.Index() + 1
			}
		}
		root.InsertChildAt(index, list)
	}
	id := int64(255) // the first allowed slide ID is 256
	for _, el := range list.ChildElements() {
		id = max(id, intAttr(el, "id"))
	}
	rel := relationship{ID: nextRelID(p.presRels), Type: relSlide, Target: relativeTarget(p.presPart, part)}
	p.presRels = append(p.presRels, rel)
	el := list.CreateElement("p:sldId")
	el.CreateAttr("id", strconv.FormatInt(id+1, 10))
	el.CreateAttr("r:id", rel.ID)
}

// Save returns the presentation as .pptx. Parts that are no longer
// referenced are left out.
func (p *Package) Save() ([]byte, error) {
	if p.outline {
		return nil, errOutline
	}
	for _, s := range p.slides {
		p.parts[s.part] = s.render()
	}
	// A template (.potx, .potm) becomes a normal presentation without macros.
	p.overrides[p.presPart] = ctPresentation
	p.presRels = withoutCode(p.presRels)
	data, err := p.pres.WriteToBytes()
	if err != nil {
		return nil, err
	}
	p.parts[p.presPart] = data
	if err := p.writeRels(p.presPart, p.presRels); err != nil {
		return nil, err
	}

	if err := p.dropProperties(); err != nil {
		return nil, err
	}
	names, err := p.reachableParts()
	if err != nil {
		return nil, err
	}
	types, err := p.contentTypesXML(names)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	write := func(name string, content []byte) error {
		w, err := zw.Create(name)
		if err == nil {
			_, err = w.Write(content)
		}
		return err
	}
	if err := write(contentTypesPart, types); err != nil {
		return nil, err
	}
	for _, name := range names {
		if err := write(name, p.parts[name]); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// dropProperties removes the document properties and the preview picture: they
// describe the template and contain the names of its authors.
func (p *Package) dropProperties() error {
	rels, err := p.readRels("")
	if err != nil {
		return err
	}
	kept := make([]relationship, 0, len(rels))
	for _, r := range rels {
		if !strings.HasSuffix(r.Type, "-properties") && !strings.HasSuffix(r.Type, "/thumbnail") {
			kept = append(kept, r)
		}
	}
	return p.writeRels("", withoutCode(kept))
}

// withoutCode drops macros (VBA project) and ribbon customisations, whose
// buttons call macros. The parts are then no longer reachable and left out.
func withoutCode(rels []relationship) []relationship {
	kept := make([]relationship, 0, len(rels))
	for _, r := range rels {
		kind := strings.ToLower(r.Type)
		if !strings.HasSuffix(kind, "/vbaproject") && !strings.HasSuffix(kind, "/ui/extensibility") {
			kept = append(kept, r)
		}
	}
	return kept
}

// reachableParts lists all parts reachable from the package root, including
// their .rels parts, in stable order.
func (p *Package) reachableParts() ([]string, error) {
	seen := map[string]bool{}
	queue := []string{""}
	for len(queue) > 0 {
		part := queue[0]
		queue = queue[1:]
		rels, err := p.readRels(part)
		if err != nil {
			return nil, err
		}
		if rels != nil {
			seen[relsPart(part)] = true
		}
		for _, r := range rels {
			if r.External {
				continue
			}
			target := resolveTarget(part, r.Target)
			if _, exists := p.parts[target]; exists && !seen[target] {
				seen[target] = true
				queue = append(queue, target)
			}
		}
	}
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	return names, nil
}

func (p *Package) contentTypesXML(names []string) ([]byte, error) {
	doc := newXML()
	root := doc.CreateElement("Types")
	root.CreateAttr("xmlns", nsCT)
	p.defaults["rels"] = ctRels
	for ext, ct := range p.defaults {
		if strings.Contains(strings.ToLower(ct), "vbaproject") {
			delete(p.defaults, ext) // the macros are left out
		}
	}
	exts := make([]string, 0, len(p.defaults))
	for ext := range p.defaults {
		exts = append(exts, ext)
	}
	sort.Strings(exts)
	for _, ext := range exts {
		el := root.CreateElement("Default")
		el.CreateAttr("Extension", ext)
		el.CreateAttr("ContentType", p.defaults[ext])
	}
	for _, name := range names {
		if ct, ok := p.overrides[name]; ok {
			el := root.CreateElement("Override")
			el.CreateAttr("PartName", "/"+name)
			el.CreateAttr("ContentType", ct)
		}
	}
	return doc.WriteToBytes()
}
