package ask

import (
	"errors"
	"slices"
	"testing"
)

func TestMatching(t *testing.T) {
	f := &Field{Options: []Option{{Value: "DE", Label: "Germany"}, {Value: "US", Label: "United States"}, {Value: "AE", Label: "United Arab Emirates"}}, Alias: func(s string) string {
		if s == "usa" || s == "USA" {
			return "US"
		}
		return ""
	}}
	for query, want := range map[string][]string{"": {"DE", "US", "AE"}, "usa": {"US"}, "unit": {"US", "AE"}, "man": {"DE"}, "xyz": nil} {
		var got []string
		for _, o := range f.Matching(query) {
			got = append(got, o.Value)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%q: %v, want %v", query, got, want)
		}
	}
	if !f.Knows("USA") || !f.Knows("germany") || f.Knows("France") {
		t.Error("a field knows its options under every name, and nothing else")
	}
}

func TestQuestionsGoOnAndBack(t *testing.T) {
	answers, needsSecond := map[string]string{}, true
	question := func(name string, asked func() bool) Question {
		return Question{
			Field: func() *Field {
				if !asked() {
					return nil
				}
				return &Field{Ask: name, Picked: []string{answers[name]}}
			},
			Take: func(v []string) error {
				if v[0] == "wrong" {
					return errors.New("no")
				}
				answers[name] = v[0]
				return nil
			},
		}
	}
	always := func() bool { return true }
	q := InOrder(question("one", always), question("two", func() bool { return needsSecond }), question("three", always))
	asks := func(want string) {
		t.Helper()
		got := ""
		if f := q.Field(); f != nil {
			got = f.Ask
		}
		if got != want {
			t.Fatalf("asks %q, want %q", got, want)
		}
	}
	asks("one")
	if !q.First() || q.Back() {
		t.Error("nothing comes before the first question")
	}
	for _, v := range [][]string{nil, {" "}, {"wrong"}} {
		if q.Take(v) == nil {
			t.Errorf("%q isn't an answer", v)
		}
		asks("one")
	}
	needsSecond = false
	if err := q.Take([]string{"1"}); err != nil {
		t.Fatal(err)
	}
	asks("three")
	if !q.Back() || q.Field().Picked[0] != "1" {
		t.Error("going back shows the answer")
	}
	needsSecond = true
	for _, v := range []string{"1", "2", "3"} {
		if err := q.Take([]string{v}); err != nil {
			t.Fatal(err)
		}
	}
	asks("")
	if !q.Last() {
		t.Error("the last question can open again")
	}
	asks("three")
	never := question("never", func() bool { return false })
	if InOrder(never).Field() != nil {
		t.Error("no question is left")
	}
	if q = InOrder(never, question("one", always)); !q.First() || q.Back() {
		t.Error("a question that isn't asked comes before the first one")
	}
}
