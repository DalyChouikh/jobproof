package writing

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/DalyChouikh/jobproof/internal/place"
	"github.com/DalyChouikh/jobproof/internal/quote"
	"github.com/DalyChouikh/jobproof/internal/terms"
)

const (
	title1   = `(?:Ms|Mrs|Mr|Mx|Miss|Frau|Herrn?|Mme|Madame|Mlle|M|Monsieur|Sra|Srta|Sr|Señora?)\.?`
	academic = `(?:(?:Dr|Prof|Ing)\.?[ \x{00a0}]+)*`
	oneName  = `\p{Lu}\p{L}*(?:['’-]\p{Lu}?\p{L}+)*`
	between  = `(?:[ \x{00a0}]+(?:von|van|de|der|den|di|da|del|la|le|el|ben|bin|ten|zu))*[ \x{00a0}]+`
)

var (
	cue = `(?:(?:(?i:contact(?: person)?|your contact|hiring manager|recruiter|recruiting contact|kontakt|kontaktperson|interlocut(?:eur|rice)|votre contact|personne à contacter|persona de contacto|contacto)[ \x{00a0}]*(?:[:–-]|\n)` +
		`|(?i:ansprechpartner(?:in|:in|\*in|\(in\)|/-?in)?(?:[ ]+ist)?)[ \x{00a0}]*:?)[ \x{00a0}\n]*)`

	verb = `(?:(?i:please contact|get in touch with|reach out to|questions\?[ ]+contact|send your application to|bewerbung an|wenden sie sich(?:[ ]+\p{Ll}+){0,3}[ ]+an|beantwortet ihnen(?:[ ]+\p{Ll}+){0,2}|adress(?:er|ez)(?: votre candidature)? à|contactez|contacta con|contacte con)[ \x{00a0}]+)`

	withTitle = regexp.MustCompile(`(?:` + cue + `|` + verb + `)(` + title1 + `)[ \x{00a0}]+(` + academic + `)(` + oneName + `(?:` + between + oneName + `){0,2})`)
	twoNames  = regexp.MustCompile(`(?:` + cue + `|` + verb + `)()(` + academic + `)(` + oneName + `(?:` + between + oneName + `){1,2})`)

	notPeople = regexp.MustCompile(`(?i)^(?:our|the|us|your|hr|human|resources?|people|talents?|acquisition|team|hiring|recruit\pL*|recrutement|careers?|department|office|service|support|sales|e-?mail|mail|phone|telephone|tel|telefon|personal\pL*|abteilung|bewerb\pL*|unser\pL*|uns|ihr\pL*|details?|information\pL*|daten|formular|form|person\pL*|ressources?|humaines|recursos|humanos|equipo|selección|jetzt|now|apply|website|linkedin|address|adresse)$`)
)

// PersonIn finds who the ad names as the contact, for the user to choose. It takes only a
// name that stands right behind words such as "Contact:".
func PersonIn(ad, company string) string {
	for _, look := range []*regexp.Regexp{withTitle, twoNames} {
		for _, m := range look.FindAllStringSubmatch(ad, -1) {
			names := strings.Fields(m[3])
			if slices.ContainsFunc(names, func(n string) bool { return notAPerson(n, company) }) {
				continue
			}
			parts := append(strings.Fields(m[1]+" "+m[2]), names...)
			if m[1] == "" {
				return strings.Join(parts, " ")
			}
			parts[0] = strings.Replace(parts[0], "Herrn", "Herr", 1)
			if len(names) == 2 && startsBig(names[0]) && startsBig(names[1]) {
				parts = slices.Delete(parts, len(parts)-2, len(parts)-1)
			}
			return strings.Join(parts, " ")
		}
	}
	return ""
}

func startsBig(s string) bool {
	first, _ := utf8.DecodeRuneInString(s)
	return unicode.IsUpper(first)
}

func notAPerson(name, company string) bool {
	return notPeople.MatchString(name) || quote.Names(company, name) || len(place.Find(name)) > 0 || len(terms.FindSkills(name)) > 0 || terms.Language(name) != ""
}
