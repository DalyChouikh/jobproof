package setup

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/DalyChouikh/jobproof/internal/profile"
)

var now = time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)

func open(t *testing.T) *Session {
	t.Helper()
	s, err := Open(t.TempDir(), now)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestUnderstandsPlainWords(t *testing.T) {
	for _, tt := range []struct{ id, typed, want string }{
		{"home", "I live in Tunisia and can work only there", "You live in Tunisia. You can work without a permit in Tunisia."},
		{"home", "tunisia", "You live in Tunisia. You can work without a permit in Tunisia."},
		{"home", "I'm based in Berlin, French citizen so I can work in the EU", "You live in Germany. You can work without a permit in the EU."},
		{"home", "J'habite en Tunisie", "You live in Tunisia. You can work without a permit in Tunisia."},
		{"study", "ISSAT Sousse in Tunisia, until 2027", "You study at ISSAT Sousse in Tunisia, until 2027."},
		{"study", "I study at ISSAT Sousse, graduating in 2027", "You study at ISSAT Sousse in Tunisia, until 2027."},
		{"study", "TU Munich until summer 2028", "You study at TU Munich in Germany, until 2028."},
		{"timing", "February to April 2027, for 4 to 6 months", "You can start from February to April 2027, for 4 to 6 months."},
		{"timing", "anytime from feb to april, 4-6 months", "You can start from February to April 2027, for 4 to 6 months."},
		{"timing", "de février à avril 2027, 6 mois", "You can start from February to April 2027, for 6 months."},
		{"timing", "from 1 February 2027 for 6 months", "You can start in February 2027, for 6 months."},
		{"timing", "november to february, 3 months", "You can start from November 2027 to February 2028, for 3 months."},
		{"languages", "English B2, French B1, Arabic native", "You speak English (B2), French (B1) and Arabic (native)."},
		{"languages", "fluent english and basic german", "You speak English (C1) and German (A2)."},
		{"languages", "english B2 and french B1", "You speak English (B2) and French (B1)."},
		{"places", "Germany, the rest of the EU, or remote", "You want to work in Germany or the EU, or remotely."},
		{"places", "anywhere", "You want to work in any country."},
		{"places", "remote only", "You want to work remotely."},
		{"skills", "golang, ts and k8s", "3 skills you can talk about in an interview: Go, TypeScript, Kubernetes."},
		{"files", "none", "You have no resume file."},
		{"files", "../document/testdata/latex.pdf", "Your resume: latex.pdf."},
		{"files", "../document/testdata/latex.pdf, ../document/testdata/word.docx, ../document/testdata/latex.pdf", "Your resume: latex.pdf, word.docx."},
		{"resumes", "general, AI", "You send Master.pdf for any job and AI.pdf for AI and machine learning."},
		{"career", "Backend intern at Northwind Labs, June to August 2026; Chat app project, 2025; BSc at Invented University, 2023 - 2026", "Jobs: Backend intern at Northwind Labs (June 2026 to August 2026).\nProjects: Chat app project (2025).\nStudies: BSc at Invented University (2023 to 2026)."},
		{"career", "none", "No job, project or studies to show."},
		{"links", "github.com/sami-exemple, https://sami.example.org", "You show https://github.com/sami-exemple and https://sami.example.org."},
		{"links", "none", "No links to show."},
		{"never", "nothing", "Nothing is hidden."},
		{"never", "unpaid jobs, Acme", `I'll warn you about unpaid jobs. When I search, I leave out jobs that name "Acme".`},
		{"never", "no security jobs, Acme", `When I search, I leave out Security jobs and jobs that name "Acme".`},
		{"never", "anything security-related and unpaid jobs", `I'll warn you about unpaid jobs. When I search, I leave out Security jobs.`},
	} {
		t.Run(tt.id+"/"+tt.typed, func(t *testing.T) {
			s := open(t)
			s.p.Looking, s.p.Country = profile.Internship, "TN"
			s.p.Resumes = []profile.Resume{{Name: "Master.pdf", Area: "general"}, {Name: "AI.pdf", Area: "general"}}
			u, err := s.AnswerText(tt.id, tt.typed)
			if err != nil {
				t.Fatal(err)
			}
			if u.Sentence != tt.want {
				t.Errorf("\n got %s\nwant %s", u.Sentence, tt.want)
			}
			if u.Saved != (tt.id == "files") {
				t.Error("typed answers must wait for a yes, and what is found in a file waits by itself")
			}
		})
	}
}

func TestAsksForWhatIsMissing(t *testing.T) {
	for _, tt := range []struct{ id, typed, want string }{
		{"home", "here", "didn't find a country"},
		{"study", "ISSAT Sousse", "which year"},
		{"timing", "February 2027", "how long"},
		{"timing", "6 months", "didn't find a month"},
		{"languages", "english and french", "how well do you speak English and French"},
		{"files", "", "path of your resume"},
		{"files", "../document/testdata/latex.pdf, ../document/testdata/scan.pdf", "is a scan"},
		{"files", "/nowhere/cv.pdf", "no file"},
		{"links", "my github", "isn't a link"},
		{"looking", "9", "Type its number"},
	} {
		t.Run(tt.id+"/"+tt.typed, func(t *testing.T) {
			s := open(t)
			s.p.Looking, s.p.Country = profile.Internship, "TN"
			_, err := s.AnswerText(tt.id, tt.typed)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("got %v, want something with %q", err, tt.want)
			}
		})
	}
}

