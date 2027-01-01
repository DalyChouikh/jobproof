package terms

import (
	"strings"
	"testing"
)

func TestAbout(t *testing.T) {
	for title, want := range map[string]bool{
		"Security Engineer Intern":                                 true,
		"Cloud Security Intern (m/f/d)":                            true,
		"Cybersecurity & AI Intern":                                true,
		"Backend Intern - Security Team":                           true,
		"Praktikum im Bereich Informationssicherheit":              true,
		"Werkstudent IT-Sicherheit (m/w/d)":                        true,
		"Stage Ingénieur Cybersécurité H/F":                        true,
		"Stage Développeur - Sécurité des applications":            true,
		"Prácticas en Ciberseguridad":                              true,
		"Penetration Tester (Werkstudent)":                         true,
		"DevSecOps Intern":                                         true,
		"Stagiaire en cybersécurité (H/F) – IA, Data et Cloud":     true,
		"Backend Intern":                                           false,
		"Stagiaire (H/F) – IA, data, cloud, cybersécurité, robots": false,
		"Backend Intern (security clearance required)":             false,
		"Cyber-Physical Systems Software Intern":                   false,
		"Softwareentwickler Praktikum - Funktionale Sicherheit":    false,
		"Praktikum Softwareentwicklung Arbeitssicherheit":          false,
	} {
		if got := About(title, "security"); got != want {
			t.Errorf("%s: %v", title, got)
		}
	}
	if !About("Cloud Security Intern", "cloud") || About("Backend Intern", "cloud") {
		t.Error("cloud")
	}
}

func TestAreaNamed(t *testing.T) {
	for words, want := range map[string]string{
		"security": "security", "Security jobs": "security", "no security related jobs": "security", "I don't want cyber security": "security", "Cybersecurity": "security",
		"anything with cloud": "cloud", "Cloud and DevOps": "cloud", "mobile": "mobile", "data": "data",
		"Contoso Security": "", "general": "", "sales": "", "": "", "jobs": "",
	} {
		if got := AreaNamed(words); got != want {
			t.Errorf("%q: %q, want %q", words, got, want)
		}
	}
}

func TestOwnAreasIn(t *testing.T) {
	areas := []string{"backend", "Robotics", "game design", "robotics"}
	for title, want := range map[string]string{
		"Robotics Engineer":        "Robotics",
		"Game-Design and robotics": "Robotics, game design",
		"Backend Engineer":         "",
		"Microrobotics Engineer":   "",
	} {
		if got := strings.Join(OwnAreasIn(title, areas), ", "); got != want {
			t.Errorf("%q: %q, want %q", title, got, want)
		}
	}
}
