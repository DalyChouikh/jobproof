package search

import (
	"github.com/DalyChouikh/jobproof/internal/ask"
	"github.com/DalyChouikh/jobproof/internal/source"
)

// What the user can say about a site that isn't searched yet.
const (
	TryIt     = "try"
	OtherLink = "link"
	NotNow    = "no"
	NeverAsk  = "never"
)

func AskSite(typed string) *ask.Field {
	return &ask.Field{Ask: "Which site?", Hint: "Paste the link of its list of jobs, of a search you made there, or of one job.", Example: "https://jobs.example.com/jobs", Picked: []string{typed}}
}

// Offer comes after a job from a new site.
func Offer(site string) *ask.Field {
	return &ask.Field{
		Ask:  "Look for jobs on " + site + " too?",
		Hint: "This job is from there, and I don't search it yet. I try it first and show you what I find.",
		Options: []ask.Option{
			{Value: TryIt, Label: "Yes, try it"},
			{Value: NotNow, Label: "Not now"},
			{Value: NeverAsk, Label: "No, and don't ask again about this site"},
		},
	}
}

// AfterFailure comes after a site that can't be searched. It can offer to stop asking only
// about a site that it asked about.
func AfterFailure(offered bool) *ask.Field {
	f := &ask.Field{Ask: "I can't look for jobs there. What now?", Options: []ask.Option{{Value: OtherLink, Label: "Try another link of the site"}, {Value: NotNow, Label: "Leave it"}}}
	if offered {
		f.Options = append(f.Options, ask.Option{Value: NeverAsk, Label: "Leave it, and don't ask again about this site"})
	}
	return f
}

// AfterTrial asks what the site is, with a source.Kind as the answer, or NotNow.
func AfterTrial(t *source.Trial) *ask.Field {
	company, no := string(source.OneCompany), ask.Option{Value: NotNow, Label: "Don't add it"}
	if t.Site.Way == source.BySystem {
		return &ask.Field{Ask: "Look for jobs at " + t.Site.Name + " too?", Options: []ask.Option{{Value: company, Label: "Yes, add it"}, no}}
	}
	return &ask.Field{Ask: "What is this site?", Picked: []string{string(t.Site.Kind)}, Options: []ask.Option{
		{Value: string(source.JobBoard), Label: "A job board, with jobs of many companies"},
		{Value: company, Label: "The website of one company"},
		no,
	}}
}

// AddAs saves a site that was tried, as what the user says it is, and tells them.
func (s *Sources) AddAs(t *source.Trial, kind string) (said string, err error) {
	name, err := s.Add(t.Site.As(source.Kind(kind)))
	return "Added. I look for jobs on " + name + " from now on.", err
}

// Leave stops asking about a site, and tells the user.
func (s *Sources) Leave(site string) (said string, err error) {
	return "I won't ask about " + site + " again.", s.DontAsk(site)
}

// Turn looks in a place, or leaves it out, and tells the user.
func (s *Sources) Turn(name string, on bool) (said string, err error) {
	if on {
		return "I look in " + name + " again.", s.Switch(name, true)
	}
	return "I leave out " + name + " from now on.", s.Switch(name, false)
}

// Drop forgets a place that the user added, and tells them.
func (s *Sources) Drop(name string) (said string, err error) {
	return "Removed " + name + ".", s.Remove(name)
}
