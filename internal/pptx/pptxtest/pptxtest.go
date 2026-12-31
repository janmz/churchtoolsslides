// Package pptxtest creates small PowerPoint files for tests.
package pptxtest

import (
	"archive/zip"
	"bytes"
	"fmt"
	"strings"
)

// Options of a test file.
type Options struct {
	Template bool     // .potx instead of .pptx
	Macros   bool     // .potm: template with macros and a custom ribbon
	Theme    string   // theme name; files with equal themes have equal masters
	Picture  string   // content of the picture on every slide
	Slides   []string // text of each slide
	Height   int      // slide height in EMU, 0 = 16:9
	// ExtraRel is added to the relationships of every slide.
	ExtraRel string
	// ExtraPart is the name of an additional part.
	ExtraPart string
	// Decorated adds a shape to the master that is no placeholder.
	Decorated bool
}

const (
	head = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`
	ns   = `xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"`
	rel  = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/"
	ct   = "application/vnd.openxmlformats-officedocument.presentationml."
)

// LayoutNames are the layouts of every test file.
var LayoutNames = []string{"Begrüßung", "Lied Gesangbuch", "Lesung", "Trennfolie weiß", "Nächster Gottesdienst (Freitext)", "Informationen"}

func box(id int, ph, x, w string) string {
	return fmt.Sprintf(`<p:sp><p:nvSpPr><p:cNvPr id="%d" name="Feld %d"/><p:cNvSpPr/><p:nvPr><p:ph %s hasCustomPrompt="1"/></p:nvPr></p:nvSpPr><p:spPr><a:xfrm><a:off x="%s" y="4572000"/><a:ext cx="%s" cy="540000"/></a:xfrm></p:spPr><p:txBody><a:bodyPr/><a:lstStyle><a:lvl1pPr><a:defRPr sz="3600"/></a:lvl1pPr></a:lstStyle><a:p><a:r><a:t>Muster %d</a:t></a:r></a:p></p:txBody></p:sp>`, id, id, ph, x, w, id)
}

const label = `<p:sp><p:nvSpPr><p:cNvPr id="9" name="Label"/><p:cNvSpPr txBox="1"/><p:nvPr/></p:nvSpPr><p:spPr><a:xfrm><a:off x="360000" y="4516244"/><a:ext cx="2129882" cy="540000"/></a:xfrm></p:spPr><p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:t>Lied-Nr.</a:t></a:r></a:p></p:txBody></p:sp>`

// Heading is the fixed, formatted heading at the top of layout 4, like
// "Predigt" in the real template.
const Heading = `<p:sp><p:nvSpPr><p:cNvPr id="7" name="Textfeld 6"/><p:cNvSpPr txBox="1"/><p:nvPr userDrawn="1"/></p:nvSpPr><p:spPr><a:xfrm><a:off x="0" y="-90000"/><a:ext cx="9144000" cy="864000"/></a:xfrm></p:spPr><p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:pPr algn="ctr"/><a:r><a:rPr lang="de-DE" sz="5000" b="1" dirty="0"><a:solidFill><a:srgbClr val="D20B37"/></a:solidFill></a:rPr><a:t>Predigt</a:t></a:r></a:p></p:txBody></p:sp>`

func tree(content string) string {
	return `<p:cSld name="%s"><p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/>` + content + `</p:spTree></p:cSld>`
}

