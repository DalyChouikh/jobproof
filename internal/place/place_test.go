package place

import (
	"strings"
	"testing"
)

func TestFind(t *testing.T) {
	for text, want := range map[string]string{
		"Raleigh, US, North Carolina":     "US",
		"Remote US":                       "US",
		"US":                              "US",
		"Join us in Berlin":               "DE",
		"ABOUT US: we work from Paris":    "FR",
		"Hanover or Cologne":              "DE",
		"Utrecht, Nederland":              "NL",
		"Seoul, South Korea":              "KR",
		"Linz, Austria; Munich, Germany":  "AT DE",
		"Remote, Anywhere":                "",
		"a nice office with a good price": "",
		"Nice, Provence":                  "FR",
	} {
		if got := strings.Join(Find(text), " "); got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
}

func TestOutOfReach(t *testing.T) {
	for _, tt := range []struct{ location, homes, want string }{
		{"Remote, APAC", "TN DE", "APAC"},
		{"Remote, AMER", "TN", "AMER"},
		{"Remote, AMER", "TN CA", ""},
		{"Remote, EMEA", "TN", ""},
		{"Remote, EMEA", "EU", ""},
		{"Remote, EMEA", "IN", "EMEA"},
		{"Remote (DACH)", "TN", "DACH"},
		{"Remote (DACH)", "EU", ""},
		{"Remote, LATAM", "US", "LATAM"},
		{"Remote, EMEA or APAC", "JP", ""},
		{"Remote, Global", "TN", ""},
		{"Remote, North America", "MX", ""},
		{"Hamerstraat 1, Amsterdam", "TN", ""},
	} {
		if got := OutOfReach(tt.location, strings.Fields(tt.homes)); got != tt.want {
			t.Errorf("%s from %s: %q, want %q", tt.location, tt.homes, got, tt.want)
		}
	}
}

func TestNames(t *testing.T) {
	for codes, want := range map[string]string{
		"DE":             "Germany",
		"DE FR":          "Germany and France",
		"DE FR ES PL":    "Germany, France, Spain and Poland",
		"DE FR ES PL IT": "Germany, France, Spain and 2 more",
	} {
		if got := Names(strings.Fields(codes)); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}
