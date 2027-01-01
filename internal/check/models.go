package check

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

var digits = regexp.MustCompile(`\d+`)

const longestVersion = 4 // digits; a longer number is a date

// familyOf splits the ID of a model, such as "claude-opus-5-6", into what stays from one
// version to the next, and the version.
func familyOf(id string) (family string, version []int) {
	for _, x := range digits.FindAllString(id, -1) {
		if n, err := strconv.Atoi(x); err == nil && len(x) <= longestVersion {
			version = append(version, n)
		}
	}
	names := strings.FieldsFunc(digits.ReplaceAllString(id, " "), func(r rune) bool { return !unicode.IsLetter(r) && r != '/' })
	return strings.Join(names, " "), version
}

// newestFirst puts the newest model of each family before all the others.
func newestFirst(models []Model) []Model {
	type newest struct {
		at      int
		version []int
	}
	families := map[string]newest{}
	for i, m := range models {
		family, version := familyOf(m.ID)
		if known, ok := families[family]; !ok || slices.Compare(version, known.version) > 0 {
			families[family] = newest{i, version}
		}
	}
	first, later := make([]Model, 0, len(models)), []Model(nil)
	for i, m := range models {
		if family, _ := familyOf(m.ID); families[family].at == i {
			first = append(first, m)
		} else {
			later = append(later, m)
		}
	}
	return append(first, later...)
}
