package check

import (
	"slices"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/quote"
)

// LineKind is how a line of an ad is shown.
type LineKind string

const (
	Plain   LineKind = "text"
	Item    LineKind = "item" // of a list
	Heading LineKind = "heading"
)

const longestHeading = 8 // words

// Line is cut into runs where a proof starts or ends.
type Line struct {
	Kind LineKind `json:"kind"`
	Runs []Run    `json:"runs"`
}

type Run struct {
	Text   string   `json:"text"`
	Proves []string `json:"proves,omitempty"` // the quotes of the check that this is part of
}

// Ad is the text of the posting, with everything marked that the check quotes.
func (a Assessment) Ad() []Line {
	if a.Posting == nil || a.Posting.Text == "" {
		return nil
	}
	text, quotes := a.Posting.Text, a.quotes()
	spans := quote.Find(text, quotes...)
	var out []Line
	start := 0
	for raw := range strings.Lines(text) {
		line := strings.TrimRight(raw, "\n")
		from, to := start, start+len(line)
		start += len(raw)
		l := Line{Kind: Plain}
		if item := strings.TrimLeft(line, "-•* "); len(item) < len(line) && item != "" {
			l.Kind, from = Item, to-len(item)
		}
		if l.Runs = runs(text, quote.Span{Start: from, End: to}, spans, quotes); len(l.Runs) > 0 {
			out = append(out, l)
		}
	}
	for i := range len(out) - 1 {
		if out[i].introduces(out[i+1]) {
			out[i].Kind = Heading
		}
	}
	return out
}

func (a Assessment) quotes() []string {
	var out []string
	for _, r := range a.Verdict.Rows {
		out = append(out, r.Quote)
	}
	if a.Verdict.Pay != nil {
		out = append(out, a.Verdict.Pay.Quote)
	}
	for _, x := range a.Verdict.GoodToKnow {
		out = append(out, x.Quote)
	}
	out = slices.DeleteFunc(out, func(q string) bool { return q == "" })
	slices.Sort(out)
	return slices.Compact(out)
}

func runs(text string, line quote.Span, spans []quote.Span, quotes []string) []Run {
	cuts := []int{line.Start, line.End}
	for _, s := range spans {
		for _, at := range []int{s.Start, s.End} {
			if at > line.Start && at < line.End {
				cuts = append(cuts, at)
			}
		}
	}
	slices.Sort(cuts)
	cuts = slices.Compact(cuts)
	var out []Run
	for i := range len(cuts) - 1 {
		r := Run{Text: text[cuts[i]:cuts[i+1]]}
		for j, s := range spans {
			if s.Start <= cuts[i] && s.End >= cuts[i+1] {
				r.Proves = append(r.Proves, quotes[j])
			}
		}
		out = append(out, r)
	}
	return out
}

// introduces is true for a short line before a list or a paragraph, because the text of an
// ad has lost what its page said about headings.
func (l Line) introduces(next Line) bool {
	s, after := l.text(), next.text()
	return l.Kind == Plain && len(strings.Fields(s)) <= longestHeading && !strings.HasSuffix(s, ".") && !strings.HasSuffix(s, ",") &&
		(next.Kind == Item || len(strings.Fields(after)) > longestHeading)
}

func (l Line) text() string {
	var b strings.Builder
	for _, r := range l.Runs {
		b.WriteString(r.Text)
	}
	return b.String()
}
