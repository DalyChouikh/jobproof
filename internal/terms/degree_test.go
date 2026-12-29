package terms

import (
	"strings"
	"testing"
)

func TestFindDegrees(t *testing.T) {
	for text, want := range map[string]string{
		"BSc Computer Science, Invented University":                             "bachelor",
		"Bachelor's or Master's degree in Computer Science":                     "bachelor master",
		"MS or PhD in Robotics":                                                 "master phd",
		"BS/MS in Electrical Engineering":                                       "bachelor master",
		"Diplôme d'ingénieur, spécialité IA":                                    "master",
		"Master Informatique, Université Imaginaire":                            "master",
		"Baccalaureate in Mathematics":                                          "school",
		"Bac +5 en informatique":                                                "master",
		"Abgeschlossenes Studium (B.Sc. / M.Sc.)":                               "bachelor master",
		"Engineering degree in Software Engineering":                            "master",
		"National Engineering Diploma (Diplôme National d'Ingénieur)":           "master",
		"You master the art of simple code. Scrum Master, MS Office and MS SQL": "",
		"But we also care about people, and the BA team":                        "",
	} {
		if got := strings.Join(FindDegrees(text), " "); got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
}
