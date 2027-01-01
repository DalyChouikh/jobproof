package web

import (
	"context"
	"time"

	"github.com/DalyChouikh/jobproof/internal/ask"
	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/profile"
)

type (
	// Looking asks the programs for their state, which takes some seconds.
	Looking struct {
		Look bool `json:"look"`
	}
	AIs struct {
		Use      string      `json:"use"`
		Always   bool        `json:"always"`
		Programs []AIProgram `json:"programs"`
	}
	AIProgram struct {
		ID       string          `json:"id"`
		Name     string          `json:"name"`
		State    check.Readiness `json:"state"`
		Says     string          `json:"says"`
		Caution  string          `json:"caution"`
		Model    check.Model     `json:"model"`
		AskModel *ask.Field      `json:"askModel"`
		Needs    string          `json:"needs"`
		Page     string          `json:"page"`
		Steps    []check.Step    `json:"steps"`
	}
	// Chosen has no ID when no AI should read the jobs.
	Chosen struct {
		ID     string `json:"id"`
		Model  string `json:"model"`
		Always bool   `json:"always"`
	}
	AIModel struct {
		ID    string `json:"id"`
		Model string `json:"model"`
	}
)

func (s *server) programs(ctx context.Context, in Looking) (AIs, error) {
	p, err := profile.Load(s.env.Dir)
	if err != nil {
		return AIs{}, err
	}
	all := check.Programs(s.env.Desk.Agents, p.AI.Models)
	if in.Look {
		all = check.Look(ctx, s.env.Desk.Agents, p.AI.Models)
	}
	out := AIs{Use: p.AI.Use, Always: p.AI.Always}
	for _, x := range all {
		how := x.Setup()
		out.Programs = append(out.Programs, AIProgram{
			x.ID(), x.Name(), x.State, x.State.String(), x.Caution(), x.Model, x.AskModel(), how.Needs, how.Page, how.Steps(x.State),
		})
	}
	return out, nil
}

func (s *server) chooseAI(_ context.Context, in Chosen) (None, error) {
	p, err := profile.Load(s.env.Dir)
	if err != nil {
		return None{}, err
	}
	now := check.UseNone(p.AI)
	if in.ID != "" {
		by, err := check.Choose(s.env.Desk.Agents, in.ID, map[string]string{in.ID: in.Model})
		if err != nil {
			return None{}, err
		}
		now = check.Use(p.AI, *by, in.Always)
	}
	if err := s.env.Desk.SaveAI(now); err != nil {
		return None{}, err
	}
	s.changed()
	return None{}, nil
}

func (s *server) tryAI(ctx context.Context, in AIModel) (Said, error) {
	by, err := check.Choose(s.env.Desk.Agents, in.ID, map[string]string{in.ID: in.Model})
	if err != nil {
		return Said{}, err
	}
	if err := s.turn.take(ctx); err != nil {
		return Said{}, err
	}
	defer s.turn.leave()
	began := time.Now()
	who, err := by.Try(ctx)
	if err != nil {
		return Said{}, err
	}
	return Said{check.Worked(who, time.Since(began))}, nil
}
