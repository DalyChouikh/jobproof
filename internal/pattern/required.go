package pattern

import (
	"regexp/syntax"
	"strings"
	"unicode"
)

const (
	mostTexts = 400 // of one part of an expression, before I stop to list them
	mostRunes = 10
)

// part is what I know about the text that a part of an expression matches: all the
// texts it can be, or else a list of which each match holds one.
type part struct {
	all   []string
	oneOf []string
}

// required lists letters of which every match holds one word, or nil if I can't tell.
func required(expr string) []word {
	re, err := syntax.Parse(expr, syntax.Perl)
	if err != nil {
		return nil
	}
	var out []word
	for _, text := range look(re).texts() {
		w := marks(text)
		if len(w) == 0 {
			return nil
		}
		out = append(out, w)
	}
	return out
}

func (p part) texts() []string {
	if p.all != nil {
		return p.all
	}
	return p.oneOf
}

func look(re *syntax.Regexp) part {
	switch re.Op {
	case syntax.OpEmptyMatch, syntax.OpBeginLine, syntax.OpEndLine, syntax.OpBeginText, syntax.OpEndText, syntax.OpWordBoundary, syntax.OpNoWordBoundary:
		return part{all: []string{""}}
	case syntax.OpLiteral:
		return part{all: []string{fold(string(re.Rune))}}
	case syntax.OpCharClass:
		return class(re.Rune)
	case syntax.OpCapture:
		return look(re.Sub[0])
	case syntax.OpQuest:
		if sub := look(re.Sub[0]); sub.all != nil {
			return part{all: union(sub.all, []string{""})}
		}
	case syntax.OpPlus:
		return part{oneOf: look(re.Sub[0]).texts()}
	case syntax.OpRepeat:
		if re.Min > 0 {
			return part{oneOf: look(re.Sub[0]).texts()}
		}
	case syntax.OpConcat:
		return sequence(re.Sub)
	case syntax.OpAlternate:
		return either(re.Sub)
	}
	return part{}
}

func class(ranges []rune) part {
	var out []string
	for i := 0; i < len(ranges); i += 2 {
		if ranges[i+1]-ranges[i] >= mostRunes {
			return part{}
		}
		for r := ranges[i]; r <= ranges[i+1]; r++ {
			out = union(out, []string{fold(string(r))})
		}
	}
	if len(out) == 0 || len(out) > mostRunes {
		return part{}
	}
	return part{all: out}
}

func either(subs []*syntax.Regexp) part {
	out := part{all: []string{}, oneOf: []string{}}
	for _, sub := range subs {
		x := look(sub)
		if out.all != nil && x.all != nil {
			out.all = union(out.all, x.all)
		} else {
			out.all = nil
		}
		if texts := x.texts(); texts == nil {
			out.oneOf = nil
		} else if out.oneOf != nil {
			out.oneOf = union(out.oneOf, texts)
		}
	}
	if len(out.all) > mostTexts {
		out.all = nil
	}
	return out
}

// sequence joins the parts that follow each other while it can list all their texts,
// and keeps the most telling list.
func sequence(subs []*syntax.Regexp) part {
	whole, best, run := true, []string(nil), []string{""}
	keep := func(texts []string) {
		if commonest(texts) > commonest(best) {
			best = texts
		}
	}
	for _, sub := range subs {
		x := look(sub)
		if x.all != nil && len(run)*len(x.all) <= mostTexts {
			run = joined(run, x.all)
			continue
		}
		whole = false
		keep(run)
		keep(x.texts())
		run = []string{""}
		if x.all != nil {
			run = x.all
		}
	}
	if whole {
		return part{all: run}
	}
	keep(run)
	return part{oneOf: best}
}

// commonest is the rarity of the text that is found most often.
func commonest(texts []string) int {
	least := -1
	for _, t := range texts {
		if n := marks(t).rarity(); least < 0 || n < least {
			least = n
		}
	}
	return least
}

func joined(before, after []string) []string {
	var out []string
	for _, a := range before {
		for _, b := range after {
			out = append(out, a+b)
		}
	}
	return union(nil, out)
}

func union(a, b []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(a)+len(b))
	for _, list := range [][]string{a, b} {
		for _, s := range list {
			if !seen[s] {
				seen[s] = true
				out = append(out, s)
			}
		}
	}
	return out
}

func fold(s string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case kelvin:
			return 'k'
		case longS:
			return 's'
		}
		if r <= unicode.MaxASCII {
			return rune(lower(byte(r)))
		}
		return r
	}, s)
}
