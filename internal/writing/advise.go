package writing

import (
	"fmt"
	"slices"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/posting"
	"github.com/DalyChouikh/jobproof/internal/quote"
)

const mostDashes = 1

// advise says what the guides would. Style alone never proves who wrote a text, so it
// speaks about the words and not about an AI.
func (b *Brief) advise(text, free string, whole bool) []Finding {
	var out []Finding
	tip := func(from, words, why string, args ...any) {
		t := advice.tip(from, fmt.Sprintf(why, args...))
		out = append(out, Finding{Words: words, Why: t.Say, Guide: t.Guide, Link: t.Link})
	}
	for _, a := range advice.Avoid {
		if len(a.For) > 0 && !slices.Contains(a.For, b.Order.Kind) {
			continue
		}
		var said []string
		for _, w := range a.Words[b.Order.Language] {
			if found := saying(free, w); found != "" {
				said = append(said, found)
			}
		}
		for i, words := range said {
			partOfLonger := slices.ContainsFunc(said, func(x string) bool { return len(x) > len(words) && strings.Contains(x, words) })
			if !partOfLonger && slices.Index(said, words) == i {
				tip(a.From, words, "%s", a.Why)
			}
		}
	}
	words, _ := Size(text)
	if most := kinds[b.Order.Kind].longs; most > 0 && words > most {
		from := "mit-mail"
		switch b.Order.Kind {
		case Letter:
			from = "eures"
		case Summary:
			from = "pitt"
		}
		tip(from, "", "It has %d words. About %d is the most that people read here.", words, most)
	}
	if most := b.Limit.Words; whole && b.Order.Kind == Answer && most > 0 && words*2 < most {
		tip("imperial", "", "It uses %d of the %d words you may write. There is room for details.", words, most)
	}
	if b.Order.Kind.Ready() {
		return out
	}
	for _, s := range posting.Sentences(text) {
		if n := len(strings.Fields(s)); n > longestSentence {
			tip("potsdam", s, "This sentence has %d words. Two short ones are easier to read.", n)
		}
	}
	if copied := b.copied(text); copied != "" {
		tip("kassel", copied, "These are the words of the ad. Say it in your own.")
	}
	if n := strings.Count(text, "—") + strings.Count(text, " – "); n > mostDashes {
		tip("wikipedia", "—", "There are %d long dashes. Chatbots use many; a full stop or a comma often does.", n)
	}
	if b.Order.Kind == Letter && b.Company != "" && !quote.In(withoutGreeting(text), b.Company) {
		tip("paris", "", "The letter never names %s, so it reads as if it could go to anybody.", b.Company)
	}
	if company, n := b.repeated(text); n >= fewestRepeated {
		tip("eures", "", "%d sentences are the same as in what you wrote to %s. Write for this job.", n, company)
	}
	return out
}

// copied returns the longest run of words that the ad has too.
func (b *Brief) copied(text string) string {
	ad := " " + strings.Join(plainWords(b.about.Posting.Text), " ") + " "
	own := " " + strings.Join(plainWords(b.known.user+"\n"+b.Title+"\n"+b.about.Posting.Title), " ") + " "
	has := func(where string, words []string) bool {
		return strings.Contains(where, " "+strings.Join(words, " ")+" ")
	}
	var longest []string
	for _, s := range posting.Sentences(text) {
		words := plainWords(s)
		for from := 0; from+longestCopy <= len(words); from++ {
			to := from + longestCopy
			if !has(ad, words[from:to]) || has(own, words[from:to]) {
				continue
			}
			for to < len(words) && has(ad, words[from:to+1]) {
				to++
			}
			if to-from > len(longest) {
				longest = words[from:to]
			}
			from = to - 1
		}
	}
	return strings.Join(longest, " ")
}

func plainWords(s string) []string { return word.FindAllString(quote.Plain(s), -1) }

func (b *Brief) repeated(text string) (company string, most int) {
	const fewestWords = 6
	fixed := b.Start()
	for _, e := range b.about.Earlier {
		n := 0
		for _, s := range posting.Sentences(text) {
			if len(strings.Fields(s)) < fewestWords || strings.Contains(fixed, s) {
				continue
			}
			if slices.ContainsFunc(e.Texts, func(t string) bool { return quote.In(t, s) }) {
				n++
			}
		}
		if n > most {
			company, most = e.Company, n
		}
	}
	return company, most
}
