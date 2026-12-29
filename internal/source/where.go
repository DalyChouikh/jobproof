package source

import (
	"regexp"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/place"
)

var (
	placeLabel = regexp.MustCompile(`(?i)^[^\pL]*(?:(?:job|work|office|primary)?\s*locations?|place of work|standorte?|arbeitsort|einsatzort|dienstort|lieux?(?: de travail)?|localisation|ubicación|localización|lugar(?: de trabajo)?|lokalizacja|miejsce pracy|locatie|standplaats|sede|arbetsort|local(?: de trabalho)?)\s*(?::\s*(.*))?$`)
	placeName  = regexp.MustCompile(`^(?:(?:\p{Lu}[\pL'’.]*|de|del|la|le|les|en|sur|am|an|der|of|upon)(?:[ /-]+|$))+$`)
	pin        = regexp.MustCompile(`📍\s*([^📍]+)$`)
)

const (
	longestPlace    = 80
	linesUnderTitle = 3
)

// placeIn finds where the job is on a page that has no data about it: after a label
// such as "Location:" or a pin, or in a line under the title such as "Paris, France".
// Anything less clear could be a customer or another office.
func placeIn(text, title string) string {
	var lines []string
	for _, l := range strings.Split(text, "\n") {
		if l = strings.TrimSpace(strings.TrimLeft(l, "-•* ")); l != "" {
			lines = append(lines, l)
		}
	}
	for i, l := range lines {
		value := ""
		if m := placeLabel.FindStringSubmatch(l); m != nil {
			if value = m[1]; value == "" && i+1 < len(lines) {
				value = lines[i+1]
			}
		} else if m := pin.FindStringSubmatch(l); m != nil {
			value = m[1]
		}
		if value = strings.TrimSpace(value); len([]rune(value)) <= longestPlace && (len(place.Find(value)) > 0 || remote.MatchString(value)) {
			return value
		}
	}
	for i, l := range lines {
		if title == "" || !strings.EqualFold(l, title) {
			continue
		}
		for _, under := range lines[i+1 : min(i+1+linesUnderTitle, len(lines))] {
			if namesPlace(under) {
				return under
			}
		}
	}
	return ""
}

func namesPlace(line string) bool {
	comma := strings.LastIndex(line, ",")
	if comma < 0 || len([]rune(line)) > longestPlace {
		return false
	}
	for _, part := range strings.Split(line[:comma], ",") {
		if !placeName.MatchString(strings.TrimSpace(part)) {
			return false
		}
	}
	// "San Francisco, CA" isn't in Canada, so two letters don't name a country here.
	country := strings.TrimSpace(line[comma+1:])
	return len(country) > 2 && place.Code(country) != ""
}
