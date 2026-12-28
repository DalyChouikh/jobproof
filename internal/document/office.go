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

var errOffice = errors.New("isn't a working document; open it, save it again, and try once more")

func readWord(path string) (string, []string, error) {
	z, err := zip.OpenReader(path)
	if err != nil {
		return "", nil, errOffice
	}
	defer z.Close()
	var headers, body, footers strings.Builder
	var links []string
	for _, f := range z.File {
		var out *strings.Builder
		switch {
		case f.Name == "word/document.xml":
			out = &body
		case strings.HasPrefix(f.Name, "word/header"):
			out = &headers
		case strings.HasPrefix(f.Name, "word/footer"):
			out = &footers
		case f.Name == "word/_rels/document.xml.rels":
			err = eachStart(f, func(e xml.StartElement) {
				if attr(e, "TargetMode") == "External" {
					links = append(links, attr(e, "Target"))
				}
			})
		}
		if out != nil {
			err = readParts(f, out, wordParts)
		}
		if err != nil {
			return "", nil, errOffice
		}
	}
	return headers.String() + "\n" + body.String() + "\n" + footers.String(), links, nil
}

func readOpenDocument(path string) (string, []string, error) {
	z, err := zip.OpenReader(path)
	if err != nil {
		return "", nil, errOffice
	}
	defer z.Close()
	var body strings.Builder
	var links []string
	for _, f := range z.File {
		if f.Name != "content.xml" {
			continue
		}
		if err := readParts(f, &body, openParts); err != nil {
			return "", nil, errOffice
		}
		if err := eachStart(f, func(e xml.StartElement) {
			if e.Name.Local == "a" {
				links = append(links, attr(e, "href"))
			}
		}); err != nil {
			return "", nil, errOffice
		}
	}
	return body.String(), links, nil
}

// parts names the elements that matter in one kind of document.
type parts struct {
	text, paragraph, cell, row, skip []string
	opens                            map[string]string // what an element stands for
}

var (
	wordParts = parts{
		text: []string{"t"}, paragraph: []string{"p"}, cell: []string{"tc"}, row: []string{"tr"},
		skip:  []string{"Fallback", "instrText", "delText"},
		opens: map[string]string{"tab": "\t", "br": "\n", "cr": "\n", "noBreakHyphen": "-"},
	}
	openParts = parts{
		text: []string{"p", "h"}, paragraph: []string{"p", "h"}, cell: []string{"table-cell"}, row: []string{"table-row"},
		skip:  []string{"tracked-changes", "annotation", "sequence-decls"},
		opens: map[string]string{"tab": "\t", "line-break": "\n"},
	}
)

// readParts writes one line for each paragraph, and one line for each row of a
// table, because resumes use tables to put the dates next to the job.
func readParts(f *zip.File, out *strings.Builder, p parts) error {
	inText, inCell := 0, 0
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
			if slices.Contains(p.text, name) {
				inText++
			}
			if slices.Contains(p.cell, name) {
				inCell++
			}
		case xml.EndElement:
			name := e.Name.Local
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
				out.Write(e)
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