func rels(entries ...string) string {
	var b strings.Builder
	b.WriteString(head + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	for i := 0; i+1 < len(entries); i += 2 {
		fmt.Fprintf(&b, `<Relationship Id="rId%d" Type="%s%s" Target="%s"/>`, i/2+1, rel, entries[i], entries[i+1])
	}
	b.WriteString(`</Relationships>`)
	return b.String()
}

// File returns the bytes of a presentation.
func File(o Options) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	var types strings.Builder
	add := func(name, contentType, content string) {
		w, err := zw.Create(name)
		if err == nil {
			_, err = w.Write([]byte(content))
		}
		if err != nil {
			panic(err)
		}
		if contentType != "" {
			fmt.Fprintf(&types, `<Override PartName="/%s" ContentType="%s"/>`, name, contentType)
		}
	}
	if o.Height == 0 {
		o.Height = 5143500
	}
	kind := "presentation"
	if o.Template {
		kind = "template"
	}

	rootRels := rels("officeDocument", "ppt/presentation.xml", "metadata/core-properties", "docProps/core.xml")
	mainType := ct + kind + ".main+xml"
	if o.Macros {
		mainType = "application/vnd.ms-powerpoint.template.macroEnabled.main+xml"
		rootRels = strings.Replace(rootRels, "</Relationships>", `<Relationship Id="rId9" Type="http://schemas.microsoft.com/office/2006/relationships/ui/extensibility" Target="customUI/customUI.xml"/></Relationships>`, 1)
		add("customUI/customUI.xml", "", `<customUI xmlns="http://schemas.microsoft.com/office/2006/01/customui" onLoad="Start"/>`)
		add("ppt/vbaProject.bin", "", "VBA")
		fmt.Fprintf(&types, `<Default Extension="bin" ContentType="application/vnd.ms-office.vbaProject"/>`)
	}
	add("_rels/.rels", "", rootRels)
	presRels := []string{"slideMaster", "slideMasters/slideMaster1.xml"}
	slideIDs := ""
	for i, text := range o.Slides {
		n := i + 1
		presRels = append(presRels, "slide", fmt.Sprintf("slides/slide%d.xml", n))
		slideIDs += fmt.Sprintf(`<p:sldId id="%d" r:id="rId%d"/>`, 256+i, n+1)
		add(fmt.Sprintf("ppt/slides/slide%d.xml", n), ct+"slide+xml", head+`<p:sld `+ns+`>`+fmt.Sprintf(tree(
			`<p:pic><p:blipFill><a:blip r:embed="rId2"/></p:blipFill></p:pic><p:sp><p:txBody><a:p><a:r><a:t>`+text+`</a:t></a:r></a:p></p:txBody></p:sp>`), "")+`</p:sld>`)
		add(fmt.Sprintf("ppt/slides/_rels/slide%d.xml.rels", n), "", strings.Replace(
			rels("slideLayout", "../slideLayouts/slideLayout4.xml", "image", "../media/image1.png", "notesSlide", "../notesSlides/notesSlide1.xml"), "</Relationships>", o.ExtraRel+"</Relationships>", 1))
	}
	if slideIDs != "" {
		slideIDs = "<p:sldIdLst>" + slideIDs + "</p:sldIdLst>"
	}
	add("ppt/notesSlides/notesSlide1.xml", ct+"notesSlide+xml", head+`<p:notes `+ns+`/>`)
	add("ppt/media/image1.png", "", o.Picture)
	add("docProps/core.xml", "application/vnd.openxmlformats-package.core-properties+xml", head+`<x>Person A</x>`)
	if o.ExtraPart != "" {
		add(o.ExtraPart, "", "x")
	}
	add("ppt/presentation.xml", mainType, head+`<p:presentation `+ns+`><p:sldMasterIdLst><p:sldMasterId id="2147483648" r:id="rId1"/></p:sldMasterIdLst>`+slideIDs+fmt.Sprintf(`<p:sldSz cx="9144000" cy="%d"/><p:notesSz cx="1" cy="1"/>`, o.Height)+
		`<p:extLst><p:ext uri="{1}"><p14:sectionLst xmlns:p14="http://schemas.microsoft.com/office/powerpoint/2010/main"/></p:ext></p:extLst></p:presentation>`)
	presRelsXML := rels(presRels...)
	if o.Macros {
		presRelsXML = strings.Replace(presRelsXML, "</Relationships>", `<Relationship Id="rId99" Type="http://schemas.microsoft.com/office/2006/relationships/vbaProject" Target="vbaProject.bin"/></Relationships>`, 1)
	}
	add("ppt/_rels/presentation.xml.rels", "", presRelsXML)

	layoutIDs := ""
	masterRels := []string{}
	for i, name := range LayoutNames {
		n := i + 1
		content := ""
		switch n {
		case 1:
			content = box(2, `type="subTitle" idx="1"`, "359999", "8640000") + box(3, `type="body" sz="quarter" idx="10"`, "1940311", "7059687") + label
		case 2:
			content = box(2, `type="body" idx="10"`, "0", "9144000") + box(3, `type="body" idx="11"`, "0", "9144000")
		case 4:
			content = Heading
		case 3, 5:
			content = box(2, `type="body" idx="10"`, "0", "9144000") + `<p:sp><p:nvSpPr><p:cNvPr id="8" name="Nr"/><p:cNvSpPr/><p:nvPr><p:ph type="sldNum" idx="12"/></p:nvPr></p:nvSpPr><p:spPr/></p:sp>`
		case 6: // the title after a text box, as in the real template
			content = box(2, `type="body" sz="quarter" idx="11"`, "0", "9144000") + box(3, `type="title"`, "0", "9144000")
		}
		add(fmt.Sprintf("ppt/slideLayouts/slideLayout%d.xml", n), ct+"slideLayout+xml", head+`<p:sldLayout `+ns+`>`+fmt.Sprintf(tree(content), name)+`</p:sldLayout>`)
		add(fmt.Sprintf("ppt/slideLayouts/_rels/slideLayout%d.xml.rels", n), "", rels("slideMaster", "../slideMasters/slideMaster1.xml"))
		layoutIDs += fmt.Sprintf(`<p:sldLayoutId id="%d" r:id="rId%d"/>`, 2147483648+n, n)
		masterRels = append(masterRels, "slideLayout", fmt.Sprintf("../slideLayouts/slideLayout%d.xml", n))
	}
	masterRels = append(masterRels, "theme", "../theme/theme1.xml")
	decoration := ""
	if o.Decorated {
		decoration = `<p:sp><p:nvSpPr><p:cNvPr id="5" name="Balken"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr><p:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="9144000" cy="100000"/></a:xfrm></p:spPr></p:sp>`
	}
	add("ppt/slideMasters/slideMaster1.xml", ct+"slideMaster+xml", head+`<p:sldMaster `+ns+`>`+fmt.Sprintf(tree(decoration), "")+`<p:sldLayoutIdLst>`+layoutIDs+`</p:sldLayoutIdLst></p:sldMaster>`)
	add("ppt/slideMasters/_rels/slideMaster1.xml.rels", "", rels(masterRels...))
	add("ppt/theme/theme1.xml", "application/vnd.openxmlformats-officedocument.theme+xml", head+`<a:theme `+ns+` name="`+o.Theme+`"/>`)
	add("[Content_Types].xml", "", head+`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Default Extension="png" ContentType="image/png"/>`+types.String()+`</Types>`)
	if err := zw.Close(); err != nil {
		panic(err)
	}
	return buf.Bytes()
}
