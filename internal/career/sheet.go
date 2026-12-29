package career

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/DalyChouikh/jobproof/internal/link"
	"github.com/DalyChouikh/jobproof/internal/place"
	"github.com/DalyChouikh/jobproof/internal/terms"
)

// Sheet is a resume the way its author built it: their words, headings and order.
type Sheet struct {
	Name     string
	Headline string
	Reach    []string // email, phone, town and short notes such as "Open to relocation"
	Links    []link.Link
	Summary  string
	Sections []Section
}

// Section has entries, groups of skills, or only lines when it can't be split.
type Section struct {
	Kind    Kind
	Heading string
	Entries []Entry
	Groups  []Group
	Lines   []string
}

const (
	SkillList    Kind = "skills"
	LanguageList Kind = "languages"
)

// Group is a line of skills. Name is empty when the resume gives it none.
type Group struct {
	Name   string
	Skills []string
}

var (
	mailRE     = regexp.MustCompile(`[\w.+-]+@[\w-]+(?:\.[\w-]+)+`)
	phoneRE    = regexp.MustCompile(`\+?\(?\d[\d\s().-]{6,}\d`)
	dayRE      = regexp.MustCompile(`\b\d{1,2}\s?[./-]\s?\d{1,2}\s?[./-]\s?(?:19|20)?\d\d\b`)
	siteRE     = regexp.MustCompile(`(?i)^(?:https?://)?[\w-]+(?:\.[\w-]+)*\.[a-z]{2,}(?:/\S*)?$`)
	fullNameRE = regexp.MustCompile(`^\p{Lu}[\pL'’.-]*(?:\s+[\pL'’.-]+){1,4}$`)
	pieceRE    = regexp.MustCompile(`\s*[|·•●▪◦⋄◆]\s*|\t|\s+[–—-]\s+`)
	labelRE    = regexp.MustCompile(`(?i)^(?:e-?mail|mail|phone|tel|tél|téléphone|telefon|teléfono|mobile|mobil|handy|address|adresse|location|ort|website|web|site|portfolio|linkedin|github)\s*(?::|\.(?:\s|:))\s*`)
	personalRE = regexp.MustCompile(`(?i)(?:^|[^\pL])(?:born|birth|geboren|geb|geburt\pL*|née?|naissance|nacid[oa]|nacimiento|age|âge|alter|edad|ans|years? old|jahre alt|national\pL*|staatsangeh\pL*|nacionalidad|married|single|marital|marié\pL*|célibataire|verheiratet|ledig|familienstand|estado civil|soltero|gender|geschlecht|sexe|religion)(?:$|[^\pL])`)
	streetRE   = regexp.MustCompile(`(?i)(?:^|[^\pL])(?:street|avenue|ave|road|rd|lane|boulevard|blvd|bd|rue|impasse|route|calle|avenida|allee|platz|weg|\pL*(?:straße|strasse|str)|p\.? ?o\.? box|apt|apartment|appartement)(?:$|[^\pL])`)
)

const (
	longestHeadline = 160
	longestNote     = 5 // words
	mostTownWords   = 3
	nameLines       = 3 // the name stands in one of the first lines
)

// readTop reads what stands above the first heading. It leaves out what an employer
// shouldn't get, such as a birth date or a street.
func (s *Sheet) readTop(lines []line) {
	var words []string
	for i, l := range lines {
		if first := strings.TrimSpace(pieceRE.Split(l.text, 2)[0]); s.Name == "" && i < nameLines && fullNameRE.MatchString(first) && !isTown(first) {
			s.Name = first
			l.text = strings.TrimLeft(strings.TrimPrefix(strings.TrimSpace(l.text), first), " \t|,·•–—-")
		}
		if l.text != "" && !s.readContact(l) && s.Name != "" {
			words = append(words, l.text)
		}
	}
	all := strings.Join(words, " ")
	switch {
	case all == "":
	case utf8.RuneCountInString(all) <= longestHeadline && !strings.Contains(all, ". "):
		s.Headline = all
	case strings.HasSuffix(words[0], "."), len(words) == 1:
		s.Summary = all
	default:
		s.Headline, s.Summary = words[0], strings.Join(words[1:], " ")
	}
}

