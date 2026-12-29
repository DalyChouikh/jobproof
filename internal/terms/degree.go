package terms

import (
	"slices"

	"github.com/DalyChouikh/jobproof/internal/pattern"
)

type Degree struct{ ID, Label string }

// Degrees go from the lowest to the highest.
var Degrees = []Degree{
	{"school", "Secondary school"},
	{"vocational", "Vocational training, such as a BTS or an Ausbildung"},
	{"bachelor", "Bachelor or licence"},
	{"master", "Master or engineering degree"},
	{"phd", "PhD"},
}

var degreeRE = map[string]*pattern.Pattern{
	"school":     pattern.MustCompile(`(?i)(?:^|[^\pL])(baccalaur\w*|bac(?: scientifique| général)|abitur|high school|a-levels|matura|bachillerato|secondary school)(?:$|[^\pL])`),
	"vocational": pattern.MustCompile(`(?:^|[^\pL])(BTS|DUT|(?i:berufsausbildung|abgeschlossene ausbildung|associate degree|associate's degree|bac ?\+ ?2|vocational training))(?:$|[^\pL])`),
	"bachelor":   pattern.MustCompile(`(?:^|[^\pL])((?i:bachelors?|bachelor['’]s|b\. ?sc\.?|bsc|b\. ?eng\.?|beng|undergraduate|licence (?:en|in|fondamentale|appliquée|informatique|professionnelle)|bac ?\+ ?3)|B\.?S\.? (?:in|or|and|degree|with)|B\.?S\.?\s?[,/]\s?(?:M\.?S|MA|MEng|Ph\.?\s?D)|BA/BS|B\.S\.|BTech|BUT)(?:$|[^\pL])`),
	"master":     pattern.MustCompile(`(?:^|[^\pL])((?i:master['’]s|masters?(?: degree| of science| in | en | informatique|studium|thesis|-level| or phd|/)|(?:or|/|and|ou|oder) masters?|m\. ?sc\.?|msc|m\. ?eng\.?|meng|mba|engineering (?:degree|diploma)|engineer['’]s degree|diplôme (?:national )?d['’]ingénieur|master of engineering|école d['’]ingénieurs?|cycle (?:d['’])?ingénieur|formation (?:d['’])?ingénieur|dipl\.?-ing\.?|dipl\.?-inf\.?|bac ?\+ ?5|graduate degree)|M\.?S\.? (?:in|or|and|degree|with)|M\.?S\.?\s?[,/]\s?(?:or )?Ph\.?\s?D|M\.S\.|B\.?S\.?\s?[,/]\s?(?:or )?M\.?S\.?)(?:$|[^\pL])`),
	"phd":        pattern.MustCompile(`(?i)(?:^|[^\pL])(ph\. ?d\.?s?|phds?|doctorate|doctoral|doctorat|doktorand\w*|promovier\w*|doctorado)(?:$|[^\pL])`),
}

// FindDegrees returns the degrees a text names, the lowest first.
func FindDegrees(s string) []string {
	var out []string
	for _, d := range Degrees {
		if degreeRE[d.ID].MatchString(s) {
			out = append(out, d.ID)
		}
	}
	return out
}

// DegreeRank is 0 for a degree that isn't known.
func DegreeRank(id string) int {
	return 1 + slices.IndexFunc(Degrees, func(d Degree) bool { return d.ID == id })
}

func DegreeLabel(id string) string {
	if r := DegreeRank(id); r > 0 {
		return Degrees[r-1].Label
	}
	return ""
}
