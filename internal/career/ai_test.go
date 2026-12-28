package career

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

const resume = `Lina Fictive
I spent the summer of 2025 at Société Inventée as a data intern,
where I cleaned data with Pandas and Looker Studio. Ich spreche Deutsch (B1)
and English fluently.`

func TestImproveKeepsOnlyWhatTheResumeSays(t *testing.T) {
	f := Read("cv.txt", resume, nil, now)
	dropped, err := f.Improve([]byte("Here it is:\n```json\n"+`{"entries":[
		{"kind":"job","title":"data intern · Société Inventée","dates":null,"lines":["cleaned data with Pandas and Looker Studio","Led a team of 12 people"]},
		{"kind":"job","title":"Senior Data Engineer · Société Inventée","dates":"2020 - 2025","lines":[]},
		{"kind":"hero","title":"Lina Fictive","dates":null,"lines":[]}],
		"skills":["pandas","Looker Studio","Kubernetes"],
		"languages":[{"name":"German","quote":"Deutsch (B1)"},{"name":"English","quote":"English (C2)"},{"name":"French","quote":"Deutsch (B1)"}]}`+"\n```"), resume, now)
	if err != nil {
		t.Fatal(err)
	}
	if got := outline(f); got != "job: data intern · Société Inventée [] cleaned data with Pandas and Looker Studio" {
		t.Errorf("entries: %s", got)
	}
	if !slices.Equal(f.Skills, []string{"Pandas"}) || !slices.Equal(f.Mentioned, []string{"Looker Studio"}) {
		t.Errorf("skills: %v %v", f.Skills, f.Mentioned)
	}
	if got := spoken(f); got != "German B1" {
		t.Errorf("languages: %s", got)
	}
	if want := []string{"Led a team of 12 people", "Senior Data Engineer · Société Inventée", "Lina Fictive", "Kubernetes", "English English (C2)", "French Deutsch (B1)"}; !slices.Equal(dropped, want) {
		t.Errorf("dropped %q", dropped)
	}
}

func TestImproveReadsTheDatesItself(t *testing.T) {
	text := "Intern, Fictive Labs, from 06/2025 - 08/2025"
	f := Read("cv.txt", text, nil, now)
	if _, err := f.Improve([]byte(`{"entries":[{"kind":"job","title":"Intern, Fictive Labs","dates":"06/2025 - 08/2025","lines":[]}],"skills":[],"languages":[]}`), text, now); err != nil {
		t.Fatal(err)
	}
	if got := outline(f); got != "job: Intern, Fictive Labs [June 2025 to August 2025] " {
		t.Error(got)
	}
}

func TestImproveRefusesWhatIsNotAnAnswer(t *testing.T) {
	for _, bad := range []string{"", "I can't do that", "{}", `{"entries":"none"}`} {
		f := Read("cv.txt", resume, nil, now)
		if _, err := f.Improve([]byte(bad), resume, now); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func TestSchema(t *testing.T) {
	if !json.Valid([]byte(Schema)) || strings.ContainsAny(Schema, "\n&|<>^%") {
		t.Error("the schema isn't one safe line of JSON")
	}
}

func TestPromptCutsAndEndsWithTheResume(t *testing.T) {
	if p := Prompt(strings.Repeat("é", 2*longestForAI)); strings.Count(p, "é") != longestForAI {
		t.Error("the resume wasn't cut")
	}
}
