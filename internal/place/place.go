// Package place turns written places ("Tunisie", "Munich", "the rest of the EU")
// into ISO country codes.
package place

import (
	_ "embed"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"
)

//go:embed countries.tsv
var countriesTSV string

// EU stands for any member state of the European Union.
const EU = "EU"

var euMembers = strings.Fields("AT BE BG HR CY CZ DK EE FI FR DE GR HU IE IT LV LT LU MT NL PL PT RO SK SI ES SE")

var english = map[string]string{EU: "the EU"}

var names = map[string]string{
	"uk": "GB", "u.k.": "GB", "great britain": "GB", "england": "GB", "scotland": "GB", "wales": "GB",
	"usa": "US", "u.s.": "US", "u.s.a.": "US", "america": "US", "holland": "NL", "the netherlands": "NL", "nederland": "NL",
	"czech republic": "CZ", "turkey": "TR", "türkiye": "TR", "uae": "AE", "emirates": "AE", "south korea": "KR", "korea": "KR",
	"eu": EU, "european union": EU, "europe": EU, "rest of the eu": EU, "union européenne": EU, "europäische union": EU, "l'ue": EU, "schengen": EU,
}

var cities = map[string]string{}

func init() {
	for _, line := range strings.Split(strings.TrimSpace(strings.ReplaceAll(countriesTSV, "\r", "")), "\n") {
		f := strings.Split(line, "\t")
		english[f[0]] = f[1]
		for _, n := range f[1:] {
			if n != "" {
				names[strings.ToLower(n)] = f[0]
			}
		}
	}
	for code, list := range map[string]string{
		"DE": "berlin,munich,münchen,hamburg,frankfurt,cologne,köln,stuttgart,düsseldorf,dusseldorf,leipzig,dresden,hannover,hanover,nuremberg,nürnberg,karlsruhe,mannheim,heidelberg,bonn,darmstadt,aachen,freiburg,potsdam,walldorf,brandenburg,bavaria,bayern,hessen,saxony,sachsen",
		"FR": "paris,lyon,marseille,toulouse,nice,nantes,bordeaux,lille,rennes,strasbourg,grenoble,montpellier,sophia antipolis,rousset,île-de-france,ile-de-france",
		"ES": "madrid,barcelona,valencia,seville,sevilla,málaga,malaga,bilbao,zaragoza,catalonia",
		"PL": "warsaw,warszawa,krakow,kraków,cracow,wroclaw,wrocław,gdansk,gdańsk,poznan,poznań,lodz,łódź,katowice",
		"NL": "amsterdam,rotterdam,utrecht,eindhoven,the hague,delft", "BE": "brussels,bruxelles,antwerp,ghent,leuven",
		"AT": "vienna,wien,graz,linz,salzburg", "CH": "zurich,zürich,geneva,genève,lausanne,basel,zug",
		"IT": "milan,milano,rome,roma,turin,torino,bologna", "PT": "lisbon,lisboa,porto,braga",
		"IE": "dublin,cork,galway", "GB": "london,manchester,cambridge,oxford,edinburgh,bristol",
		"SE": "stockholm,gothenburg,göteborg,malmö,malmo", "DK": "copenhagen,københavn,aarhus", "FI": "helsinki,espoo,tampere",
		"NO": "oslo,bergen,trondheim", "CZ": "prague,praha,brno", "HU": "budapest", "RO": "bucharest,cluj,cluj-napoca", "GR": "athens,thessaloniki",
		"LU": "luxembourg city", "EE": "tallinn,tartu", "LT": "vilnius,kaunas", "LV": "riga", "BG": "sofia", "HR": "zagreb",
		"TN": "tunis,sousse,sfax,monastir,ariana,ben arous,bizerte,nabeul", "MA": "casablanca,rabat,tangier,marrakech", "DZ": "algiers,oran", "EG": "cairo",
		"US": "new york,san francisco,boston,seattle,austin,chicago,los angeles,arizona,california,colorado,florida,illinois,maryland,massachusetts,michigan,minnesota,new jersey,north carolina,ohio,oregon,pennsylvania,tennessee,texas,utah,virginia,washington", "CA": "toronto,montreal,montréal,vancouver", "IN": "bangalore,bengaluru,hyderabad,mumbai,delhi,pune",
		"AE": "dubai,abu dhabi", "SG": "singapore",
	} {
		for _, c := range strings.Split(list, ",") {
			cities[c] = code
		}
	}
}

// Countries returns every country code, sorted by English name.
func Countries() []string {
	var out []string
	for code := range english {
		if code != EU {
			out = append(out, code)
		}
	}
	sort.Slice(out, func(a, b int) bool { return english[out[a]] < english[out[b]] })
	return out
}

func Name(code string) string {
	if n, ok := english[code]; ok {
		return n
	}
	return code
}

func Names(codes []string) string {
	const most = 4
	var out []string
	for i, c := range codes {
		if i == most-1 && len(codes) > most {
			out = append(out, fmt.Sprintf("%d more", len(codes)-i))
			break
		}
		out = append(out, Name(c))
	}
	return Join(out, "and")
}