// readContact returns false, and takes nothing, when a line holds no contact.
func (s *Sheet) readContact(top line) bool {
	pieces, links := splitOutsideBrackets(pieceRE, top.text), top.links
	if len(pieces) == 1 && mailRE.MatchString(top.text) {
		pieces = strings.Split(top.text, ",")
	}
	var reach, notes []string
	var found []link.Link
	private := false
	for _, p := range pieces {
		p = strings.Trim(strings.Join(strings.Fields(labelRE.ReplaceAllString(strings.TrimSpace(p), "")), " "), " ,")
		at := slices.IndexFunc(links, func(l link.Link) bool { return l.URL != "" && isWeb(l.URL) && strings.EqualFold(l.Words, p) })
		switch {
		case p == "":
		case mailRE.MatchString(p):
			reach = append(reach, mailRE.FindString(p))
		case at >= 0:
			found = append(found, link.Link{Words: p, URL: links[at].URL})
		case siteRE.MatchString(p) && !strings.HasSuffix(strings.ToLower(p), ".js") && len(terms.FindSkills(p)) == 0:
			found = append(found, link.Link{Words: p, URL: address(p)})
		case personalRE.MatchString(p), dayRE.MatchString(p):
			private = true
		case streetRE.MatchString(p):
			private = true
			parts := strings.Split(p, ",")
			if town := strings.TrimFunc(parts[len(parts)-1], func(r rune) bool { return !unicode.IsLetter(r) }); isTown(town) && !streetRE.MatchString(town) {
				reach = append(reach, town)
			}
		case phoneRE.MatchString(p):
			reach = append(reach, strings.TrimSpace(phoneRE.FindString(p)))
		case isTown(strings.TrimLeft(p, "0123456789 -")):
			reach = append(reach, strings.TrimLeft(p, "0123456789 -"))
		default:
			notes = append(notes, p)
			reach = append(reach, p)
		}
	}
	for _, l := range links {
		if isWeb(l.URL) && !slices.ContainsFunc(found, func(f link.Link) bool { return bare(f.URL) == bare(l.URL) }) {
			found = append(found, link.Link{Words: l.Words, URL: l.URL})
		}
	}
	if len(notes) == len(reach) && len(found) == 0 && !private {
		return false
	}
	for _, r := range reach {
		if !slices.Contains(notes, r) || len(strings.Fields(r)) <= longestNote {
			s.Reach = addNew(s.Reach, r)
		}
	}
	for _, l := range found {
		if !slices.ContainsFunc(s.Links, func(o link.Link) bool { return bare(o.URL) == bare(l.URL) }) {
			s.Links = append(s.Links, l)
		}
	}
	return true
}

func isTown(s string) bool {
	if strings.ContainsAny(s, "0123456789") || len(place.Find(s)) == 0 || len(terms.AreasIn(s)) > 0 {
		return false
	}
	for _, part := range strings.Split(s, ",") {
		if len(strings.Fields(part)) > mostTownWords {
			return false
		}
	}
	return true
}

func isWeb(url string) bool { return strings.HasPrefix(strings.ToLower(url), "http") }

func address(shown string) string {
	if isWeb(shown) {
		return strings.TrimSuffix(shown, "/")
	}
	return "https://" + strings.TrimSuffix(shown, "/")
}

// groupsOf reads a list of skills, one group for each of its lines.
func groupsOf(lines []line, longest int) []Group {
	var whole []string
	for i, l := range lines {
		text := withoutBullet(l.text)
		if text == "" {
			continue
		}
		starts := bulletRE.MatchString(l.text) || label.MatchString(text)
		if n := len(whole) - 1; n >= 0 && (openBracket(whole[n]) || strings.HasSuffix(whole[n], ",") || !starts && isFull(lines[i-1].text, longest)) {
			whole[n] += " " + text
			continue
		}
		whole = append(whole, text)
	}
	var out []Group
	for _, l := range whole {
		var g Group
		if found := label.FindString(l); found != "" {
			g.Name, l = strings.Trim(found, " :"), l[len(found):]
		}
		for _, x := range splitOutsideBrackets(betweenSkills, l) {
			if x = strings.Trim(x, " .;"); x != "" {
				g.Skills = append(g.Skills, x)
			}
		}
		if len(g.Skills) == 0 {
			continue
		}
		if n := len(out); g.Name == "" && n > 0 && out[n-1].Name == "" {
			out[n-1].Skills = append(out[n-1].Skills, g.Skills...)
			continue
		}
		out = append(out, g)
	}
	return out
}

func splitOutsideBrackets(at *regexp.Regexp, s string) []string {
	var out []string
	from := 0
	for _, m := range at.FindAllStringIndex(s, -1) {
		if strings.Count(s[:m[0]], "(") > strings.Count(s[:m[0]], ")") {
			continue
		}
		out = append(out, s[from:m[0]])
		from = m[1]
	}
	return append(out, s[from:])
}
