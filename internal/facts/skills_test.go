package facts

import (
	"strings"
	"testing"
)

func needs(title, text string) string {
	var out []string
	for _, n := range skillNeeds(title, text) {
		s := strings.Join(n.AnyOf, "/")
		if n.Plus {
			s += "?"
		}
		out = append(out, s)
	}
	return strings.Join(out, " ")
}

func TestSkillNeeds(t *testing.T) {
	for text, want := range map[string]string{
		"Knowledge of Git, Docker and Linux.":                                                     "Git Docker Linux",
		"Knowledge of Git, Docker, Linux, etc.":                                                   "Git Docker Linux",
		"A first experience with Kubernetes or a public cloud (AWS, GCP or Azure), in a project.": "Kubernetes/AWS/Google Cloud/Azure",
		"Python, Java or Go, and Docker.":                                                         "Docker Python/Java/Go",
		"Python or Java, Docker, Git":                                                             "Docker Git Python/Java",
		"React/Vue, TypeScript":                                                                   "TypeScript React/Vue",
		"Go and/or Python":                                                                        "Go/Python",
		"Docker, AWS, GCP, Azure, Linux":                                                          "Docker Linux AWS/Google Cloud/Azure",
		"Databases such as PostgreSQL, MySQL and MongoDB.":                                        "PostgreSQL/MySQL/MongoDB",
		"Data visualization tools (Power BI, Looker, Tableau, etc.).":                             "Power BI/Tableau",
		"At least one BI tool (Superset, Power BI, Looker, Tableau or similar), and Git.":         "Git Power BI/Tableau",
		"Kenntnisse in Python oder Java, idealerweise Docker":                                     "Docker? Python/Java",
		"Work with R&D, and use Python.":                                                          "Python",
	} {
		if got := needs("", text); got != want {
			t.Errorf("%s\n got %s\nwant %s", text, got, want)
		}
	}
}

func TestPlusSkills(t *testing.T) {
	for text, want := range map[string]string{
		"A plus: a developer portal, Terraform, Helm.":                               "Terraform? Helm?",
		"Experience with Python. Kubernetes is a plus.":                              "Python Kubernetes?",
		"You know Python and Docker; Terraform and Helm are a plus.":                 "Python Docker Terraform? Helm?",
		"Python, Docker, and ideally Kubernetes.":                                    "Python Docker Kubernetes?",
		"Python is required, Kubernetes is optional but Docker is a must.":           "Python Kubernetes? Docker",
		"Python for data analysis (pandas) is a plus.":                               "Python? Pandas?",
		"Good cloud knowledge (AWS preferred), and Docker":                           "AWS? Docker",
		"Your work is welcome. You use Python daily.":                                "Python",
		"Bonnes connaissances de Python. Docker serait un plus.":                     "Python Docker?",
		"You use Terraform every day.\nTerraform is a plus.":                         "Terraform?",
		"Requirements\nPython\nNice to have\nDocker\nRust, Go\nSoft Skills\nGit":     "Python Docker? Rust? Go? Git",
		"Nice to have:\n- Docker experience.\n- You learn fast\n- Linux\nTools: Git": "Docker? Linux? Git",
		"Nice to have: Docker\nPython":                                               "Docker? Python",
	} {
		if got := needs("", text); got != want {
			t.Errorf("%s\n got %s\nwant %s", text, got, want)
		}
	}
	if got := needs("Go Developer", "Go is a plus. Go or Rust."); got != "Go Go/Rust" {
		t.Errorf("a skill in the title is needed: %s", got)
	}
}