func Join(items []string, word string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	}
	return strings.Join(items[:len(items)-1], ", ") + " " + word + " " + items[len(items)-1]
}

func Code(s string) string {
	s = strings.ToLower(strings.TrimSpace(strings.Trim(s, ".,;")))
	s = strings.TrimPrefix(s, "the ")
	if c, ok := names[s]; ok {
		return c
	}
	if u := strings.ToUpper(s); len(u) == 2 {
		if _, ok := english[u]; ok {
			return u
		}
	}
	return ""
}

// Find returns every country named in the text, directly or through a city, in
// the order they appear.
func Find(text string) []string {
	return find(text, true)
}

func FindCountries(text string) []string { return find(text, false) }

var cityOfNice = regexp.MustCompile(`\b(?:Nice|NICE)\b`)

// inCapitals tells the country from the word in "join us" and "ABOUT US".
var inCapitals = regexp.MustCompile(`(?:^|[,;/(–-]\s*|\p{Ll}\s)(US)(?:$|[^\pL])`)

func find(text string, withCities bool) []string {
	low := strings.ToLower(text)
	type hit struct {
		at, end int
		code    string
	}
	var hits []hit
	look := func(m map[string]string) {
		for n, code := range m {
			if len(n) < 2 || (len(n) == 2 && n != "eu" && n != "uk") || n == "nice" && !cityOfNice.MatchString(text) {
				continue
			}
			for from := 0; ; {
				i := strings.Index(low[from:], n)
				if i < 0 {
					break
				}
				i += from
				from = i + len(n)
				if boundary(low, i, from) {
					hits = append(hits, hit{i, from, code})
				}
			}
		}
	}
	look(names)
	for _, m := range inCapitals.FindAllStringSubmatchIndex(text, -1) {
		hits = append(hits, hit{m[2], m[3], "US"})
	}
	if withCities {
		look(cities)
	}
	// Longest match first at the same place, so "South Korea" beats "Korea".
	sort.Slice(hits, func(a, b int) bool {
		if hits[a].at != hits[b].at {
			return hits[a].at < hits[b].at
		}
		return hits[a].end > hits[b].end
	})
	var out []string
	end := -1
	for _, h := range hits {
		if h.at < end {
			continue
		}
		end = h.end
		if !Has(out, h.code) {
			out = append(out, h.code)
		}
	}
	return out
}

func boundary(s string, from, to int) bool {
	before, after := ' ', ' '
	if from > 0 {
		before = lastRune(s[:from])
	}
	for _, r := range s[to:] {
		after = r
		break
	}
	return !unicode.IsLetter(before) && !unicode.IsLetter(after)
}

func lastRune(s string) rune {
	r := []rune(s[max(0, len(s)-4):])
	return r[len(r)-1]
}

func Has(list []string, code string) bool {
	for _, c := range list {
		if c == code {
			return true
		}
	}
	return false
}

func InEU(code string) bool { return Has(euMembers, code) }

// Covers reports whether a list such as ["TN","EU"] includes country.
func Covers(list []string, country string) bool {
	return Has(list, country) || (InEU(country) && Has(list, EU))
}

const (
	northAmerica = "US CA MX"
	latinAmerica = "MX BR AR CL CO PE UY PY BO EC VE CR PA GT HN SV NI DO CU"
	asiaPacific  = "AU NZ SG HK JP KR CN TW IN ID MY PH TH VN PK BD LK NP KH"
)

// region holds the countries in it or, for EMEA, the ones that aren't.
type region struct{ in, out []string }

var regions = map[string]region{
	"amer": {in: strings.Fields(northAmerica + " " + latinAmerica)}, "americas": {in: strings.Fields(northAmerica + " " + latinAmerica)},
	"north america": {in: strings.Fields(northAmerica)}, "latam": {in: strings.Fields(latinAmerica)}, "latin america": {in: strings.Fields(latinAmerica)},
	"apac": {in: strings.Fields(asiaPacific)}, "emea": {out: strings.Fields(northAmerica + " " + latinAmerica + " " + asiaPacific)},
	"dach": {in: strings.Fields("DE AT CH LI")}, "benelux": {in: strings.Fields("BE NL LU")}, "nordics": {in: strings.Fields("DK SE NO FI IS")},
}

var regionName = regexp.MustCompile(`(?i)(?:^|[^\pL])(amer|americas|north america|latam|latin america|apac|emea|dach|benelux|nordics)(?:$|[^\pL])`)

func (r region) holds(country string) bool {
	if r.out != nil {
		return !Has(r.out, country)
	}
	return Has(r.in, country) || country == EU && slices.ContainsFunc(r.in, InEU)
}

// OutOfReach returns the region that a job is listed for, such as "APAC", when none
// of the user's countries is in it.
func OutOfReach(location string, homes []string) string {
	first := ""
	for _, m := range regionName.FindAllStringSubmatch(location, -1) {
		if slices.ContainsFunc(homes, regions[strings.ToLower(m[1])].holds) {
			return ""
		}
		if first == "" {
			first = m[1]
		}
	}
	return first
}
