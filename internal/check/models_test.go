package check

import (
	"slices"
	"strings"
	"testing"
)

func TestTheNewestOfEachFamilyComesFirst(t *testing.T) {
	for _, x := range []struct{ all, want string }{
		{
			"claude-opus-5-6 claude-sonnet-5-6 claude-opus-5-5 claude-haiku-4-5 claude-haiku-5-5 claude-sonnet-5 own",
			"claude-opus-5-6 claude-sonnet-5-6 claude-haiku-5-5 own claude-opus-5-5 claude-haiku-4-5 claude-sonnet-5",
		},
		{"claude-sonnet-4-20250514 claude-sonnet-4-5", "claude-sonnet-4-5 claude-sonnet-4-20250514"},
		{"gpt-6.2-astra gpt-6.10-astra gpt-6-luna", "gpt-6.10-astra gpt-6-luna gpt-6.2-astra"},
		{"one/big-1 two/big-2 one/big-2", "two/big-2 one/big-2 one/big-1"},
		{"own", "own"},
	} {
		var all []Model
		for _, id := range strings.Fields(x.all) {
			all = append(all, Model{ID: id})
		}
		before := slices.Clone(all)
		var got []string
		for _, m := range newestFirst(all) {
			got = append(got, m.ID)
		}
		if s := strings.Join(got, " "); s != x.want || !slices.Equal(all, before) {
			t.Errorf("%s, want %s", s, x.want)
		}
	}
}
