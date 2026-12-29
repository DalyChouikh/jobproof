package document

import (
	"archive/zip"
	"encoding/xml"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"
)

const listMark = "• "

var errOffice = errors.New("isn't a working document; open it, save it again, and try once more")

func readWord(path string, links *marked) (string, error) {
	z, err := zip.OpenReader(path)
	if err != nil {
		return "", errOffice
	}
	defer z.Close()
	targets := map[string]string{}
	for _, f := range z.File {
		if f.Name == "word/_rels/document.xml.rels" {
			if err := eachStart(f, func(e xml.StartElement) {
				if attr(e, "TargetMode") == "External" {
					targets[attr(e, "Id")] = attr(e, "Target")
				}
			}); err != nil {
				return "", errOffice
			}
		}
	}
	link := func(e xml.StartElement) string { return targets[attr(e, "id")] }
	var headers, body, footers strings.Builder
	for _, f := range z.File {
		var out *strings.Builder
		behind := func(xml.StartElement) string { return "" }
		switch {
		case f.Name == "word/document.xml":
			out, behind = &body, link
		case strings.HasPrefix(f.Name, "word/header"):
			out = &headers
		case strings.HasPrefix(f.Name, "word/footer"):
			out = &footers
		}
		if out != nil && readParts(f, out, wordParts, links, behind) != nil {
			return "", errOffice
		}
	}
	return headers.String() + "\n" + body.String() + "\n" + footers.String(), nil
}

func readOpenDocument(path string, links *marked) (string, error) {
	z, err := zip.OpenReader(path)
	if err != nil {
		return "", errOffice
	}
	defer z.Close()
	var body strings.Builder
	for _, f := range z.File {
		if f.Name != "content.xml" {
			continue
		}
		if err := readParts(f, &body, openParts, links, func(e xml.StartElement) string { return attr(e, "href") }); err != nil {
			return "", errOffice
		}
	}
	return body.String(), nil
}

// parts names the elements that matter in one kind of document.
type parts struct {
	text, paragraph, cell, row, skip []string
	link                             string
	opens                            map[string]string // what an element stands for
}

var (
	wordParts = parts{
		text: []string{"t"}, paragraph: []string{"p"}, cell: []string{"tc"}, row: []string{"tr"},
		skip: []string{"Fallback", "instrText", "delText"}, link: "hyperlink",
		opens: map[string]string{"tab": "\t", "br": "\n", "cr": "\n", "noBreakHyphen": "-"},
	}
	openParts = parts{
		text: []string{"p", "h"}, paragraph: []string{"p", "h"}, cell: []string{"table-cell"}, row: []string{"table-row"},
		skip: []string{"tracked-changes", "annotation", "sequence-decls"}, link: "a",
		opens: map[string]string{"tab": "\t", "line-break": "\n"},
	}
)

// readParts writes one line for each paragraph, and one line for each row of a
// table, because resumes use tables to put the dates next to the job.
func readParts(f *zip.File, out *strings.Builder, p parts, links *marked, behind func(xml.StartElement) string) error {
	inText, inCell := 0, 0
	endOfLink := ""
	return each(f, func(d *xml.Decoder, t xml.Token) error {
		switch e := t.(type) {
		case xml.StartElement:
			name := e.Name.Local
			if slices.Contains(p.skip, name) {
				return d.Skip()
			}
			if inTabs := name == "tab" && attr(e, "pos") != ""; !inTabs {
				out.WriteString(p.opens[name])
			}
			if name == "s" && slices.Contains(p.text, "h") {
				n, _ := strconv.Atoi(attr(e, "c"))
				out.WriteString(strings.Repeat(" ", min(max(1, n), 10)))
			}
			if name == "list-item" || name == "numId" && attr(e, "val") != "0" || name == "pStyle" && strings.HasPrefix(attr(e, "val"), "ListBullet") {
				out.WriteString(listMark)
			}
			if name == p.link {
				before, after, _ := links.add(behind(e))
				out.WriteString(before)
				endOfLink = after
			}
			if slices.Contains(p.text, name) {
				inText++
			}
			if slices.Contains(p.cell, name) {
				inCell++
			}
		case xml.EndElement:
			name := e.Name.Local
			if name == p.link {
				out.WriteString(endOfLink)
			}
			if slices.Contains(p.text, name) {
				inText--
			}
			switch {
			case slices.Contains(p.paragraph, name) && inCell > 0:
				out.WriteString(" \t")
			case slices.Contains(p.paragraph, name), slices.Contains(p.row, name):
				out.WriteString("\n")
			case slices.Contains(p.cell, name):
				inCell--
			}
		case xml.CharData:
			if inText > 0 {
				out.WriteString(withoutSigns(string(e)))
			}
		}
		return nil
	})
}

func eachStart(f *zip.File, do func(xml.StartElement)) error {
	return each(f, func(_ *xml.Decoder, t xml.Token) error {
		if e, ok := t.(xml.StartElement); ok {
			do(e)
		}
		return nil
	})
}

func each(f *zip.File, do func(*xml.Decoder, xml.Token) error) error {
	r, err := f.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	d := xml.NewDecoder(io.LimitReader(r, largestFile))
	for {
		t, err := d.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := do(d, t); err != nil {
			return err
		}
	}
}

func attr(e xml.StartElement, name string) string {
	for _, a := range e.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}
