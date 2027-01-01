# Finding jobs

jobproof asks these places for jobs that fit your setup, and checks every one of them the same way as a link you paste:

| Place | What it has |
| --- | --- |
| Companies in your list | Every open job of the companies whose Greenhouse, Ashby, Lever, Personio, BambooHR or Workable jobs you checked before, straight from them |
| [Germany](https://germanydevjobs.com), [France](https://francedevjobs.com), [Spain](https://spain-devjobs.com) and [Poland Dev Jobs](https://poland-devjobs.com) | Tech jobs in these countries and Austria, seen on the employer's own site |
| [Arbeitnow](https://www.arbeitnow.com) | Jobs of the last days, mostly in Germany |
| [EURES](https://eures.europa.eu) | IT jobs of the public employment services in 31 European countries, such as the AMS in Austria, the Bundesagentur für Arbeit in Germany and France Travail. The source is the European Labour Authority |
| [Himalayas](https://himalayas.app) and [Jobicy](https://jobicy.com) | Remote jobs |

All of them let programs read their jobs. EURES wants ten seconds between two questions, so a search takes most of a minute, and brings the newest jobs there. One job on several sites is shown once, and jobs you already have are left out. Add the ones you like to your list, or hide them for good. If a site doesn't answer, jobproof says so instead of showing you less without a word.

The keys below are those of the terminal app. The page has a button for each of them.

## Old jobs

A job older than 90 days is shown only when the employer's own site still had it in the last days, and it comes after the newer ones. Some companies leave an ad up for years, so an open ad doesn't always mean that they still hire. Press `b` to sort by the best match, the date or the score, here and in your own list. jobproof remembers it. The 90 days are `hide_after_days` in `rules.yaml`.

## Filters

Press `f` to see only the jobs in some countries, from some sites, remote or on site, posted in the last days, or above a score. It works in your own list too, where you can also pick a status. Press `esc` to see all jobs again.

## Your own kinds of work

The kinds of work that your resume shows come first. If yours isn't in the list, type it as a job title would say it, such as "Robotics" or "Embedded", and the search looks for that too.

## Work you don't want

Press `p`, open "Never show me" and pick a kind of work, such as security. A search then leaves out every job whose title names it. A title that lists three kinds or more stays, because it says what the company does. You can also type a company or a word there.

## Add your own places

Paste a job from a site it doesn't search yet, and after the verdict jobproof asks if it should look there too. Or press `w` to see every job site, switch some off, and add one with `a`, by the link of its list of jobs. A search you made on that site works too, with its filters. On a very big board that's the best way, because jobproof reads at most 60 ads per site in one search. Some boards list their jobs by number only. There, give it the link of a page that shows the jobs you look for.

Before it saves a site, it tries it: it reads what the site allows programs to do, finds how it lists its jobs, opens a few of them, and shows you what it found. Then you say if it's a job board or the website of one company. If the site says no to programs, or shows nothing without a browser, jobproof tells you and leaves it alone. It can't read the terms of use for you, and some sites forbid programs only there, so look at them before you add a site.

A job that you "can't apply" to stays in its own tab with the reason, so that you can see if the reason is wrong. Each site is asked once an hour at most.

It looks for software, data, AI and IT jobs only.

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
