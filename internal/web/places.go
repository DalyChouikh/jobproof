package web

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/search"
	"github.com/DalyChouikh/jobproof/internal/sentence"
	"github.com/DalyChouikh/jobproof/internal/source"
)

type (
	Trial struct {
		Says    string    `json:"says"`
		Read    []ReadJob `json:"read"`
		Caution string    `json:"caution,omitzero"`
	}
	ReadJob struct {
		Title    string `json:"title"`
		Company  string `json:"company"`
		Location string `json:"location"`
	}
	SiteVisit struct {
		Visit
		Offered bool `json:"offered"`
	}
	NewSite struct {
		Work int64  `json:"work"`
		Kind string `json:"kind"`
	}
	Said struct {
		Text string `json:"text"`
	}
	// Place is a job site that a search looks in, or leaves out.
	Place struct {
		Name  string `json:"name"`
		Link  string `json:"link,omitzero"`
		About string `json:"about"`
		Own   bool   `json:"own"` // added by the user
		On    bool   `json:"on"`
	}
	PlaceName struct {
		Name string `json:"name"`
	}
	PlaceTurn struct {
		PlaceName
		On bool `json:"on"`
	}
)

// trySite finds out how to search a site. The user decides afterwards if it's added.
func (s *server) trySite(_ context.Context, in SiteVisit) (WorkID, error) {
	link := strings.TrimSpace(in.Link.Link)
	return WorkID{s.work.start(Work{Kind: Trying, Link: link, Window: in.Window}, func(ctx context.Context, change func(func(*Work))) error {
		t, err := s.env.Reader.Try(ctx, link)
		if err != nil {
			change(func(w *Work) { w.Next = search.AfterFailure(in.Offered) })
			return err
		}
		said := &Trial{Says: t.String(), Caution: t.Caution()}
		for _, p := range t.Read {
			said.Read = append(said.Read, ReadJob{p.Title, p.Company, p.Location})
		}
		change(func(w *Work) { w.trial, w.Trial, w.Next = t, said, search.AfterTrial(t) })
		return nil
	})}, nil
}

func (s *server) addSite(_ context.Context, in NewSite) (Said, error) {
	w := s.work.get(in.Work)
	if w == nil || w.trial == nil {
		return Said{}, errors.New("try the site again first")
	}
	return s.changePlaces(func(x *search.Sources) (string, error) { return x.AddAs(w.trial, in.Kind) })
}

func (s *server) neverAsk(_ context.Context, in Link) (Said, error) {
	site := s.newSite(in.Link)
	if site == "" {
		return Said{}, errors.New("I don't ask about this site")
	}
	return s.changePlaces(func(x *search.Sources) (string, error) { return x.Leave(site) })
}

func (s *server) places(context.Context, None) ([]Place, error) {
	sources, err := search.LoadSources(s.env.Dir)
	if err != nil {
		return nil, err
	}
	var out []Place
	for _, p := range sources.Places() {
		p.About = sentence.Capital(p.About)
		out = append(out, Place(p))
	}
	return out, nil
}

func (s *server) turnPlace(_ context.Context, in PlaceTurn) (Said, error) {
	return s.changePlaces(func(x *search.Sources) (string, error) { return x.Turn(in.Name, in.On) })
}

func (s *server) dropPlace(_ context.Context, in PlaceName) (Said, error) {
	return s.changePlaces(func(x *search.Sources) (string, error) {
		if i := slices.IndexFunc(x.Sites, func(y source.Site) bool { return y.Name == in.Name }); i >= 0 {
			s.dropped = x.Sites[i]
		}
		return x.Drop(in.Name)
	})
}

// keepPlace takes the last dropPlace back.
func (s *server) keepPlace(context.Context, None) (Said, error) {
	if s.dropped.Name == "" {
		return Said{}, errors.New("this can't be taken back any more")
	}
	return s.changePlaces(func(x *search.Sources) (string, error) {
		name, err := x.Add(s.dropped)
		return "I look in " + name + " again.", err
	})
}

func (s *server) changePlaces(how func(*search.Sources) (said string, err error)) (Said, error) {
	places, err := search.LoadSources(s.env.Dir)
	if err != nil {
		return Said{}, err
	}
	said, err := how(places)
	if err != nil {
		return Said{}, err
	}
	s.changed()
	return Said{said}, nil
}
