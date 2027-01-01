package setup

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/career"
	"github.com/DalyChouikh/jobproof/internal/place"
	"github.com/DalyChouikh/jobproof/internal/terms"
	"github.com/DalyChouikh/jobproof/internal/when"
)

const mostNamed = 3

// few names the first ones and counts the rest.
func few(items []string) string {
	if more := len(items) - mostNamed; more > 1 {
		return fmt.Sprintf("%s and %d more", strings.Join(items[:mostNamed], ", "), more)
	}
	return strings.Join(items, ", ")
}

func (a *choice) brief() string {
	if a.q.Kind == Choice {
		return a.q.label(a.Choice)
	}
	var labels []string
	for _, v := range a.Choices {
		labels = append(labels, a.q.label(v))
	}
	return few(labels)
}

func (a *home) brief() string {
	here := place.Name(a.Country)
	if slices.Equal(a.WorkIn, []string{a.Country}) {
		return here
	}
	return here + ", can work in " + place.Names(a.WorkIn)
}

func (a *study) brief() string { return a.School + ", until " + a.Until }

func (a *timing) brief() string {
	start := when.Range(a.From, a.To)
	switch {
	case a.MinMonths == 0:
		return start
	case a.MinMonths == a.MaxMonths:
		return start + ", " + monthCount(a.MinMonths)
	}
	return fmt.Sprintf("%s, %d to %d months", start, a.MinMonths, a.MaxMonths)
}

func (a *tongues) brief() string {
	var out []string
	for _, l := range a.Languages {
		out = append(out, l.Name+" "+l.Level)
	}
	return few(out)
}

func (a *places) brief() string {
	var out []string
	for _, c := range a.Places {
		switch c {
		case "remote":
			out = append(out, "Remote")
		case "anywhere":
			out = append(out, "Any country")
		default:
			out = append(out, place.Name(c))
		}
	}
	return few(out)
}

func (a *skills) brief() string { return few(a.Skills) }

func (a *never) brief() string {
	var out []string
	if a.Unpaid {
		out = append(out, "Unpaid jobs")
	}
	for _, x := range a.Areas {
		out = append(out, terms.AreaLabel(x))
	}
	return few(append(out, a.Words...))
}

func (a *files) brief() string {
	var names []string
	for _, r := range a.resumes {
		names = append(names, r.Name)
	}
	for _, f := range a.found {
		names = append(names, f.Name())
	}
	return few(names)
}

func (a *resumes) brief() string {
	var areas []string
	for _, r := range a.Resumes {
		label := terms.AreaLabel(r.Area)
		if r.Area == generalArea {
			label = "Any job"
		}
		if !slices.Contains(areas, label) {
			areas = append(areas, label)
		}
	}
	return few(areas)
}

func (a *history) brief() string {
	var out []string
	for _, k := range career.Kinds {
		n := 0
		for _, e := range a.Entries {
			if e.Kind == k {
				n++
			}
		}
		if n > 0 {
			unit := kindLabels[k].unit
			if n > 1 {
				unit = cmp.Or(kindLabels[k].units, unit+"s")
			}
			out = append(out, fmt.Sprintf("%d %s", n, unit))
		}
	}
	return strings.Join(out, ", ")
}

func (a *links) brief() string {
	var out []string
	for _, l := range a.Links {
		_, address, _ := strings.Cut(l, "://")
		out = append(out, strings.TrimSuffix(strings.TrimPrefix(address, "www."), "/"))
	}
	return few(out)
}

func (a *leastPay) brief() string {
	if l := a.least(); l != nil {
		return l.String()
	}
	return "Any pay"
}

func (a *badAnswer) brief() string { return "" }
