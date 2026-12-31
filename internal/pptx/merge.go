package pptx

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/beevik/etree"
)

// masterPrint identifies a slide master with its layouts and theme, so that
// song files made from the same template do not add the master again.
type masterPrint struct {
	hash [32]byte
	part string
}

// Append adds all slides of src, keeping their own design (master, layouts,
// pictures, media). Speaker notes and comments are not copied. It returns the
// number of slides.
func (p *Package) Append(src *Package) (int, error) {
	slides := src.slideParts()
	if len(slides) == 0 {
		return 0, errors.New("die Präsentation enthält keine Folien")
	}
	return len(slides), p.appendSlides(src, slides)
}

// AppendSlide adds one slide of src (0 = first), like Append.
func (p *Package) AppendSlide(src *Package, index int) error {
	slides := src.slideParts()
	if index < 0 || index >= len(slides) {
		return fmt.Errorf("die Präsentation hat keine %d. Folie", index+1)
	}
	return p.appendSlides(src, slides[index:index+1])
}

// errOutline refuses packages read with OpenOutline where all parts are needed.
var errOutline = errors.New("präsentation nur teilweise gelesen")

func (p *Package) appendSlides(src *Package, slides []string) error {
	if src.outline || p.outline {
		return errOutline
	}
	for _, slide := range slides {
		if _, ok := src.parts[slide]; !ok {
			return fmt.Errorf("folie %s fehlt in der Datei", slide)
		}
	}
	if err := src.checkImport(slides); err != nil {
		return err
	}
	if err := p.prepareImport(); err != nil {
		return err
	}
	im := &importer{dst: p, src: src, done: map[string]string{}}
	if err := im.matchMasters(); err != nil {
		return err
	}
	for _, slide := range slides {
		part, err := im.copy(slide)
		if err != nil {
			return err
		}
		p.appendSlidePart(part)
	}
	return im.registerMasters()
}

// SlideLayouts returns the layout name of each slide, "" when unknown.
func (p *Package) SlideLayouts() []string {
	names := map[string]string{}
	for _, l := range p.layouts {
		names[l.part] = l.Name
	}
	slides := p.slideParts()
	result := make([]string, len(slides))
	for i, slide := range slides {
		rels, err := p.readRels(slide)
		if err != nil {
			continue
		}
		for _, r := range rels {
			if r.Type == relLayout && !r.External {
				result[i] = names[resolveTarget(slide, r.Target)]
				break
			}
		}
	}
	return result
}

// importable lists the relationship types (last path element) that may be
// copied from other files: design, pictures, media, SmartArt. Embedded objects,
// controls and macros could run code and are refused.
var importable = map[string]bool{
	"slide": true, "slideLayout": true, "slideMaster": true, "theme": true, "themeOverride": true,
	"image": true, "hdphoto": true, "audio": true, "video": true, "media": true, "hyperlink": true, "tags": true,
	"diagramData": true, "diagramLayout": true, "diagramQuickStyle": true, "diagramColors": true, "diagramDrawing": true,
}

// skipped reports relationships that are left out when copying.
func skipped(r relationship) bool {
	return strings.HasSuffix(r.Type, "/notesSlide") || strings.HasSuffix(r.Type, "/comments")
}

// CheckImport reports whether the slides can be appended to another
// presentation. Links to other files are refused, because PowerPoint would
// contact their server; links to web pages are only followed on a click.
func (p *Package) CheckImport() error { return p.checkImport(p.slideParts()) }

// CheckSlideImport is CheckImport for one slide (0 = first) and the parts it
// uses, so that another slide of the file does not matter.
func (p *Package) CheckSlideImport(index int) error {
	slides := p.slideParts()
	if index < 0 || index >= len(slides) {
		return fmt.Errorf("die Präsentation hat keine %d. Folie", index+1)
	}
	return p.checkImport(slides[index : index+1])
}

func (p *Package) checkImport(slides []string) error {
	seen := map[string]bool{}
	queue := slices.Clone(slides)
	for len(queue) > 0 {
		part := queue[0]
		queue = queue[1:]
		if seen[part] {
			continue
		}
		seen[part] = true
		rels, err := p.readRels(part)
		if err != nil {
			return err
		}
		for _, r := range rels {
			if skipped(r) {
				continue
			}
			kind := path.Base(r.Type)
			if !importable[kind] {
				return fmt.Errorf("die Folien enthalten ein eingebettetes Objekt (%q), z. B. Excel-Tabelle, Diagramm oder Makro – bitte in PowerPoint als Bild einfügen", kind)
			}
			if !r.External {
				queue = append(queue, resolveTarget(part, r.Target))
				continue
			}
			target := strings.ToLower(r.Target)
			web := strings.HasPrefix(target, "https://") || strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "mailto:")
			if kind != "hyperlink" || !web {
				return fmt.Errorf("die Folien sind mit einer externen Datei verknüpft (%q) – bitte in PowerPoint einbetten oder entfernen", r.Target)
			}
		}
	}
	return nil
}

// prepareImport indexes existing media and masters once.
func (p *Package) prepareImport() error {
	if p.mediaByHash != nil {
		return nil
	}
	for _, master := range p.masterParts() {
		hash, err := p.masterHash(master)
		if err != nil {
			return err
		}
		p.masters = append(p.masters, masterPrint{hash: hash, part: master})
	}
	p.mediaByHash = map[[32]byte]string{}
	for name, content := range p.parts {
		if isMedia(name) {
			p.mediaByHash[sha256.Sum256(content)] = name
		}
	}
	return nil
}

func isMedia(part string) bool { return strings.Contains(part, "/media/") }

