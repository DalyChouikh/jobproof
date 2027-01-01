package web

import (
	"context"
	"errors"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/search"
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

func (s *server) changePlaces(how func(*search.Sources) (said string, err error)) (Said, error) {
	places, err := search.LoadSources(s.env.Dir)
	if err != nil {
		return Said{}, err
	}
	said, err := how(places)
	if err != nil {
		return Said{}, err
	}
	return Said{said}, nil
}
