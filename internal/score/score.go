// Package score sorts jobs from 0 to 100, and never changes a verdict.
package score

import (
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/DalyChouikh/jobproof/internal/facts"
	"github.com/DalyChouikh/jobproof/internal/place"
	"github.com/DalyChouikh/jobproof/internal/posting"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/reading"
	"github.com/DalyChouikh/jobproof/internal/terms"
	"github.com/DalyChouikh/jobproof/internal/verdict"
)

type Part struct {
	Name string `json:"name"`
	Got  int    `json:"got"`
	Of   int    `json:"of"`
}

type Score struct {
	Total   int               `json:"total"`
	Parts   []Part            `json:"parts"`
	AgeLoss int               `json:"age_loss,omitempty"`
	Cap     string            `json:"cap,omitempty"`
	Missing []string          `json:"missing_skills,omitempty"`
	Unmet   []facts.SkillNeed `json:"unmet_needs,omitempty"`
	Why     string            `json:"why,omitempty"`
}

func Of(p *posting.Posting, f facts.Facts, ai *reading.Reading, r verdict.Result, u *profile.Profile, now time.Time) Score {
	var s Score
	s.Missing = missing(f.Skills, u.Skills)
	skills, unmet := known(f.SkillNeeds, u.Skills)
	s.Unmet = unmet
	track := track(p, f, ai, u)
	if ai != nil && ai.Fit != nil {
		skills, track, s.Why = ai.Fit.Skills, ai.Fit.Track, ai.Fit.Why
	}
	pt := u.Rules.Points
	add := func(name string, of int, share float64) {
		got := int(math.Round(share * float64(of)))
		s.Parts = append(s.Parts, Part{name, got, of})
		s.Total += got
	}
	add("Skills", pt.Skills, skills)
	add("Track", pt.Track, track)
	add("Start", pt.Start, share(r, "Start", 0.5))
	add("Language", pt.Language, share(r, "Language", 0.7))
	add("Location", pt.Location, location(p, r, u))

	if limit, why := languageCap(r); limit < s.Total {
		s.Total, s.Cap = limit, why
	}
	s.AgeLoss = age(p, now)
	s.Total = max(0, s.Total-s.AgeLoss)
	return s
}

const (
	enough    = 0.8 // of the needed skills, because nobody has everything
	plusSkill = 0.5
)

// known compares what the job needs with what the user knows. A plus that the user
// lacks costs nothing.
func known(needs []facts.SkillNeed, mine []string) (share float64, unmet []facts.SkillNeed) {
	got, of := 0.0, 0.0
	for _, n := range needs {
		worth := 1.0
		if n.Plus {
			worth = plusSkill
		} else {
			of++
		}
		if slices.ContainsFunc(n.AnyOf, func(s string) bool { return slices.Contains(mine, s) }) {
			got += worth
		} else {
			unmet = append(unmet, n)
		}
	}
	if of == 0 {
		return min(1, 0.5+got), unmet
	}
	return min(1, got/of/enough), unmet
}

func missing(job, mine []string) []string {
	return slices.DeleteFunc(slices.Clone(job), func(s string) bool { return slices.Contains(mine, s) })
}

func track(p *posting.Posting, f facts.Facts, ai *reading.Reading, u *profile.Profile) float64 {
	area := Area(f, ai)
	for _, a := range u.Areas {
		if a == area || a == "general" {
			return 1
		}
	}
	if area == "general" {
		return 0.8
	}
	return 0.3
}

func Area(f facts.Facts, ai *reading.Reading) string {
	if len(f.Areas) == 1 {
		return f.Areas[0]
	}
	if ai != nil && ai.Area != "" {
		return ai.Area
	}
	return "general"
}

func share(r verdict.Result, check string, notStated float64) float64 {
	worst, seen := 1.0, false
	for _, x := range r.Rows {
		if x.Check == check {
			seen = true
			worst = math.Min(worst, map[verdict.Level]float64{verdict.Can: 1, verdict.Ask: 0.5, verdict.Cant: 0}[x.Level])
		}
	}
	if !seen {
		return notStated
	}
	return worst
}

func location(p *posting.Posting, r verdict.Result, u *profile.Profile) float64 {
	wanted := false
	for _, w := range u.Places {
		if w == "anywhere" || (w == "remote" && p.Remote) {
			wanted = true
		}
	}
	for _, c := range p.Countries {
		wanted = wanted || place.Covers(u.Places, c)
	}
	if len(p.Countries) == 0 && !p.Remote {
		return 0.5
	}
	if !wanted {
		return 0.2
	}
	return 0.4 + 0.6*share(r, "Right to work", 0.5)
}

func languageCap(r verdict.Result) (int, string) {
	limit, why := 100, ""
	for _, x := range r.Rows {
		if x.Check != "Language" {
			continue
		}
		switch x.Level {
		case verdict.Cant:
			if limit > 50 {
				limit, why = 50, "a required language is missing"
			}
		case verdict.Ask:
			if limit > 65 {
				limit, why = 65, "the language isn't settled"
			}
		}
	}
	return limit, why
}

func age(p *posting.Posting, now time.Time) int {
	d, err := time.Parse("2006-01-02", p.PostedOn)
	if err != nil {
		return 0
	}
	days := int(now.Sub(d).Hours() / 24)
	loss := 15
	for _, x := range []struct{ upTo, loss int }{{14, 0}, {30, 3}, {60, 7}, {90, 10}, {180, 13}} {
		if days <= x.upTo {
			loss = x.loss
			break
		}
	}
	if s, err := time.Parse("2006-01-02", p.SeenOn); err == nil && now.Sub(s).Hours()/24 <= 10 {
		loss = min(loss, 5)
	}
	return loss
}

// Resume picks the resume to send. A title that names one area gets that area's
// resume; a general title, or one with several areas, gets the general resume.
func Resume(p *posting.Posting, f facts.Facts, ai *reading.Reading, u *profile.Profile) (name, why string) {
	if len(u.Resumes) == 0 {
		return "", ""
	}
	find := func(area string) string {
		for _, r := range u.Resumes {
			if r.Area == area {
				return r.Name
			}
		}
		return ""
	}
	general := find("general")
	if len(u.Resumes) == 1 {
		return u.Resumes[0].Name, ""
	}
	if len(f.Areas) == 1 {
		a := f.Areas[0]
		if n := find(a); n != "" {
			return n, "the title names " + terms.AreaLabel(a)
		}
		if a == "frontend" || a == "mobile" {
			if n := find("fullstack"); n != "" {
				return n, "the title names " + terms.AreaLabel(a) + ", and this is the closest one"
			}
		}
		return general, "you have no resume for " + terms.AreaLabel(a)
	}
	if len(f.Areas) > 1 {
		return general, "the title names several areas"
	}
	if ai != nil && ai.Area != "" && ai.Area != "general" {
		if n := find(ai.Area); n != "" {
			return general, fmt.Sprintf("the title is general; if nearly all the duties are %s, send %s with the job's title as headline", terms.AreaLabel(ai.Area), n)
		}
	}
	return general, "the title is general"
}