// masterHash covers the master and everything it references directly.
func (p *Package) masterHash(master string) ([32]byte, error) {
	rels, err := p.readRels(master)
	if err != nil {
		return [32]byte{}, err
	}
	h := sha256.New()
	h.Write(p.parts[master])
	for _, r := range rels {
		sum := sha256.Sum256(p.parts[resolveTarget(master, r.Target)])
		fmt.Fprintf(h, "|%s|%s|", r.ID, r.Type)
		h.Write(sum[:])
	}
	return [32]byte(h.Sum(nil)), nil
}

// importer copies parts from one presentation to another.
type importer struct {
	dst, src   *Package
	done       map[string]string // source part → destination part
	newMasters []masterPrint
}

// matchMasters maps masters that already exist in the destination.
func (im *importer) matchMasters() error {
	for _, master := range im.src.masterParts() {
		hash, err := im.src.masterHash(master)
		if err != nil {
			return err
		}
		for _, known := range im.dst.masters {
			if known.hash != hash {
				continue
			}
			if err := im.reuseMaster(master, known.part); err != nil {
				return err
			}
			break
		}
	}
	return nil
}

// reuseMaster maps a source master, its layouts and its theme to an equal
// master of the destination (equal masters have equal relationship IDs).
func (im *importer) reuseMaster(source, target string) error {
	srcRels, err := im.src.readRels(source)
	if err != nil {
		return err
	}
	dstRels, err := im.dst.readRels(target)
	if err != nil {
		return err
	}
	im.done[source] = target
	for _, r := range srcRels {
		if d, ok := findRel(dstRels, r.ID); ok && !r.External {
			im.done[resolveTarget(source, r.Target)] = resolveTarget(target, d.Target)
		}
	}
	return nil
}

// copy transfers a part and everything it references.
func (im *importer) copy(part string) (string, error) {
	if target, ok := im.done[part]; ok {
		return target, nil
	}
	content := im.src.parts[part]
	var mediaHash [32]byte
	if isMedia(part) {
		mediaHash = sha256.Sum256(content)
		if existing, ok := im.dst.mediaByHash[mediaHash]; ok {
			im.done[part] = existing
			return existing, nil
		}
	}
	ext := path.Ext(part)
	base := strings.TrimRight(strings.TrimSuffix(path.Base(part), ext), "0123456789")
	target := im.dst.freePart(path.Dir(part), base, ext)
	im.done[part] = target // before recursion: masters and layouts refer to each other
	im.dst.parts[target] = content
	if isMedia(part) {
		im.dst.mediaByHash[mediaHash] = target
	}
	ct := im.src.contentType(part)
	im.dst.setContentType(target, ct)
	if ct == ctMaster {
		hash, err := im.src.masterHash(part)
		if err != nil {
			return "", err
		}
		im.newMasters = append(im.newMasters, masterPrint{hash: hash, part: target})
	}

	rels, err := im.src.readRels(part)
	if err != nil || rels == nil {
		return target, err
	}
	kept := make([]relationship, 0, len(rels))
	for _, r := range rels {
		if skipped(r) {
			continue
		}
		source := resolveTarget(part, r.Target)
		if _, exists := im.src.parts[source]; exists && !r.External {
			copied, err := im.copy(source)
			if err != nil {
				return "", err
			}
			r.Target = relativeTarget(target, copied)
		}
		kept = append(kept, r)
	}
	return target, im.dst.writeRels(target, kept)
}

// registerMasters adds copied masters to the presentation. Master and layout
// IDs share one number range and must be unique.
func (im *importer) registerMasters() error {
	p := im.dst
	if len(im.newMasters) == 0 {
		return nil
	}
	next, err := p.highestMasterID()
	if err != nil {
		return err
	}
	list := child(p.pres.Root(), "sldMasterIdLst")
	if list == nil {
		list = etree.NewElement("p:sldMasterIdLst")
		p.pres.Root().InsertChildAt(0, list)
	}
	for _, m := range im.newMasters {
		rel := relationship{ID: nextRelID(p.presRels), Type: relMaster, Target: relativeTarget(p.presPart, m.part)}
		p.presRels = append(p.presRels, rel)
		next++
		el := list.CreateElement("p:sldMasterId")
		el.CreateAttr("id", strconv.FormatInt(next, 10))
		el.CreateAttr("r:id", rel.ID)

		doc, err := p.parsePart(m.part)
		if err != nil {
			return err
		}
		if layouts := child(doc.Root(), "sldLayoutIdLst"); layouts != nil {
			for _, l := range layouts.ChildElements() {
				next++
				setPlainAttr(l, "id", strconv.FormatInt(next, 10))
			}
		}
		if p.parts[m.part], err = doc.WriteToBytes(); err != nil {
			return err
		}
		p.masters = append(p.masters, m)
	}
	return nil
}

func setPlainAttr(el *etree.Element, key, value string) {
	for i := range el.Attr {
		if el.Attr[i].Space == "" && el.Attr[i].Key == key {
			el.Attr[i].Value = value
			return
		}
	}
	el.CreateAttr(key, value)
}

func (p *Package) highestMasterID() (int64, error) {
	highest := int64(2147483647) // the smallest allowed ID is 2147483648
	if list := child(p.pres.Root(), "sldMasterIdLst"); list != nil {
		for _, el := range list.ChildElements() {
			highest = max(highest, intAttr(el, "id"))
		}
	}
	for _, master := range p.masterParts() {
		doc, err := p.parsePart(master)
		if err != nil {
			return 0, err
		}
		if layouts := child(doc.Root(), "sldLayoutIdLst"); layouts != nil {
			for _, l := range layouts.ChildElements() {
				highest = max(highest, intAttr(l, "id"))
			}
		}
	}
	return highest, nil
}
