package resume

import (
	"cmp"
	"strings"
	"sync"
	"time"

	"golang.org/x/text/language"
	"golang.org/x/text/language/display"

	"github.com/DalyChouikh/jobproof/internal/career"
	"github.com/DalyChouikh/jobproof/internal/facts"
)

type wording struct {
	code, now, expected, native, title                                                string
	about, jobs, projects, studies, certificates, activities, skills, languages, more string
}

var wordings = map[string]wording{
	"English": {"en", "Present", "expected", "native", "Resume", "Summary", "Experience", "Projects", "Education", "Certifications", "Activities", "Skills", "Languages", "Other"},
	"French":  {"fr", "aujourd'hui", "prévu", "langue maternelle", "CV", "Profil", "Expérience", "Projets", "Formation", "Certifications", "Activités", "Compétences", "Langues", "Autres"},
	"German":  {"de", "heute", "voraussichtlich", "Muttersprache", "Lebenslauf", "Profil", "Praktische Erfahrung", "Projekte", "Ausbildung", "Zertifikate", "Engagement", "Kenntnisse", "Sprachen", "Weitere"},
	"Spanish": {"es", "actualidad", "previsto", "nativo", "Currículum", "Perfil", "Experiencia", "Proyectos", "Formación", "Certificados", "Actividades", "Conocimientos", "Idiomas", "Otros"},
}

// Title names the file in the language of its lines.
func Title(language string) string { return wordingOf(language).title }

func wordingOf(language string) wording {
	if w, ok := wordings[language]; ok {
		return w
	}
	return wordings["English"]
}

func (w wording) heading(k career.Kind) string {
	return map[career.Kind]string{
		career.Job: w.jobs, career.Project: w.projects, career.Education: w.studies, career.Certificate: w.certificates,
		career.Other: w.activities, career.SkillList: w.skills, career.LanguageList: w.languages,
	}[k]
}

// dates are short and the same everywhere, which is what programs read best: "Jun 2026 –
// Aug 2026", and numbers outside English, as resumes there have them.
func (w wording) dates(e career.Entry, now time.Time) string {
	from, to := w.date(e.From), w.date(e.To)
	out := from + " – " + to
	if from == "" || to == "" || from == to {
		out = cmp.Or(from, to)
	}
	if e.Kind == career.Education && e.To != career.Now && e.Later(now) {
		out += " (" + w.expected + ")"
	}
	return out
}

func (w wording) date(d career.Date) string {
	if d == career.Now {
		return w.now
	}
	year, month, ok := strings.Cut(string(d), "-")
	if !ok {
		return year
	}
	if w.code == "en" {
		if t, err := time.Parse("2006-01", string(d)); err == nil {
			return t.Format("Jan 2006")
		}
	}
	return month + "/" + year
}

func languageOf(entries []career.Entry) string {
	var b strings.Builder
	for _, e := range entries {
		b.WriteString(e.Title + ".\n" + strings.Join(e.Lines, ".\n") + ".\n")
	}
	return facts.LanguageOf(b.String())
}

var languageTags = sync.OnceValue(func() map[string]language.Tag {
	out := map[string]language.Tag{}
	names := display.English.Languages()
	for a := 'a'; a <= 'z'; a++ {
		for b := 'a'; b <= 'z'; b++ {
			if tag, err := language.Parse(string([]rune{a, b})); err == nil {
				out[names.Name(tag)] = tag
			}
		}
	}
	return out
})

func languageName(name, code string) string {
	tag, ok := languageTags()[name]
	if !ok || code == "en" {
		return name
	}
	if shown := display.Languages(language.MustParse(code)).Name(tag); shown != "" {
		return shown
	}
	return name
}
