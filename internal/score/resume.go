package score

import (
	"fmt"
	"slices"

	"github.com/DalyChouikh/jobproof/internal/facts"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/terms"
)

// Resume picks the file to send: one made for this kind of work, and among those
// the one that names the most of what the job needs. It returns nil without any.
func Resume(f facts.Facts, u *profile.Profile) (best *profile.Resume, why string) {
	if len(u.Resumes) == 0 {
		return nil, ""
	}
	if len(u.Resumes) == 1 {
		return &u.Resumes[0], ""
	}
	of := func(areas ...string) []*profile.Resume {
		var out []*profile.Resume
		for i := range u.Resumes {
			if slices.Contains(areas, u.Resumes[i].Area) {
				out = append(out, &u.Resumes[i])
			}
		}
		return out
	}
	named, reason := of(f.Areas...), ""
	switch {
	case len(f.Areas) == 0:
		reason = "the title is general"
	case len(named) > 0 && f.AreaQuote != "":
		reason = "the ad is about " + terms.AreaLabel(named[0].Area)
	case len(named) > 0:
		reason = "the title names " + terms.AreaLabel(named[0].Area)
	default:
		if slices.ContainsFunc(f.Areas, func(a string) bool { return a == "frontend" || a == "mobile" }) {
			named = of("fullstack")
		}
		reason = "you have no resume for " + terms.AreaLabel(f.Areas[0])
		if len(named) > 0 {
			reason += ", and this is the closest one"
		}
	}
	if len(named) == 0 {
		named = of("general")
		for i := range u.Resumes {
			if u.Resumes[i].Area != "general" {
				named = append(named, &u.Resumes[i])
			}
		}
	}
	most, tie := -1, false
	for _, r := range named {
		n, _ := names(r, f)
		if n > most {
			best, most, tie = r, n, false
		} else if n == most {
			tie = true
		}
	}
	if _, needed := names(best, f); len(named) > 1 && !tie && needed > 0 {
		reason += fmt.Sprintf(", and this one names the most of what it needs (%d of %d)", most, needed)
	}
	return best, reason
}

func names(r *profile.Resume, f facts.Facts) (n, needed int) {
	for _, need := range f.SkillNeeds {
		if need.Plus {
			continue
		}
		needed++
		if slices.ContainsFunc(need.AnyOf, func(s string) bool { return has(r.Skills, s) }) {
			n++
		}
	}
	return n, needed
}
