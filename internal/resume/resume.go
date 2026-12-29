// Package resume decides whether a job needs a resume of its own, and builds it from the
// user's closest one. It picks, sorts and shortens, and never writes a line about them.
package resume

import (
	"fmt"
	"slices"

	"github.com/DalyChouikh/jobproof/internal/place"
	"github.com/DalyChouikh/jobproof/internal/quote"
	"github.com/DalyChouikh/jobproof/internal/score"
	"github.com/DalyChouikh/jobproof/internal/terms"
)

// Need says which resume to send for a job.
type Need struct {
	Needed bool
	Why    string
	Send   string   // the user's own file that fits best
	Absent []string // named in the ad, true, and not in that file
}

// Look compares what the user has and the ad asks for with the text of the file that
// would go out.
func Look(s score.Score, sent, text string) Need {
	n := Need{Send: sent}
	if sent == "" {
		n.Needed, n.Why = true, "You have no resume file yet."
		return n
	}
	var musts, pluses []string
	in := terms.FindSkills(text)
	for _, m := range s.Met {
		switch {
		case slices.Contains(in, m.Skill) || quote.Names(text, m.Skill) || slices.Contains(n.Absent, m.Skill):
			continue
		case m.Plus:
			pluses = append(pluses, m.Skill)
		default:
			musts = append(musts, m.Skill)
		}
		n.Absent = append(n.Absent, m.Skill)
	}
	switch {
	case len(musts) > 0:
		n.Needed = true
		n.Why = fmt.Sprintf("%s doesn't say %s. You have it and the ad names it.", sent, place.Join(musts, "or"))
	case len(pluses) > 0:
		n.Why = fmt.Sprintf("%s has everything that the ad needs from you. It only leaves out %s, which is a plus.", sent, place.Join(pluses, "and"))
	default:
		n.Why = sent + " already says everything you have that the ad names."
	}
	return n
}
