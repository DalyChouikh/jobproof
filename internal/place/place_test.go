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
