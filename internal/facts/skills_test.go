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

func TestOnlyAskedSkillsAreNeeded(t *testing.T) {
	const ad = `Pigment is a platform with AI agents. Industry leaders like Uber, Snowflake and Siemens use it.
About us
We have more than ten years of experience with Kafka.
What you'll do
- Contribute to our services in Rust
Cloud platform
- Run them on Kubernetes
Your profile
- Good Python skills
- Basics in machine learning, ideally time-series forecasting
You don't need to know every tool. Nobody needs Terraform here, it's not required.
Nice to have
- Docker
Our stack
Languages: C#, React
Why join us?
You get a course in AWS.`
	var got []string
	for _, n := range skillNeeds("Golang Intern", ad) {
		name := strings.Join(n.AnyOf, "/")
		if n.Plus {
			name = "+" + name
		}
		got = append(got, name)
	}
	if want := "Go Python Machine learning +Docker"; strings.Join(got, " ") != want {
		t.Errorf("got %v, want %s", got, want)
	}

	work := skillNeeds("Intern", "Your mission\n- Build services in Go and Docker\nWhy join us?\nWe sponsor a course in Azure.")
	if len(work) != 2 || !work[0].Work || !work[1].Work {
		t.Errorf("an ad that asks for no skill still says what the work uses: %+v", work)
	}
}

func TestYouNeedIsADemand(t *testing.T) {
	for text, want := range map[string]string{
		"We run on Redis.\nYou need Go and Docker. Kubernetes is a must.": "Go Docker Kubernetes",
		"You'll need Python. Experience with Docker.":                     "Python Docker",
		"Du brauchst Java und Docker. Erfahrung mit Python.":              "Java Docker Python",
	} {
		if got := needs("", text); got != want {
			t.Errorf("%s\n got %s\nwant %s", text, got, want)
		}
	}
}
