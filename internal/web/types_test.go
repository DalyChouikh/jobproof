package web

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/DalyChouikh/jobproof/internal/ask"
	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/order"
	"github.com/DalyChouikh/jobproof/internal/setup"
	"github.com/DalyChouikh/jobproof/internal/sift"
	"github.com/DalyChouikh/jobproof/internal/store"
	"github.com/DalyChouikh/jobproof/internal/verdict"
)

var update = flag.Bool("update", false, "write the types of the page again")

// values lists the names with a fixed set of values, which Go can't tell by itself.
var values = map[reflect.Type][]string{
	reflect.TypeFor[verdict.Level]():   {string(verdict.Can), string(verdict.Ask), string(verdict.Cant)},
	reflect.TypeFor[order.By]():        {string(order.Best), string(order.Newest), string(order.Score)},
	reflect.TypeFor[check.LineKind]():  {string(check.Plain), string(check.Item), string(check.Heading)},
	reflect.TypeFor[State]():           {string(Running), string(Done), string(Failed), string(Stopped)},
	reflect.TypeFor[Kind]():            named(kinds),
	reflect.TypeFor[Making]():          named(makings()),
	reflect.TypeFor[ask.Input]():       {string(ask.Line), string(ask.Box), string(ask.Pages), string(ask.File), string(ask.Folder)},
	reflect.TypeFor[ask.Act]():         {string(ask.Adds), string(ask.Removes), string(ask.Ends)},
	reflect.TypeFor[Status]():          store.Statuses,
	reflect.TypeFor[setup.Opening]():   {"", string(setup.OpenQuestions), string(setup.OpenFindings), string(setup.OfferReading)},
	reflect.TypeFor[sift.Group]():      named(sift.Groups),
	reflect.TypeFor[Theme]():           named(themes),
	reflect.TypeFor[check.Readiness](): {string(check.Missing), string(check.SignedOut), string(check.Ready), string(check.Untold)},
	reflect.TypeFor[Material]():        named(materials),
}

func named[S ~string](all []S) []string {
	out := make([]string, len(all))
	for i, x := range all {
		out[i] = string(x)
	}
	return out
}

// script writes Go types as the types of the page.
type script struct {
	known map[string]reflect.Type
	out   []string
}

func TestThePageHasTheSameTypes(t *testing.T) {
	s := &script{known: map[string]reflect.Type{}}
	var methods []string
	for _, m := range new(server).methods() {
		methods = append(methods, fmt.Sprintf("  %s: [%s, %s]\n", m.name, s.name(m.in), s.name(m.out)))
	}
	s.name(reflect.TypeFor[Event]())
	s.name(reflect.TypeFor[Problem]())
	slices.Sort(s.out)
	got := "// Made by `go test ./internal/web -update` from the types of the program.\n\n" + strings.Join(s.out, "\n") +
		"\n/** What the page can ask for: what it sends, and what it gets. */\nexport interface Methods {\n" + strings.Join(methods, "") + "}\n"
	path := filepath.Join("..", "..", "web", "src", "api.ts")
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if have, err := os.ReadFile(path); err != nil || string(have) != got {
		t.Errorf("the page has other types than the program. Run: go test ./internal/web -update\n%v", err)
	}
}

func (s *script) name(t reflect.Type) string {
	if all := values[t]; all != nil {
		list := strings.ToLower(t.Name()) + "Values"
		return s.declare(t, fmt.Sprintf("export const %s = ['%s'] as const\nexport type %s = (typeof %s)[number]\n", list, strings.Join(all, "', '"), t.Name(), list))
	}
	switch t.Kind() {
	case reflect.Bool:
		return "boolean"
	case reflect.String:
		return "string"
	case reflect.Int, reflect.Int64, reflect.Float64:
		return "number"
	case reflect.Pointer:
		return s.name(t.Elem()) + " | null"
	case reflect.Slice:
		return s.name(t.Elem()) + "[]"
	case reflect.Struct:
		return s.declare(t, "")
	}
	panic("the page has no type for " + t.String())
}

func (s *script) declare(t reflect.Type, text string) string {
	name := t.Name()
	if old, ok := s.known[name]; ok {
		if old != t {
			panic(fmt.Sprintf("%v and %v have the same name", old, t))
		}
		return name
	}
	s.known[name] = t
	if text == "" {
		text = "export interface " + name + " {\n" + s.fields(t) + "}\n"
	}
	s.out = append(s.out, text)
	return name
}

func (s *script) fields(t reflect.Type) string {
	var b strings.Builder
	for f := range t.Fields() {
		tag, options, _ := strings.Cut(f.Tag.Get("json"), ",")
		switch {
		case f.Anonymous && tag == "":
			b.WriteString(s.fields(f.Type))
		case !f.IsExported() || tag == "-":
		case strings.Contains(options, "omit"):
			fmt.Fprintf(&b, "  %s?: %s\n", tag, strings.TrimSuffix(s.name(f.Type), " | null"))
		default:
			fmt.Fprintf(&b, "  %s: %s\n", tag, s.name(f.Type))
		}
	}
	return b.String()
}
