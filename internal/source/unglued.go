package source

import (
	"regexp"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/posting"
)

var (
	gluedEnd     = regexp.MustCompile(`((?:[\pL\d]{2}|[)%€])\s?)([.!?:;])(https?://|\p{Lu}(?:[\pL\d]+|['’]))`)
	bulletSign   = regexp.MustCompile(`\s*[•●▪]\s*|\s\*\s+|: [-–] `)
	gluedBullet  = regexp.MustCompile(`([\pL\d.:;,!?)])[-–] ([\pL\d]+)`)
	halfWord     = regexp.MustCompile(`^(?:und|oder|bzw|sowie|bis|and|or|to|et|ou|y|e|o|en|of|[ABC][12])$`) // as in "Hard- und Software" or "B2- C1"
	number       = regexp.MustCompile(`^\d`)
	spacedBullet = regexp.MustCompile(` [-–] (\p{Lu})`)
	gluedNext    = regexp.MustCompile(`([\p{Ll})])((?:Dein|Ihr|Unser|Your|Our)e?|Das|Die|Was|Du|Über|Wir|Bei|Sie|Für|Eine|Zur?|Bitte|Diese|Warum|Als|Seit|Wenn|Auch|Weitere|Wer|You|What|We|The|Vous|Votre|Nous|Notre|Möchtest|Anforderungen|Vergütung|Gehalt|Benefits)\b|(\d{4})(\p{Lu}\p{Ll})|([\p{Ll})])((?:Location|Duration|Start(?: ?date)?|Standort|Dauer|Beginn|Arbeitsort|Arbeitszeit|Eintritt|Salary|Contract|Vertrag): )`)
	gluedTitle   = regexp.MustCompile(`((?:beschreibung|[Dd]escription|kenntnisse|[Aa]ufgaben|[Pp]rofil|bieten|erwartet|mitbring(?:st|en)|\b(?:wir|uns|dich|dir|bist|you|us|vous|nous)))(\p{Lu}\p{Ll})`)
	fileEnding   = regexp.MustCompile(`^(?:JS|Js|NET|Net|IO|Io)$`)
)

const manyBullets = 5 // fewer can be "Monday - Friday"

// unglued gives the text its lines back. EURES removes the line breaks of most ads and
// writes "…in Vienna.You bring", which would read as one sentence.
func unglued(description string) string {
	s := posting.HTMLText(strings.ReplaceAll(description, "\n", "<br>"))
	s = gluedEnd.ReplaceAllStringFunc(s, func(m string) string {
		x := gluedEnd.FindStringSubmatch(m)
		if fileEnding.MatchString(x[3]) {
			return m
		}
		return x[1] + x[2] + "\n" + x[3]
	})
	s = bulletSign.ReplaceAllStringFunc(s, func(m string) string {
		if m[0] == ':' {
			return ":\n- "
		}
		return "\n- "
	})
	s = gluedBullet.ReplaceAllStringFunc(s, func(m string) string {
		x := gluedBullet.FindStringSubmatch(m)
		if halfWord.MatchString(x[2]) || number.MatchString(x[1]) && number.MatchString(x[2]) {
			return m
		}
		return x[1] + "\n- " + x[2]
	})
	if len(spacedBullet.FindAllString(s, manyBullets)) == manyBullets {
		s = spacedBullet.ReplaceAllString(s, "\n- $1")
	}
	s = gluedNext.ReplaceAllString(s, "$1$3$5\n$2$4$6")
	return posting.Tidy(gluedTitle.ReplaceAllString(s, "$1\n$2"))
}
