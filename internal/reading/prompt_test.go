package reading

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/DalyChouikh/jobproof/internal/terms"
)

type node struct {
	Type       any             `json:"type"`
	Required   []string        `json:"required"`
	Properties map[string]node `json:"properties"`
	Additional *bool           `json:"additionalProperties"`
	Items      *node           `json:"items"`
	AnyOf      []node          `json:"anyOf"`
	Enum       []any           `json:"enum"`
}

func (n node) objectInside() (node, bool) {
	if n.Items != nil && len(n.Properties) == 0 {
		return n.Items.objectInside()
	}
	for _, x := range n.AnyOf {
		if len(x.Properties) > 0 {
			return x, true
		}
	}
	return n, len(n.Properties) > 0
}

func TestSchemaIsTheForm(t *testing.T) {
	var schema node
	if err := json.Unmarshal([]byte(Schema), &schema); err != nil {
		t.Fatal(err)
	}
	var form map[string]any
	if err := json.Unmarshal([]byte(Form), &form); err != nil {
		t.Fatal(err)
	}
	var same func(at string, n node, form map[string]any)
	same = func(at string, n node, form map[string]any) {
		fields := slices.Sorted(maps.Keys(n.Properties))
		if want := slices.Sorted(maps.Keys(form)); !slices.Equal(fields, want) {
			t.Errorf("%s has %v, the form has %v", at, fields, want)
		}
		if n.Additional == nil || *n.Additional || !slices.Equal(slices.Sorted(slices.Values(n.Required)), fields) {
			t.Errorf("%s: OpenAI needs every field required and no others", at)
		}
		for name, v := range form {
			if l, ok := v.([]any); ok {
				v = l[0]
			}
			inner, isObject := n.Properties[name].objectInside()
			if m, ok := v.(map[string]any); ok && isObject {
				same(name, inner, m)
			}
			if choices, ok := v.(string); ok && strings.Contains(choices, " | ") {
				var got []string
				for _, e := range n.Properties[name].Enum {
					if s, ok := e.(string); ok {
						got = append(got, s)
					}
				}
				if !slices.Equal(got, strings.Split(choices, " | ")) {
					t.Errorf("%s.%s allows %v, the form says %q", at, name, got, choices)
				}
			}
		}
	}
	same("the form", schema, form)
	for _, e := range schema.Properties["area"].Enum {
		if s, ok := e.(string); ok && terms.AreaLabel(s) == s {
			t.Errorf("unknown area %q", s)
		}
	}
	if strings.ContainsAny(Schema, "&|<>^%!\n") {
		t.Error("cmd.exe would read a sign in the schema as a command")
	}
}

func TestAnEmptyReadingIsAnAnswer(t *testing.T) {
	r, err := Parse([]byte(`{"languages":[],"enrolment":null,"right_to_work":null,"start":null,"length":null,"unpaid":null,"area":null,"fit":null}`))
	if err != nil {
		t.Fatal(err)
	}
	if d := Check(r, ad, now); len(d) > 0 {
		t.Errorf("%+v", d)
	}
}

func TestPrompt(t *testing.T) {
	long := strings.Repeat("é", longestForAI+5)
	p := Prompt(long, Reader{Skills: []string{"Go", "Docker"}}, now)
	for _, want := range []string{"Go, Docker", "wants: not said", "2026-12-28"} {
		if !strings.Contains(p, want) {
			t.Errorf("%q is missing", want)
		}
	}
	if strings.Count(p, "é") != longestForAI {
		t.Error("a long ad isn't cut")
	}
}
