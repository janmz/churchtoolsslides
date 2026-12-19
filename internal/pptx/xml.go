package pptx

import (
	"errors"
	"strconv"

	"github.com/beevik/etree"
)

// newXML creates an empty document with XML declaration.
func newXML() *etree.Document {
	doc := etree.NewDocument()
	doc.CreateProcInst("xml", `version="1.0" encoding="UTF-8" standalone="yes"`)
	setWriteOptions(doc)
	return doc
}

func parseXML(data []byte) (*etree.Document, error) {
	if len(data) == 0 {
		return nil, errors.New("bestandteil fehlt")
	}
	if len(data) > maxXMLBytes {
		return nil, errors.New("bestandteil zu groß")
	}
	doc := etree.NewDocument()
	if err := doc.ReadFromBytes(data); err != nil {
		return nil, err
	}
	if doc.Root() == nil {
		return nil, errors.New("leeres XML")
	}
	setWriteOptions(doc)
	return doc, nil
}

// setWriteOptions keeps line breaks and tabs in attributes as character
// references, otherwise XML readers would turn them into spaces.
func setWriteOptions(doc *etree.Document) {
	doc.WriteSettings.CanonicalAttrVal = true
}

// child returns the first child element with this local name (any prefix).
func child(el *etree.Element, tag string) *etree.Element {
	if el == nil {
		return nil
	}
	for _, c := range el.ChildElements() {
		if c.Tag == tag {
			return c
		}
	}
	return nil
}

// descend follows a path of local names.
func descend(el *etree.Element, tags ...string) *etree.Element {
	for _, tag := range tags {
		el = child(el, tag)
	}
	return el
}

// plainAttr returns an attribute without namespace prefix. etree's own lookup
// ignores prefixes and would confuse id with r:id.
func plainAttr(el *etree.Element, key string) string {
	for _, a := range el.Attr {
		if a.Space == "" && a.Key == key {
			return a.Value
		}
	}
	return ""
}

// relAttr returns an attribute with a namespace prefix, e.g. r:id.
func relAttr(el *etree.Element, key string) string {
	for _, a := range el.Attr {
		if a.Space != "" && a.Key == key {
			return a.Value
		}
	}
	return ""
}

func intAttr(el *etree.Element, key string) int64 {
	n, _ := strconv.ParseInt(plainAttr(el, key), 10, 64)
	return n
}
