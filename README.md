<div align="center">
  <p>
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="docs/media/logo-dark.svg">
      <img src="docs/media/logo-light.svg" alt="jobproof" height="72">
    </picture>
  </p>
  <p><b>Can I really apply to this job? And which sentence of the ad proves it?</b></p>
</div>

jobproof finds jobs that fit you, or takes a link you have. It reads each ad, tells you if you can really apply, and marks the sentence that proves it.

<p>
  <picture>
    <source media="(prefers-reduced-motion: reduce) and (prefers-color-scheme: dark)" srcset="docs/media/page-dark-still.webp">
    <source media="(prefers-reduced-motion: reduce)" srcset="docs/media/page-light-still.webp">
    <source media="(prefers-color-scheme: dark)" srcset="docs/media/page-dark.webp">
    <img src="docs/media/page-light.webp" width="100%" alt="The page: a search finds 11 jobs. One of them can be applied to. Another can't, because it starts in January 2027 and lasts twelve months, and that sentence is marked in yellow in the ad.">
  </picture>
</p>

Many job tools score how well your skills match. jobproof first checks what stops people before anyone reads their skills: the job is closed, it wants a student of another country, it needs fluent German, it asks for five years of experience, it lasts twelve months and you have six.

It never applies for you and never sends anything. It runs on your own computer, with no account, no website and no API key.

## Three answers

| Answer | What it means |
| --- | --- |
| <img src="docs/media/can-apply.svg" width="28" alt="" align="absmiddle">&nbsp; **Can&nbsp;apply** | Nothing in the ad stops you |
| <img src="docs/media/ask-first.svg" width="28" alt="" align="absmiddle">&nbsp; **Ask&nbsp;first** | Something isn't clear. You get the question to send |
| <img src="docs/media/cant-apply.svg" width="28" alt="" align="absmiddle">&nbsp; **Can't&nbsp;apply** | Something stops you, and here is the proof |

Code decides the answer, never an AI. In doubt it's "ask first", because a wrong "can't apply" would hide a good job from you. [How the answer and the score work](docs/answers.md)

## Install

```
go install github.com/DalyChouikh/jobproof/cmd/jobproof@latest
```

Or download it for Windows, macOS or Linux from [Releases](https://github.com/DalyChouikh/jobproof/releases). It's one file.

## Start

There are two ways to use it, with the same rules and the same files. You can switch whenever you like.

```
jobproof web     # in a window of its own, as in the film above
jobproof         # in the terminal, as in the film below
```

The first time, it reads your resume, shows you what it found, and asks what the resume doesn't say, such as when you can start. Nothing is saved before your yes. [First steps](docs/first-steps.md)

<p>
  <picture>
    <source media="(prefers-reduced-motion: reduce) and (prefers-color-scheme: dark)" srcset="docs/media/terminal-dark-still.webp">
    <source media="(prefers-reduced-motion: reduce)" srcset="docs/media/terminal-light-still.webp">
    <source media="(prefers-color-scheme: dark)" srcset="docs/media/terminal-dark.webp">
    <img src="docs/media/terminal-light.webp" width="100%" alt="The terminal app: a search finds 11 jobs. For one of them the answer is Ask first, because the ad asks for the right to work in Germany, and jobproof writes the question to send.">
  </picture>
</p>

## What it does

- **Finds jobs** in Europe and remote, from public job services, job sites that let programs read them, and the companies you already looked at. Add your own sites, and filter by country, age, score and more. [Finding jobs](docs/finding-jobs.md)
- **Checks a link** from almost any job page, as you got it, or the text if the page is closed. [Which links work](docs/finding-jobs.md#which-links-work)
- **Picks the resume to send.** If yours leave something out, it makes one for this job from your own lines, as Word and PDF, in a form that application systems read well. [Your resume and your texts](docs/resumes-and-letters.md)
- **Helps you write** letters, form answers and emails, and marks every skill, number and name that you never told it. [Letters, form answers and emails](docs/resumes-and-letters.md#letters-form-answers-and-emails)
- **Reads the ad with your own AI too**, if you want: Claude Code, Codex, GitHub Copilot CLI, OpenCode or Antigravity CLI. Each claim needs a quote that is really in the ad. [The full check](docs/ai.md)
- **Keeps your list of jobs**, with their status and history.

## Commands

Everything also works as a command. Scripts and AI agents add `--json` to get an answer that they can read.

```
jobproof find                # new jobs that fit you
jobproof check <link>        # can I apply to this one?
jobproof check --ai <link>   # your own AI reads the ad too
jobproof resume 12           # which resume to send for job 12, or a new one for it
jobproof write 12            # a letter, a form answer or an email for job 12
jobproof list                # your jobs
jobproof sources             # where it looks; add a site or switch one off
jobproof setup               # the questions about you, like a chat
jobproof settings            # your AI and its model, and where files go
jobproof skill install       # teaches your AI agent to use it
```

After the last one, you can ask your agent "Can I apply to this one?" and give it the link. [From your AI agent](docs/ai.md#from-your-ai-agent)

## Your data

Your profile, your jobs and your texts stay in one folder on your computer. In a search, job sites see only the kind of work and the countries you look or live in. An AI gets something only when you ask for it, and never your name or contact, unless you let it read your whole resume. [What goes where](docs/your-data.md)

## Not there yet

- Internships are checked most closely. For other jobs, it doesn't compare the ad with your notice period or driving licence.
- It looks for software, data, AI and IT jobs, on the sites it knows and the ones you add.
- It reads ads in English, German, French and Spanish, and doesn't translate your resume.
- It can't read a scanned resume or an old `.doc` file. Export it as PDF or `.docx`.
- The check of a text finds what it can compare: skills, numbers, dates, names and common claims. Read the text yourself before you send it.
- The page opens with a command, and has no icon of its own in the start menu yet. A phone can't open it.
- The skill uses the shared skill format, but it hasn't been tried in every agent. If it goes wrong in yours, please open an issue with the job link.

It gives information, not legal advice. For a visa, ask the embassy or the company.

MIT License. Country names come from Unicode CLDR, see [NOTICE](NOTICE).
