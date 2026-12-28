package tui

import (
	"reflect"

	tea "charm.land/bubbletea/v2"
)

// sequence opens tea.Sequence's message, whose type isn't exported.
func sequence(msg tea.Msg) ([]tea.Cmd, bool) {
	v := reflect.ValueOf(msg)
	if v.Kind() != reflect.Slice || v.Type().Elem() != reflect.TypeFor[tea.Cmd]() {
		return nil, false
	}
	out := make([]tea.Cmd, v.Len())
	for i := range out {
		out[i] = v.Index(i).Interface().(tea.Cmd)
	}
	return out, true
}

func batch(c tea.Cmd) []tea.Cmd {
	cmds, _ := c().(tea.BatchMsg)
	return cmds
}
