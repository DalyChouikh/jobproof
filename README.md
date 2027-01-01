# jobproof

It finds jobs that fit you, or takes a link you have. For each job it tells you if you can really apply, and shows the sentence that proves it.

```
$ jobproof check https://jobs.example.com/northwind/backend-intern

Backend Engineering Intern · Northwind Labs · Hamburg, Germany
ASK FIRST   65/100   send: CV Backend.pdf

  ✓ Open           The page still shows the job
  ✓ Studies        It wants a student, with no place given
  ✓ Language       It asks for English B2; yours is B2
  ? Language       It isn't clear if German is required or only useful
                   “German (B1), useful for calls with the people on site”
  ✓ Start          It starts in March 2027
  ✓ Length         It lasts 6 months
```

Many job tools score how well your skills match. jobproof first checks what stops people before anyone reads their skills: the job is closed, it wants a student of another country, it needs fluent German, it asks for five years of experience, it lasts twelve months and you have six.

It never applies for you and never sends anything.

## Install

```
go install github.com/DalyChouikh/jobproof/cmd/jobproof@latest
```

Or download it for Windows, macOS or Linux from [Releases](https://github.com/DalyChouikh/jobproof/releases). It's one file.

## Start

```
jobproof
```

That opens the app. It starts with your resume:

1. Let it look for the file by name in Desktop, Documents and Downloads, or give the path. It reads PDF, Word (.docx), OpenDocument and text, and you can pick several.
2. Check one page with everything it found: jobs, projects, studies, degree, skills, languages and links. Change what is wrong. Nothing is saved before your yes.
3. Answer what a resume rarely says: what you look for, when you can start, where you want to work and how many days in the office, the least pay you'd accept, where you already may work, and what you never want. You pick from lists and type only what can't be listed.

No resume? Pick your skills from a list and add your projects by hand. Press `p` for your profile to add, remove or change one resume at any time. The others stay as they are.

Then press `n` to find jobs, or paste a link to one, and read the proof. For each job you also see which of your projects proves which skill, what is missing, and which of your resumes to send. The app keeps your list of jobs, with their status and history. Every key you can press is shown at the bottom.

Everything also works as a command, for scripts and AI agents:

```
jobproof web             # the same app as a page, in a window of its own
jobproof setup           # the same setup, like a chat
jobproof find            # new jobs that fit you
jobproof sources         # where it looks; add a site or switch one off
jobproof check <link>
jobproof check --ai <link>   # your own AI reads the ad too
jobproof resume 12       # which resume to send for job 12, or a new one for it
jobproof write 12        # a letter, a form answer or an email for job 12
jobproof list
jobproof settings        # your AI and its model, and where files go
jobproof skill install   # teaches your AI agent to use it
```

`jobproof setup` asks one question at a time. Some have options you pick. For the others you type what you want, jobproof tells you what it understood, and saves it only after your yes:

```
When can you start, and how long can it last?
> february to april 2027, 4 to 6 months
I understood: You can start from February to April 2027, for 4 to 6 months.
Is that right? Say yes, or type it again:
```

## In a window, instead of the terminal

```
jobproof web
```

This opens jobproof as a page in a window of its own, if you have Chrome or Edge, or else in your usual browser. The first time, it reads your resume if you let it, asks what job you want, and shows how far you are. Your profile has every answer, and "Go through the setup again" starts from the beginning with your answers filled in. It does everything that the terminal app does, from your resume to the finished letter, with the same rules and the same files. You can use both, and switch whenever you like.

A job shows the answer, its score and every check together, beside the ad on a sheet of paper. Click a check, and the sentence that proves it is marked in yellow. When you change a letter, it's checked while you type. The page works with a mouse, by touch and with the keyboard alone, in light and dark, and in a narrow window.

It isn't a website. The page runs on your own computer, no other computer can open it, and other pages in your browser can't either. jobproof stops by itself after you close the window, once a search or a check that still runs is done. To open it in a browser you choose, `jobproof web --link` prints the link.

## Finding jobs

jobproof asks these places for jobs that fit your setup, and checks every one of them the same way as a link you paste:

| Place | What it has |
| --- | --- |
| Companies in your list | Every open job of the companies whose Greenhouse, Ashby, Lever, Personio, BambooHR or Workable jobs you checked before, straight from them |
| [Germany](https://germanydevjobs.com), [France](https://francedevjobs.com), [Spain](https://spain-devjobs.com) and [Poland Dev Jobs](https://poland-devjobs.com) | Tech jobs in these countries and Austria, seen on the employer's own site |
| [Arbeitnow](https://www.arbeitnow.com) | Jobs of the last days, mostly in Germany |
| [EURES](https://eures.europa.eu) | IT jobs of the public employment services in 31 European countries, such as the AMS in Austria, the Bundesagentur für Arbeit in Germany and France Travail. The source is the European Labour Authority |
| [Himalayas](https://himalayas.app) and [Jobicy](https://jobicy.com) | Remote jobs |

All of them let programs read their jobs. EURES wants ten seconds between two questions, so a search takes most of a minute, and brings the newest jobs there. One job on several sites is shown once, and jobs you already have are left out. Add the ones you like to your list, or hide them for good. If a site doesn't answer, jobproof says so instead of showing you less without a word.

**Old jobs.** A job older than 90 days is shown only when the employer's own site still had it in the last days, and it comes after the newer ones. Some companies leave an ad up for years, so an open ad doesn't always mean that they still hire. Press `b` to sort by the best match, the date or the score, here and in your own list. jobproof remembers it. The 90 days are `hide_after_days` in `rules.yaml`.

**Only some of them.** Press `f` to see only the jobs in some countries, from some sites, remote or on site, posted in the last days, or above a score. It works in your own list too, where you can also pick a status. Press `esc` to see all jobs again.

**Work in your own words.** The kinds of work that your resume shows come first. If yours isn't in the list, type it as a job title would say it, such as "Robotics" or "Embedded", and the search looks for that too.

**Work you don't want.** Press `p`, open "Never show me" and pick a kind of work, such as security. A search then leaves out every job whose title names it. A title that lists three kinds or more stays, because it says what the company does. You can also type a company or a word there.

**Add your own places.** Paste a job from a site it doesn't search yet, and after the verdict jobproof asks if it should look there too. Or press `w` to see every job site, switch some off, and add one with `a`, by the link of its list of jobs. A search you made on that site works too, with its filters. On a very big board that's the best way, because jobproof reads at most 60 ads per site in one search. Some boards list their jobs by number only. There, give it the link of a page that shows the jobs you look for.

Before it saves a site, it tries it: it reads what the site allows programs to do, finds how it lists its jobs, opens a few of them, and shows you what it found. Then you say if it's a job board or the website of one company. If the site says no to programs, or shows nothing without a browser, jobproof tells you and leaves it alone. It can't read the terms of use for you, and some sites forbid programs only there, so look at them before you add a site.

A job that you "can't apply" to stays in its own tab with the reason, so that you can see if the reason is wrong. Each site is asked once an hour at most.

It looks for software, data, AI and IT jobs only.

## Your resume and your texts for one job

Press `w` on a job. jobproof shows what this job needs now, and what you have already.

**A resume, only when it helps.** If one of your own resumes says everything you have that the ad names, jobproof tells you to send that one. If it leaves something out, you can make one for this job, as Word and PDF:

- It starts from your closest resume and keeps its order, its headings and its groups of skills. You pick the jobs, projects and skills that go in.
- Your lines stay word for word. jobproof chooses and sorts them, and never rewrites or translates. Only the headline and the summary can be new: write them yourself, or let your AI draft them from your facts. You see that draft before it goes in, and a claim that nothing in your profile shows has to go or be confirmed by you.
- It has two pages at most, or one if you want. When there isn't enough room, what fits the job least stays out, and jobproof tells you what that was.
- There is one for each job. A new one replaces the old one, and you can remove it. If you changed the Word file yourself, jobproof asks first.

**Made for the programs that read applications.** Most employers use an applicant tracking system (ATS). Guides of such systems and of career services agree on what they read well, and jobproof keeps to it: one column, plain headings, no tables, pictures or text boxes, dates in one form, your contact in the page and not in its header, real lists, and links behind words, such as the badge of a certificate. The tests print a resume and read it back, with every section, date and link. No tool can promise that every ATS reads every file, so look at what the form filled in before you send it.

**Letters, form answers and emails.** jobproof first asks for what only you know, such as why you want this job. Then you write the text from your own facts, or your own AI writes a first draft from them. A letter greets the person the ad names, if you want that, or the company. You can add a text you wrote yourself, such as an old letter, so that drafts sound more like you. Short emails, such as a follow-up, a question about the ad, thanks after an interview or a withdrawal, are ready at once. It writes in English, French, German and Spanish.

Whoever wrote it, the text is checked before it goes out:

```
$ jobproof write 12 letter --text mine.txt

Fix this before it goes out:
  ! “Kubernetes”: The ad names it, but nothing in your profile shows that you know it. Don't let it sound as if you do.
  ! “5”: I can't find this in what you told me or in the ad. Keep it only if it's true.
  ! “led a”: Nothing you told me says that you led people or a project. Keep it only if it's true.

The guides would change this:
  · “highly motivated”: Anybody can write this about themselves. Say what you did instead. (University of Kassel)
  · The letter never names Fabrikam, so it reads as if it could go to anybody. (Université Paris Cité)
```

- **Facts.** Skills, numbers, dates, names and claims that you never told jobproof are marked. If one is true, say so, and it stops asking.
- **Guides.** The tips come from career services and job sites that say what recruiters read, and each one names its guide. Set phrases, words copied from the ad and sentences you already wrote to another company are pointed out too.
- **Your words.** With an AI's draft you can see what each sentence was made from. Finish it yourself: your own reason and your own details are what makes it yours, and no tool can make them up for you.

jobproof doesn't guess if a text was written by an AI, because nobody can prove that from the style. You copy the text and send it yourself.

## Nothing invented

jobproof keeps only what it can show you:

- What it says about you is in your file, in your words, or in what you picked. If you let an AI read your resume too, every job, project and skill it names must be in the file, or it's dropped.
- In a resume it makes, the lines are your own. Its headline and summary, and every text for a job, are checked against what you told it.
- Every "can't apply" comes with the sentence that proves it, or with a page that shows the job is closed.
- The score counts only what the ad states and your profile answers. The rest is shown as "–" and counts neither for nor against you.
- When something isn't clear, the answer is "ask first", never "can't apply".

## The full check, with your own AI

Without an AI, jobproof reads the ad with fixed rules. That's quick, but sentences are hard for simple rules. If you have Claude Code, Codex, the GitHub Copilot CLI, OpenCode or the Antigravity CLI, it can read the ad too: press `a` on a job in the app, or add `--ai` to `jobproof check`.

Open "AI" in your profile to choose. jobproof looks which of them are on your computer and signed in, and asks each one for the models that your account has. "Test it" sends a short question, so you know that your choice works. For one that you don't have yet, you see what it needs and the line that installs it. You run that line yourself.

You always see which AI and which model works for you, and later which one read an ad or wrote a first draft. Claude Code starts with Opus 5.6 and Codex with GPT-6.3 Astra, and the others with the model you picked there. `jobproof settings --model` picks another one too.

The verdict still comes from code, and the AI is checked:

1. Every claim needs a quote. jobproof looks for the quote in the ad and refuses the claim if it isn't there.
2. If jobproof's own rules found a sentence about languages, studies or permits that the AI didn't mention, you hear about it.
3. If the two disagree on a date or a length, the answer is "ask first".

jobproof starts the program on your computer, in an empty folder, with its web search and shell turned off. It works under your own account, and each full check counts toward your limits there. jobproof never sees your login, and no AI starts unless you ask for it.

**If you use Claude Code with a Pro or Max plan:** Anthropic [asks programs made by others to use an API key](https://code.claude.com/docs/en/legal-and-compliance). Its rules don't clearly say if such a program may start the Claude Code on your own computer. The app tells you this before you choose.

**If you use OpenCode:** the text goes to the model you picked there. Some of its free models [may use what they read](https://github.com/anomalyco/opencode/blob/dev/services/site/src/docs/content/console/models.mdx#privacy) to improve themselves, so look that up before you send a resume.

**If you use the GitHub Copilot CLI:** GitHub [may use what it reads](https://github.blog/news-insights/company-news/updates-to-github-copilot-interaction-data-usage-policy/) to train its models, unless you turn that off in your GitHub settings. Each question counts toward your plan.

**If you use the Antigravity CLI:** Google's [terms](https://antigravity.google/terms) allow other programs to start it. They also say that Google may use what it reads and that people may review it, unless you turn off telemetry in its settings. Antigravity saves every conversation on your computer, so jobproof deletes its own right after.

## From your AI agent

After `jobproof skill install`, open your agent and talk to it:

- "Set up jobproof with me. My resume is in this folder."
- "Can I apply to this one? https://…"
- "I applied to Northwind yesterday."

Here the agent reads the ad itself, and jobproof checks it in the same way.

jobproof has no account, no website and no API key.

## The three verdicts

| Verdict | Meaning |
| --- | --- |
| Can apply | Nothing in the ad stops you |
| Ask first | Something isn't clear. You get the question to send |
| Can't apply | Something stops you, and here is the proof |

When an ad doesn't mention something, that's a note, not a verdict. Years of experience and a degree never lead to "can't apply" on their own, because companies often take people with less.

More days in the office than you want means "ask first", with the question to send. Pay never changes the verdict: jobproof shows what the ad says, and warns you when it's less than the least you want. It compares months with years, and nothing else: it doesn't convert currencies or guess hours.

Below the verdict, "Good to know" lists what else the ad says that you'd want to read before you apply: night, weekend and on-call work, hours a week, travel, a driving licence, what to send, whether they want a cover letter, rules on using AI, a test and a background check. Each one comes with its sentence. None of them changes the verdict or the score. If something isn't listed, jobproof didn't find it, which doesn't prove that it isn't there.

The score from 0 to 100 only sorts your list, and never changes a verdict. It's the share of the points that could be checked, and each part says why:

```
Skills    27/40  you have 2 of the 3 it asks for
Area      20/20  Backend is what you look for
Dates     –      the ad gives no dates
Language  15/15  you speak what it asks for
Location  10/10  you picked Germany
```

When an ad asks for "AWS, GCP or Azure", one of them is enough. Lacking a skill that is only a plus costs nothing, and a skill that the ad only mentions, such as a customer's name, isn't counted.

## Which links work

| Site | How |
| --- | --- |
| Greenhouse, Ashby, Lever, Personio, BambooHR, Workable | The company's own job feed, also when a Greenhouse or Ashby job is shown on the company's own site |
| Germany, France, Spain and Poland Dev Jobs | Their text version |
| Himalayas, Jobicy, EURES | Their public list for programs |
| Other career pages, such as SmartRecruiters, Teamtailor or Recruitee | The page itself |
| Pages that stay empty without a browser | Opened out of sight in the Chrome, Edge, Brave, Chromium or Vivaldi you already have |
| LinkedIn | Never opened. Paste the text instead |

Paste the link as you got it: from an email, with tracking, or in the middle of a sentence. A PDF works too.

Some pages stay closed: those that ask for a sign-in or a human check, as Workday often does, and sites that refuse automatic reading. jobproof respects that. The app then offers to open the page in your browser, so that you can copy its text. In a command, give the text yourself: `jobproof check <link> --text ad.txt --title "…" --company "…"`

## Your data

Everything stays on your computer. One folder has `profile.yaml`, `career.yaml`, `facts.md`, `rules.yaml` and `sources.yaml`, which you can edit, `tracker.db` with your jobs and texts, and `search.json` with the last search. `jobproof setup --show` tells you where it is. Set `JOBPROOF_HOME` to use another folder. `jobproof export` writes all your jobs as JSON or CSV. The letters and resumes it makes are in a folder called `jobproof` in your documents. If Windows protects that folder from programs, they go to `jobproof` in your home folder, and jobproof tells you. You can also choose a folder in your profile.

Your resume stays where it is. jobproof remembers its path and what you confirmed, and leaves out your street address, birth date, nationality and photo. A browser doesn't tell where a file is, so if you pick your resume on the page, jobproof keeps a copy of it in its own folder. The first time you make a letter or a resume, it shows the email, phone number and town it finds in your resume, and keeps only those you say yes to.

jobproof itself connects only to the job page you give it, to the job system behind that page, and, when you search, to the places listed above and the sites you added. In a search they see the kind of work and the countries you look or live in, and nothing else about you. When a page needs a browser, jobproof starts yours for a few seconds with an empty profile, so the page sees none of your logins, cookies or history. For a full check, jobproof sends your AI the text of the ad and nothing about you. For a first draft, it sends the ad, what you typed for that text, the lines of the jobs and projects you picked, and your school, start date, languages and the skills that the ad names. For the headline and summary of a resume, it also sends the ones you have. If you added a text of your own, that goes too. It keeps your name and contact out of that. Codex adds your own `AGENTS.md` by itself, if you have one. Your AI gets your resume only if you ask for that in the setup, and then the whole text, under that AI's terms. An agent that runs jobproof sees what jobproof prints.

## What's not there yet

- Internships are checked most closely. For other jobs it doesn't compare the ad with your notice period or driving licence.
- It doesn't translate your resume. A resume for one job is in the language of your own lines.
- The check of a text finds what it can compare: skills, numbers, dates, names and common claims. Read the text yourself before you send it.
- It can't read a scanned resume or an old `.doc` file. Export it as PDF or `.docx`.
- It reads ads in English, German, French and Spanish.
- The search knows the places listed above and the ones you add, not every job on the internet, and only software, data, AI and IT jobs.
- The page opens with a command, and has no icon of its own in the start menu yet. A phone can't open it.
- Only Claude Code, Codex, the GitHub Copilot CLI, OpenCode and the Antigravity CLI can do the full check from inside jobproof. Others can use the skill.
- The skill uses the shared skill format, but it hasn't been tried in every agent. If it goes wrong in yours, please open an issue with the job link.

It gives information, not legal advice. For a visa, ask the embassy or the company.

MIT License. Country names come from Unicode CLDR, see [NOTICE](NOTICE).
