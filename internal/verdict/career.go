package verdict

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/DalyChouikh/jobproof/internal/career"
	"github.com/DalyChouikh/jobproof/internal/facts"
	"github.com/DalyChouikh/jobproof/internal/posting"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/terms"
)

const (
	kindOfJob     = "Kind of job"
	experience    = "Experience"
	degree        = "Degree"
	graduation    = "Graduation"
	fewestSigns   = 2 // before a job is refused for not being an internship
	monthsPerYear = 12
)

// kind compares what the job is with what the user looks for. It refuses only a
// job that nowhere speaks of an internship and shows twice that it isn't one.
func (r *Result) kind(p *posting.Posting, f facts.Facts, u *profile.Profile) {
	isIntern := f.Internship || f.WorkingStudent || f.MandatoryQuote != ""
	switch u.Looking {
	case profile.Internship:
		if isIntern {
			return
		}
		if f.InternQuote != "" {
			r.row(kindOfJob, Ask, f.InternQuote, "Only this sentence speaks of an internship; the title doesn't")
			return
		}
		var signs []string
		quote := p.Title
		if f.Senior {
			signs = append(signs, "a senior role")
		}
		if f.Permanent != "" {
			signs, quote = append(signs, "a permanent job"), f.Permanent
		}
		if f.Experience != nil && f.Experience.Years > 1 {
			signs, quote = append(signs, "a job for people with "+yearCount(f.Experience.Years)+" of experience"), f.Experience.Quote
		}
		switch {
		case len(signs) >= fewestSigns:
			r.row(kindOfJob, Cant, quote, "It's %s, and nothing in it speaks of an internship", strings.Join(signs, " and "))
		case len(signs) == 1:
			r.row(kindOfJob, Ask, quote, "It looks like %s, not an internship", signs[0])
		default:
			r.row(kindOfJob, Ask, "", "Nothing in it says that it's an internship")
		}
		r.note("internship", "Is this job also open as an internship?")
	case profile.FirstJob, profile.Job:
		if f.Internship || f.WorkingStudent {
			r.row(kindOfJob, Ask, p.Title, "It's for interns or students, and you look for a job")
		}
	case profile.Freelance:
		switch {
		case f.Freelance:
			r.row(kindOfJob, Can, "", "It's freelance or contract work")
		case f.Permanent != "":
			r.row(kindOfJob, Ask, f.Permanent, "It's a permanent job, and you look for freelance work")
		default:
			r.note("freelance", "Is this job also open to freelancers?")
		}
	}
}

func (r *Result) experience(f facts.Facts, u *profile.Profile, now time.Time) {
	if f.Experience == nil {
		if f.Senior && u.Looking != profile.Internship {
			least, _ := career.Months(u.Career, now)
			r.row(experience, Ask, "", "The title names a senior role; the jobs in your profile add up to %s", duration(least))
		}
		return
	}
	need, quote := f.Experience.Years, f.Experience.Quote
	least, most := career.Months(u.Career, now)
	switch {
	case most == 0:
		r.row(experience, Ask, quote, "It asks for %s of experience; your profile has no job with dates", yearCount(need))
	case least >= need*monthsPerYear:
		r.row(experience, Can, quote, "It asks for %s of experience; the jobs in your profile add up to %s", yearCount(need), duration(least))
	case most >= need*monthsPerYear:
		r.row(experience, Ask, quote, "It asks for %s of experience; yours is between %s and %s, because some of your jobs have no months", yearCount(need), duration(least), duration(most))
	default:
		r.row(experience, Ask, quote, "It asks for %s of experience; the jobs in your profile add up to %s", yearCount(need), duration(most))
	}
}

func (r *Result) degree(f facts.Facts, u *profile.Profile) {
	d := f.Degree
	if d == nil {
		return
	}
	need, mine := terms.DegreeLabel(d.Lowest), terms.DegreeLabel(u.Degree)
	switch {
	case u.Degree == "":
		r.row(degree, Ask, d.Quote, "It asks for this degree: %s. Your profile doesn't say which one you have", need)
	case terms.DegreeRank(u.Degree) >= terms.DegreeRank(d.Lowest):
		r.row(degree, Can, d.Quote, "It asks for this degree: %s. Yours: %s", need, mine)
	case mine == "":
		r.row(degree, Ask, d.Quote, "It asks for this degree: %s. You have none", need)
	default:
		r.row(degree, Ask, d.Quote, "It asks for this degree: %s. Yours is lower: %s", need, mine)
	}
	if last := len(r.Rows) - 1; d.Equal && r.Rows[last].Level == Ask {
		r.Rows[last].Why += ". The same experience is enough, too"
	}
}

func (r *Result) graduation(f facts.Facts, u *profile.Profile) {
	g := f.Graduation
	if g == nil || u.Study == nil {
		return
	}
	mine, err := strconv.Atoi(u.Study.Until)
	if err != nil {
		return
	}
	want := strconv.Itoa(g.From)
	switch {
	case g.To == 0:
		want += " or later"
	case g.To != g.From:
		want += " to " + strconv.Itoa(g.To)
	}
	if mine >= g.From && (g.To == 0 || mine <= g.To) {
		r.row(graduation, Can, g.Quote, "It wants people who finish in %s; you finish in %d", want, mine)
		return
	}
	r.row(graduation, Ask, g.Quote, "It wants people who finish in %s; you finish in %d", want, mine)
}

func yearCount(n int) string {
	if n == 1 {
		return "1 year"
	}
	return fmt.Sprintf("%d years", n)
}

func duration(months int) string {
	years, rest := months/monthsPerYear, months%monthsPerYear
	left := fmt.Sprintf("%d months", rest)
	if rest == 1 {
		left = "1 month"
	}
	switch {
	case years == 0:
		return left
	case rest == 0:
		return yearCount(years)
	}
	return yearCount(years) + " and " + left
}
