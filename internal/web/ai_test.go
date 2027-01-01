package web

import (
	"errors"
	"slices"
	"testing"

	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/profile"
)

func TestChooseAnAI(t *testing.T) {
	v := visit(t)
	for _, look := range []bool{false, true} {
		got := get[AIs](v.visitor, "programs", Looking{look})
		want := []check.Readiness{check.Untold, check.Untold, check.Missing}
		if look {
			want = []check.Readiness{check.Ready, check.SignedOut, check.Missing}
		}
		var states []check.Readiness
		for _, p := range got.Programs {
			states = append(states, p.State)
		}
		if !slices.Equal(states, want) || got.Use != "" {
			t.Errorf("%v, want %v, and uses %q", states, want, got.Use)
		}
	}
	get[None](v.visitor, "chooseAI", Chosen{"stand-in", "small-1", true})
	got := get[AIs](v.visitor, "programs", Looking{})
	if first := got.Programs[0]; got.Use != "stand-in" || !got.Always || first.Model.Name != "Small 1" || len(first.AskModel.Options) != 2 {
		t.Errorf("%+v", got)
	}
	if said := get[Said](v.visitor, "tryAI", AIModel{"stand-in", "small-1"}).Text; said != "Invented AI (Small 1) works. It answered in 1 second." {
		t.Errorf("%q", said)
	}
	v.refused("tryAI", AIModel{"not-here", ""}, "find Third AI")
	v.refused("chooseAI", Chosen{"shoes", "", false}, "shoes")

	get[None](v.visitor, "chooseAI", Chosen{})
	if p, err := profile.Load(v.dir); err != nil || p.AI.Use != "" || p.AI.Models["stand-in"] != "small-1" {
		t.Errorf("%+v %v", p.AI, err)
	}
}

func TestATestThatFailsSaysWhy(t *testing.T) {
	v := visit(t, using(profile.AI{}, &standIn{err: errors.New("your plan has no messages left")}))
	v.refused("tryAI", AIModel{"stand-in", ""}, "no messages left")
}

func TestGoThroughTheSetupAgain(t *testing.T) {
	v := visit(t)
	talk := get[Talk](v.visitor, "interview", Again{Again: true})
	if talk.Asked != "files" || !talk.First || talk.Greeting != "" {
		t.Errorf("%+v", talk)
	}
	if talk = get[Talk](v.visitor, "interview", Again{true, "files"}); talk.Asked != "looking" || len(talk.Field.Picked) != 1 {
		t.Errorf("%+v", talk)
	}
	talk = get[Talk](v.visitor, "answer", Answer{talk.ID, talk.Field.Picked})
	if talk.Asked != "areas" || talk.Stages[1].At != 1 {
		t.Errorf("%+v", talk)
	}
	if end := get[Talk](v.visitor, "interview", Again{true, "links"}); end.Field != nil || !end.AsksAI {
		t.Errorf("%+v", end)
	}
}
