package cli

import (
	"context"
	"testing"
)

func TestWeb(t *testing.T) {
	r := start(t)
	var window bool
	r.app.Page = func(_ context.Context, w bool, tell func(string)) error {
		window = w
		tell("http://127.0.0.1:4000/#code")
		return nil
	}
	for _, x := range []struct {
		args   []string
		window bool
		says   string
	}{
		{[]string{"web"}, true, "opens in a window"},
		{[]string{"web", "--link"}, false, "Open this link"},
	} {
		has(t, r.do("", 0, x.args...), x.says, "http://127.0.0.1:4000/#code")
		if window != x.window {
			t.Errorf("%v opens a window: %v", x.args, window)
		}
	}
	for _, args := range [][]string{{"web", "--json"}, {"web", "now"}} {
		r.do("", 2, args...)
	}
}
