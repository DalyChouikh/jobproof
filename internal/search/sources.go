package search

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/goccy/go-yaml"

	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/source"
)

const (
	sourcesFile = "sources.yaml"
	sourcesHead = `# Where jobproof looks for jobs. To change it, press w in a search, or run "jobproof sources".
# sites: the ones you added, and how to find the jobs there.
# off: the places that a search leaves out.
# never_ask: sites that you don't want to be asked about.
`
)

// Sources is what the user changed about where a search looks.
type Sources struct {
	Sites    []source.Site `yaml:"sites,omitempty"`
	Off      []string      `yaml:"off,omitempty"`
	NeverAsk []string      `yaml:"never_ask,omitempty"`
	dir      string
}

// Place is somewhere a search can look.
type Place struct {
	Name, Link, About string
	Own               bool // added by the user
	On                bool
}

func LoadSources(dir string) (*Sources, error) {
	s := &Sources{dir: dir}
	b, err := os.ReadFile(filepath.Join(dir, sourcesFile))
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := yaml.Unmarshal(profile.Clean(b), s); err != nil {
		return nil, fmt.Errorf("%s can't be read: %w", sourcesFile, err)
	}
	for i, x := range s.Sites {
		s.Sites[i].Name = cmp.Or(x.Name, hostOf(x.Link), x.At)
	}
	return s, nil
}

func (s *Sources) save() error {
	b, err := yaml.Marshal(s)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	return profile.WriteFile(filepath.Join(s.dir, sourcesFile), sourcesHead+string(b))
}

func (s *Sources) On(name string) bool { return !contains(s.Off, name) }

func (s *Sources) Places() []Place {
	var out []Place
	for _, x := range s.Sites {
		about := "a job board you added"
		if x.Kind == source.OneCompany {
			about = "a company you added"
		}
		out = append(out, Place{x.Name, x.Link, about, true, s.On(x.Name)})
	}
	for _, b := range source.Known {
		out = append(out, Place{b.Name, b.Home, b.About, false, s.On(b.Name)})
	}
	return out
}

// Add saves a site that was tried. A second time, it takes the place of the first. It
// returns the name, which can get longer to tell two sites apart.
func (s *Sources) Add(x source.Site) (string, error) {
	s.Sites = slices.DeleteFunc(s.Sites, func(old source.Site) bool { return old.At == x.At })
	name := x.Name
	for n := 1; slices.ContainsFunc(s.Places(), func(p Place) bool { return strings.EqualFold(p.Name, x.Name) }); n++ {
		if x.Name = fmt.Sprintf("%s (%s)", name, hostOf(x.Link)); n > 1 {
			x.Name = fmt.Sprintf("%s (%s, %d)", name, hostOf(x.Link), n)
		}
	}
	s.Sites = append(s.Sites, x)
	s.Off = without(s.Off, x.Name)
	return x.Name, s.save()
}

func (s *Sources) Switch(name string, on bool) error {
	p, err := s.find(name)
	if err != nil {
		return err
	}
	s.Off = without(s.Off, p.Name)
	if !on {
		s.Off = append(s.Off, p.Name)
	}
	return s.save()
}

func (s *Sources) Remove(name string) error {
	p, err := s.find(name)
	if err != nil {
		return err
	}
	if !p.Own {
		return fmt.Errorf("%s came with jobproof. You can switch it off instead", p.Name)
	}
	s.Sites = slices.DeleteFunc(s.Sites, func(x source.Site) bool { return x.Name == p.Name })
	s.Off = without(s.Off, p.Name)
	return s.save()
}

func (s *Sources) find(name string) (Place, error) {
	var names []string
	for _, p := range s.Places() {
		if strings.EqualFold(p.Name, name) {
			return p, nil
		}
		names = append(names, p.Name)
	}
	return Place{}, fmt.Errorf("I don't look in %q. The places are: %s", name, strings.Join(names, ", "))
}

// NewSite returns the site of a job when it could be a new place to look in, or "".
func (s *Sources) NewSite(link string) string {
	host := hostOf(link)
	switch {
	case host == "", source.KnownAs(link) != "", source.NeverOpened(link), contains(s.NeverAsk, host):
		return ""
	case slices.ContainsFunc(s.Sites, func(x source.Site) bool { return hostOf(x.Link) == host }):
		return ""
	}
	return host
}

func (s *Sources) DontAsk(site string) error {
	if host := hostOf(site); host != "" {
		site = host
	}
	if !contains(s.NeverAsk, site) {
		s.NeverAsk = append(s.NeverAsk, site)
	}
	return s.save()
}

func hostOf(link string) string {
	u, err := url.Parse(link)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
}

func contains(list []string, name string) bool {
	return slices.ContainsFunc(list, func(x string) bool { return strings.EqualFold(x, name) })
}

func without(list []string, name string) []string {
	return slices.DeleteFunc(list, func(x string) bool { return strings.EqualFold(x, name) })
}
