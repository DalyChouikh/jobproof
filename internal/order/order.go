// Package order puts jobs in the order the user wants to read them.
package order

import (
	"cmp"
	"errors"
	"slices"

	"github.com/DalyChouikh/jobproof/internal/verdict"
)

type By string

const (
	Best   By = "best"
	Newest By = "newest"
	Score  By = "score"
)

// All is what the user can choose from.
var All = []By{Best, Newest, Score}

var labels = map[By]string{Best: "Best match first, old jobs last", Newest: "Newest first", Score: "Highest score first"}

func (b By) Label() string { return labels[b] }

func Of(name string) (By, error) {
	if b := By(name); b.Label() != "" {
		return b, nil
	}
	return Best, errors.New("the order is best, newest or score")
}

// Job is what counts for its place in a list.
type Job struct {
	Verdict  verdict.Level
	Score    int
	PostedOn string
}

var rank = map[verdict.Level]int{verdict.Can: 0, verdict.Ask: 1, "": 2, verdict.Cant: 3}

// Sort keeps "Can't apply" at the end in every order. A job from before since is old.
func Sort[T any](jobs []T, by By, since string, see func(T) Job) {
	slices.SortStableFunc(jobs, func(x, y T) int {
		a, b := see(x), see(y)
		var (
			cant   = first(b.Verdict == verdict.Cant, a.Verdict == verdict.Cant)
			fresh  = first(!a.old(since), !b.old(since))
			level  = cmp.Compare(rank[a.Verdict], rank[b.Verdict])
			score  = cmp.Compare(b.Score, a.Score)
			newest = cmp.Compare(b.PostedOn, a.PostedOn)
		)
		switch by {
		case Newest:
			return cmp.Or(cant, newest, level, score)
		case Score:
			return cmp.Or(cant, score, level, newest)
		}
		return cmp.Or(cant, fresh, level, score, newest)
	})
}

func (j Job) old(since string) bool { return j.PostedOn != "" && j.PostedOn < since }

func first(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return -1
	}
	return 1
}
