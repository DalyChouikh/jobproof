# Your resume and your texts for one job

Press `w` on a job in the terminal app, or open "Apply" on the page. jobproof shows what this job needs now, and what you have already.

## A resume, only when it helps

If one of your own resumes says everything you have that the ad names, jobproof tells you to send that one. If it leaves something out, you can make one for this job, as Word and PDF:

- It starts from your closest resume and keeps its order, its headings and its groups of skills. You pick the jobs, projects and skills that go in.
- Your lines stay word for word. jobproof chooses and sorts them, and never rewrites or translates. Only the headline and the summary can be new: write them yourself, or let your AI draft them from your facts. You see that draft before it goes in, and a claim that nothing in your profile shows has to go or be confirmed by you.
- It has two pages at most, or one if you want. When there isn't enough room, what fits the job least stays out, and jobproof tells you what that was.
- There is one for each job. A new one replaces the old one, and you can remove it. If you changed the Word file yourself, jobproof asks first.

### Made for the programs that read applications

Most employers use an applicant tracking system (ATS). Guides of such systems and of career services agree on what they read well, and jobproof keeps to it: one column, plain headings, no tables, pictures or text boxes, dates in one form, your contact in the page and not in its header, real lists, and links behind words, such as the badge of a certificate. The tests print a resume and read it back, with every section, date and link. No tool can promise that every ATS reads every file, so look at what the form filled in before you send it.

## Letters, form answers and emails

jobproof first asks for what only you know, such as why you want this job. Then you write the text from your own facts, or your own AI writes a first draft from them. A letter greets the person the ad names, if you want that, or the company. You can add a text you wrote yourself, such as an old letter, so that drafts sound more like you. Short emails, such as a follow-up, a question about the ad, thanks after an interview or a withdrawal, are ready at once. It writes in English, French, German and Spanish.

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