func TestNothingIsSavedBeforeYes(t *testing.T) {
	s := open(t)
	if _, err := s.AnswerValues("looking", []byte(`{"choice":"internship"}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AnswerValues("home", []byte(`{"country":"Tunisia","work_in":["TN"]}`)); err != nil {
		t.Fatal(err)
	}
	again, err := Open(s.dir, now) // a new process, as when an agent calls again
	if err != nil {
		t.Fatal(err)
	}
	if again.p.Country != "" {
		t.Fatal("saved before the user confirmed")
	}
	u, err := again.Confirm("home")
	if err != nil {
		t.Fatal(err)
	}
	if want := "You live in Tunisia. You can work without a permit in Tunisia."; u.Sentence != want || !u.Saved {
		t.Errorf("got %+v", u)
	}
	p, err := profile.Load(s.dir)
	if err != nil || p.Country != "TN" {
		t.Errorf("not saved: %v %v", p.Country, err)
	}
	if _, err := again.Confirm("home"); err == nil {
		t.Error("the same yes must not count twice")
	}
}

func TestAgentValuesAreChecked(t *testing.T) {
	s := open(t)
	s.p.Looking = profile.Internship
	s.p.Resumes = []profile.Resume{{Name: "latex.pdf", Path: "../document/testdata/latex.pdf"}, {Name: "two.pdf"}}
	for id, v := range map[string]string{
		"career":    `{"entries":[{"kind":"job","title":"Senior Engineer at a famous company","file":"latex.pdf"}]}`,
		"resumes":   `{"resumes":[{"name":"three.pdf","area":"general"}]}`,
		"degree":    `{"choice":"genius"}`,
		"home":      `{"country":"Atlantis","work_in":["TN"]}`,
		"timing":    `{"from":"2027-13","to":"2027-14","min_months":4}`,
		"languages": `{"languages":[{"name":"French","level":"so-so"}]}`,
		"areas":     `{"choices":["backend","x"]}`,
		"places":    `{"places":["Germany"],"why":"extra field"}`,
		"office":    `{"choice":"6"}`,
		"pay":       `{"least":1500,"currency":"EUR"}`,
	} {
		if u, err := s.AnswerValues(id, []byte(v)); err == nil {
			t.Errorf("%s accepted %s as %q", id, v, u.Sentence)
		}
	}
}

func TestWholeChat(t *testing.T) {
	s := open(t)
	in := strings.Join([]string{
		"none",
		"1",
		"1, 3, 4",
		"germany, eu, remote", "yes",
		"3",
		"feb to april 2027, 4 to 6 months", "no", "march to april 2027, 4 to 6 months", "yes",
		"1500", "1500 euros a month", "yes",
		"nothing", "yes",
		"tunisia", "yes",
		"ISSAT Sousse", "ISSAT Sousse until 2027", "y",
		"1",
		"master",
		"english B2, french B1", "ok",
		"back", "english B2, french B1, arabic native", "yes",
		"Go, TypeScript, React", "yes",
		"Backend intern at Northwind Labs, June to August 2026", "yes",
		"github.com/sami-exemple", "yes",
	}, "\n") + "\n"
	var out bytes.Buffer
	done, err := s.Chat(strings.NewReader(in), &out, Style{})
	if err != nil || !done {
		t.Fatalf("done=%v err=%v\n%s", done, err, out.String())
	}
	p, err := profile.Load(s.dir)
	if err != nil {
		t.Fatal(err)
	}
	if p.Looking != "internship" || p.Country != "TN" || p.Study.School != "ISSAT Sousse" || p.Mandatory != "yes" ||
		p.Start.From != "2027-03" || p.Start.To != "2027-04" || p.Length.Min != 4 || p.Length.Max != 6 ||
		len(p.Languages) != 3 || strings.Join(p.Areas, ",") != "backend,fullstack,ai" || strings.Join(p.Places, ",") != "DE,EU,remote" ||
		strings.Join(p.Skills, ",") != "Go,TypeScript,React" || len(p.Resumes) != 0 || p.Degree != "master" || p.Office == nil || *p.Office != 3 || p.Pay.String() != "€1,500 a month" || len(p.Career) != 1 || len(p.Links) != 1 {
		t.Errorf("wrong profile: %+v", p)
	}
}

func TestStopAndContinue(t *testing.T) {
	s := open(t)
	if done, err := s.Chat(strings.NewReader("none\n1\n1\ngermany\nyes\nquit\n"), &bytes.Buffer{}, Style{}); done || err != nil {
		t.Fatal(done, err)
	}
	again, _ := Open(s.dir, now)
	if q, step, _ := again.Next(); q == nil || q.ID != "office" || step != 5 {
		t.Errorf("continues at the wrong question: %+v step %d", q, step)
	}
}

func TestSchool(t *testing.T) {
	for in, want := range map[string]string{
		"ISSAT Sousse in Tunisia, until 2027":                                     "ISSAT Sousse",
		"ISSAT Sousse, Tunisia, 2027":                                             "ISSAT Sousse",
		"I study software engineering at ISSAT Sousse, I graduate in 2027":        "ISSAT Sousse",
		"I study at ISSAT Sousse and I'll finish in July 2027":                    "ISSAT Sousse",
		"I'm a student at the University of Sousse until 2027":                    "University of Sousse",
		"I am a final year computer science student at ENSI Tunis. I'm done 2028": "ENSI Tunis",
		"J'étudie à l'INSAT, jusqu'en 2027":                                       "INSAT",
		"Technische Universität München, bis 2028":                                "Technische Universität München",
		"INSA Lyon 2027": "INSA Lyon",
	} {
		a := &study{home: "TN"}
		if err := a.read(in, time.Now()); err != nil || a.School != want || len(a.Until) != 4 {
			t.Errorf("%s\n got %q %q %v, want %q", in, a.School, a.Until, err, want)
		}
	}
}
