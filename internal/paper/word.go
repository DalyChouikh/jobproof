package paper

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"strings"
)

const (
	xmlHead = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"
	office  = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	words   = `xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:r="` + office + `"`
	bundle  = "http://schemas.openxmlformats.org/package/2006"
	a4Width = 11906 // in twentieths of a point, like every length here
)

var styleIDs = map[Style]string{Name: "Title", Headline: "Subtitle", Contact: "Contact", Heading: "Heading1", Entry: "Heading2", Detail: "Detail", Bullet: "ListBullet", Text: "Normal", Strong: "Subject"}

// look is in twentieths of a point, the letters in halves and the lines in 240ths of their
// own height. A resume is a little closer than the PDF, so that it never needs a page more.
type look struct{ side, top, letters, lines, after, contact int }

// Word is the page as a .docx file, with real headings and lists, which the programs
// that sort applications can read.
func (p *Page) Word() ([]byte, error) {
	is := map[Room]look{
		Wide:  {side: 1361, top: 1417, letters: 22, lines: 264, after: 220, contact: 440},
		Close: {side: 1020, top: 850, letters: 21, lines: 248, after: 36, contact: 24},
		Tight: {side: 850, top: 720, letters: 20, lines: 230, after: 16, contact: 16},
	}[p.Room]
	var body, links strings.Builder
	for _, l := range p.Lines {
		fmt.Fprintf(&body, `<w:p><w:pPr><w:pStyle w:val="%s"/></w:pPr>`, styleIDs[l.Style])
		if l.Lead != "" {
			body.WriteString(wordRun(l.Lead+" ", `<w:rPr><w:b/></w:rPr>`))
		}
		for _, r := range runs(l) {
			if r.link == "" {
				body.WriteString(wordRun(r.text, ""))
				continue
			}
			id := fmt.Sprintf("link%d", links.Len())
			fmt.Fprintf(&links, `<Relationship Id="%s" Type="%s/hyperlink" Target="%s" TargetMode="External"/>`, id, office, escaped(r.link))
			fmt.Fprintf(&body, `<w:hyperlink r:id="%s">%s</w:hyperlink>`, id, wordRun(r.text, `<w:rPr><w:color w:val="`+linkColour+`"/></w:rPr>`))
		}
		body.WriteString(`</w:p>`)
	}
	files := []struct{ name, text string }{
		{"[Content_Types].xml", `<Types xmlns="` + bundle + `/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/>` +
			part("/word/document.xml", "wordprocessingml.document.main") + part("/word/styles.xml", "wordprocessingml.styles") + part("/word/numbering.xml", "wordprocessingml.numbering") +
			`<Override PartName="/docProps/core.xml" ContentType="application/vnd.openxmlformats-package.core-properties+xml"/></Types>`},
		{"_rels/.rels", `<Relationships xmlns="` + bundle + `/relationships"><Relationship Id="r1" Type="` + office + `/officeDocument" Target="word/document.xml"/><Relationship Id="r2" Type="` + bundle + `/relationships/metadata/core-properties" Target="docProps/core.xml"/></Relationships>`},
		{"word/_rels/document.xml.rels", `<Relationships xmlns="` + bundle + `/relationships"><Relationship Id="r1" Type="` + office + `/styles" Target="styles.xml"/><Relationship Id="r2" Type="` + office + `/numbering" Target="numbering.xml"/>` + links.String() + `</Relationships>`},
		{"docProps/core.xml", `<cp:coreProperties xmlns:cp="` + bundle + `/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>` + escaped(p.Title) + `</dc:title><dc:creator>` + escaped(p.Author) + `</dc:creator></cp:coreProperties>`},
		{"word/numbering.xml", `<w:numbering ` + words + `><w:abstractNum w:abstractNumId="0"><w:lvl w:ilvl="0"><w:numFmt w:val="bullet"/><w:lvlText w:val="•"/><w:lvlJc w:val="left"/><w:pPr><w:ind w:left="284" w:hanging="227"/></w:pPr></w:lvl></w:abstractNum><w:num w:numId="1"><w:abstractNumId w:val="0"/></w:num></w:numbering>`},
		{"word/styles.xml", styles(is, p.Language)},
		{"word/document.xml", fmt.Sprintf(`<w:document %s><w:body>%s<w:sectPr><w:pgSz w:w="%d" w:h="16838"/><w:pgMar w:top="%d" w:right="%d" w:bottom="%d" w:left="%d" w:header="708" w:footer="708" w:gutter="0"/></w:sectPr></w:body></w:document>`, words, body.String(), a4Width, is.top, is.side, is.top, is.side)},
	}
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	for _, f := range files {
		w, err := z.Create(f.name)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write([]byte(xmlHead + f.text)); err != nil {
			return nil, err
		}
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func part(name, kind string) string {
	return `<Override PartName="` + name + `" ContentType="application/vnd.openxmlformats-officedocument.` + kind + `+xml"/>`
}

func styles(is look, language string) string {
	style := func(id, name, paragraph, letters string) string {
		return `<w:style w:type="paragraph" w:styleId="` + id + `"><w:name w:val="` + name + `"/><w:basedOn w:val="Normal"/><w:qFormat/><w:pPr>` + paragraph + `</w:pPr><w:rPr>` + letters + `</w:rPr></w:style>`
	}
	const line = `<w:pBdr><w:bottom w:val="single" w:sz="4" w:space="1" w:color="888888"/></w:pBdr>`
	return fmt.Sprintf(`<w:styles %s><w:docDefaults><w:rPrDefault><w:rPr><w:rFonts w:ascii="Calibri" w:hAnsi="Calibri" w:cs="Calibri"/><w:sz w:val="%d"/><w:lang w:val="%s"/></w:rPr></w:rPrDefault></w:docDefaults>`, words, is.letters, escaped(language)) +
		fmt.Sprintf(`<w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/><w:qFormat/><w:pPr><w:spacing w:after="%d" w:line="%d" w:lineRule="auto"/></w:pPr></w:style>`, is.after, is.lines) +
		style("Title", "Title", `<w:spacing w:after="20"/>`, fmt.Sprintf(`<w:b/><w:sz w:val="%d"/>`, is.letters*9/5)) +
		style("Subtitle", "Subtitle", `<w:spacing w:after="30"/>`, fmt.Sprintf(`<w:sz w:val="%d"/>`, is.letters*11/10)) +
		style("Contact", "Contact", fmt.Sprintf(`<w:spacing w:after="%d"/>`, is.contact), ``) +
		style("Heading1", "heading 1", `<w:keepNext/>`+line+`<w:spacing w:before="200" w:after="70"/><w:outlineLvl w:val="0"/>`, `<w:b/>`) +
		style("Heading2", "heading 2", `<w:keepNext/><w:spacing w:before="80" w:after="10"/><w:outlineLvl w:val="1"/>`, `<w:b/>`) +
		style("Detail", "Detail", `<w:keepNext/><w:spacing w:after="10"/>`, `<w:color w:val="333333"/>`) +
		style("Subject", "Subject", `<w:spacing w:before="200" w:after="280"/>`, `<w:b/>`) +
		style("ListBullet", "List Bullet", `<w:numPr><w:ilvl w:val="0"/><w:numId w:val="1"/></w:numPr><w:spacing w:after="10"/><w:contextualSpacing/>`, ``) +
		`</w:styles>`
}

func wordRun(text, look string) string {
	var b strings.Builder
	b.WriteString(`<w:r>` + look)
	for i, line := range strings.Split(text, "\n") {
		if i > 0 {
			b.WriteString(`<w:br/>`)
		}
		b.WriteString(`<w:t xml:space="preserve">` + escaped(line) + `</w:t>`)
	}
	b.WriteString(`</w:r>`)
	return b.String()
}

func escaped(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}
