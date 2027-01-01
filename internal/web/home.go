package web

import (
	"context"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"slices"

	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/setup"
	"github.com/DalyChouikh/jobproof/internal/wish"
)

type (
	Theme    string
	Material string
)

const (
	System Theme = "system"
	Light  Theme = "light"
	Dark   Theme = "dark"

	Liquid  Material = "liquid"
	Frosted Material = "frosted"
	Solid   Material = "solid"
)

var (
	themes    = []Theme{System, Light, Dark}
	materials = []Material{Liquid, Frosted, Solid}
)

const lookFile = "look.json"

type (
	// Look is kept in the user's folder, because a browser forgets it with each new address.
	Look struct {
		Theme Theme    `json:"theme"`
		Glass Material `json:"glass,omitzero"`
	}
	Reader struct {
		Name   string `json:"name"`
		Always bool   `json:"always"`
	}
	Start struct {
		Version    string        `json:"version"`
		SetupDone  bool          `json:"setupDone"`
		Opens      setup.Opening `json:"opens"`
		LookingFor []string      `json:"lookingFor"`
		AI         *Reader       `json:"ai"`
		Look       Look          `json:"look"`
	}
)

func (s *server) start(context.Context, None) (Start, error) {
	session, err := s.session()
	if err != nil {
		return Start{}, err
	}
	out := Start{Version: s.env.Version, SetupDone: session.Finished(), Opens: session.Opens(), Look: s.look()}
	if out.SetupDone {
		p := session.Profile()
		out.LookingFor, out.AI = wish.Of(p, s.env.Now()).Parts(), s.reader(p.AI)
	}
	return out, nil
}

func (s *server) reader(ai profile.AI) *Reader {
	if ai.Use == "" {
		return nil
	}
	return &Reader{check.LabelOf(s.env.Desk.Agents, ai), ai.Always}
}

func (s *server) look() Look {
	var l Look
	if b, err := os.ReadFile(filepath.Join(s.env.Dir, lookFile)); err == nil {
		_ = json.Unmarshal(b, &l)
	}
	if !slices.Contains(themes, l.Theme) {
		l.Theme = System
	}
	return l
}

func (s *server) saveLook(_ context.Context, l Look) (None, error) {
	if !slices.Contains(themes, l.Theme) || l.Glass != "" && !slices.Contains(materials, l.Glass) {
		return None{}, errors.New("the page sent a look that I don't know")
	}
	b, err := json.Marshal(l)
	if err != nil {
		return None{}, err
	}
	if err := os.MkdirAll(s.env.Dir, 0o700); err != nil {
		return None{}, err
	}
	return None{}, os.WriteFile(filepath.Join(s.env.Dir, lookFile), b, 0o600)
}
