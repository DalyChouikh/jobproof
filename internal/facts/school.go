package facts

import (
	"regexp"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/place"
)

var (
	schoolPlace    = regexp.MustCompile(`(?i)(?:universit\w*|hochschule|school|college|école|uni|institution)\b[^.;]{0,30}?\b(?:in|at|of|à|en|der|de)\b\s+([^.;]{2,60})`)
	nationalSchool = regexp.MustCompile(`(?i)\b(german|french|spanish|polish|dutch|italian|eu|european|deutschen?)\s+(?:universit\w*|hochschule|school|college)`)
)

// SchoolPlace returns the countries where a sentence wants the user to be
// enrolled: "a university in Berlin or Brandenburg" gives Germany.
func SchoolPlace(sentence string) []string {
	var out []string
	if m := schoolPlace.FindStringSubmatch(sentence); m != nil {
		out = place.Find(m[1])
	}
	if m := nationalSchool.FindStringSubmatch(sentence); m != nil {
		c := map[string]string{"german": "DE", "deutsche": "DE", "deutschen": "DE", "french": "FR", "spanish": "ES", "polish": "PL", "dutch": "NL", "italian": "IT", "eu": place.EU, "european": place.EU}[strings.ToLower(m[1])]
		if c != "" && !place.Has(out, c) {
			out = append(out, c)
		}
	}
	return out
}
