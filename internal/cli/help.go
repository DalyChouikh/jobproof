package cli

import (
	"fmt"
	"maps"
	"slices"
)

const help = `jobproof tells you if you can really apply to a job, and proves it.

  jobproof                       open the app: find, check and track jobs
  jobproof setup                 give your resume and answer a few questions
  jobproof find                  look for new jobs that fit you
  jobproof sources               where it looks, and how to add a site
  jobproof check <link>          check one job
  jobproof list                  see the jobs you checked
  jobproof show 12               one job, with its proof and history
  jobproof resume 12             which resume to send, or one made for this job
  jobproof write 12              a cover letter, a form answer or an email for it
  jobproof set 12 applied        change a status
  jobproof skill install         teach Claude Code, Codex and other agents to use it

More: import <file>, export, judge, version, help <command>
Add --json to any command to get data instead of text.
`

var usage = map[string]string{
	"setup": `jobproof setup            continue the questions, or start them
jobproof setup --show     what you told jobproof so far
jobproof setup --redo timing   change one answer

For agents:
  --next                      the next question
  --answer <id> --values '<json>' | -    an answer as data
  --answer <id> --text '<words>'         an answer in plain words
  --confirm <id>[,<id>]       the user said yes`,
	"find": `jobproof find [--verdict can_apply|ask_first|cant_apply] [--max 30]

It asks several job sites and checks every job that fits your profile. The best come
first, and jobs in your list are left out. Each site is asked once an hour at most.`,
	"sources": `jobproof sources                 the places a search looks in
jobproof sources add <link>      try a site: the link of its list of jobs, of a search
                                 you made there, or of one job
  --as board                     add it: it has jobs of many companies
  --as company                   add it: it's the website of one company
jobproof sources off <name>      leave a place out, or take it back with "on"
jobproof sources remove <name>   forget a site you added
jobproof sources never <site>    don't suggest this site again

It reads what the site allows programs to do, and leaves it alone if it says no.`,
	"check": `jobproof check <link>
jobproof check --text ad.txt --title "Backend Intern" --company Acme --location Berlin

  --text <file> | -    read the job from a file or from standard input
  --ai                 also have your own AI read the job
  --ai=codex           choose which one: claude, codex, opencode or antigravity
  --open               you saw yourself that the job still takes applications`,
	"judge": `jobproof judge <job> --reading <file> | -     check an AI's reading of a job and decide`,
	"list":  `jobproof list [--status applied] [--verdict can_apply|ask_first|cant_apply] [--min 70] [--search berlin]`,
	"show":  `jobproof show <job>`,
	"resume": `jobproof resume <job>           which of your resumes to send, and if a new one would help
jobproof resume <job> --make    make one for this job from the lines of your own resume

  --use "<name>"       a job, project or study that goes in; repeat it for each one
  --skill <skill>      a skill that goes in; repeat it for each one
  --name "…"           your name, asked once
  --reach "…"          how they can reach you, asked once: "sami@example.com · Tunis"`,
	"write": `jobproof write <job>             what this job needs now, and what you have
jobproof write <job> <text>      start a text, or see it again and check it

Texts: letter, answer, application, question, follow-up, thanks, new-date, withdraw, decline, email

  --why "…"            why you want this job, in your own words (letter)
  --question "…"       what the form asks, or what you want to ask them
  --say "…"            what you want to say, in your own words
  --use "<name>"       a job or project to talk about; repeat it for each one
  --to "Ms Weber"      who reads it
  --in German          the language; without it, the language of the ad
  --limit "250 words"  what the form allows: words or characters
  --ai, --ai=codex     have your own AI write a first draft from your facts
  --new                write it again, in place of the text you have
  --text <file> | -    save your own version, and check it
  --true "…"           words of the text that are true, though your profile doesn't say so
  --file               save the letter as Word and PDF
  --remove             forget the text

For agents:
  --draft <file> | -   a draft in the form that --json gives
  --order <file> | -   the answers as data: {"why":"…","say":"…","question":"…","to":"…","use":["…"]}

I check each text for things you never told me, and I never send anything.`,
	"set": `jobproof set <job> <status> [--note "…"] [--dry-run]

Statuses: To apply, Applied, Screening, Interview, Technical test, Offer, Accepted, Rejected, Withdrawn, Skipped, Closed`,
	"import": `jobproof import <file>     bring in a Career hub backup or a jobproof export (JSON)`,
	"export": `jobproof export [--csv]    write every job to standard output`,
	"skill": `jobproof skill install [--project]    for all your folders, or only for this one
jobproof skill                        print the skill`,
}

func (a *App) help(args []string) error {
	if len(args) > 0 && usage[args[0]] != "" {
		fmt.Fprintln(a.Out, usage[args[0]])
		return nil
	}
	fmt.Fprint(a.Out, help)
	return nil
}

func suggestion(name string) string {
	best, shortest := "", 3
	for _, command := range slices.Sorted(maps.Keys(usage)) {
		if d := editDistance(name, command); d < shortest {
			best, shortest = command, d
		}
	}
	if best == "" {
		return ""
	}
	return fmt.Sprintf("; did you mean %q?", best)
}

func editDistance(a, b string) int {
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := 1; i <= len(a); i++ {
		diagonal := row[0]
		row[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			diagonal, row[j] = row[j], min(row[j]+1, row[j-1]+1, diagonal+cost)
		}
	}
	return row[len(b)]
}
