# The full check, with your own AI

Without an AI, jobproof reads the ad with fixed rules. That's quick, but sentences are hard for simple rules. If you have Claude Code, Codex, the GitHub Copilot CLI, OpenCode or the Antigravity CLI, it can read the ad too: press `a` on a job in the terminal app, pick "Full check with AI" on the page, or add `--ai` to `jobproof check`.

Open "AI" in your profile to choose. jobproof looks which of them are on your computer and signed in, and asks each one for the models that your account has. "Test it" sends a short question, so you know that your choice works. For one that you don't have yet, you see what it needs and the line that installs it. You run that line yourself.

You always see which AI and which model works for you, and later which one read an ad or wrote a first draft. Claude Code starts with Opus 5.6 and Codex with GPT-6.3 Astra, and the others with the model you picked there. `jobproof settings --model` picks another one too.

The verdict still comes from code, and the AI is checked:

1. Every claim needs a quote. jobproof looks for the quote in the ad and refuses the claim if it isn't there.
2. If jobproof's own rules found a sentence about languages, studies or permits that the AI didn't mention, you hear about it.
3. If the two disagree on a date or a length, the answer is "ask first".

jobproof starts the program on your computer, in an empty folder, with its web search and shell turned off. It works under your own account, and each full check counts toward your limits there. jobproof never sees your login, and no AI starts unless you ask for it.

## What to know about each one

- **Claude Code with a Pro or Max plan:** Anthropic [asks programs made by others to use an API key](https://code.claude.com/docs/en/legal-and-compliance). Its rules don't clearly say if such a program may start the Claude Code on your own computer. The app tells you this before you choose.
- **OpenCode:** the text goes to the model you picked there. Some of its free models [may use what they read](https://github.com/anomalyco/opencode/blob/dev/services/site/src/docs/content/console/models.mdx#privacy) to improve themselves, so look that up before you send a resume.
- **GitHub Copilot CLI:** GitHub [may use what it reads](https://github.blog/news-insights/company-news/updates-to-github-copilot-interaction-data-usage-policy/) to train its models, unless you turn that off in your GitHub settings. Each question counts toward your plan.
- **Antigravity CLI:** Google's [terms](https://antigravity.google/terms) allow other programs to start it. They also say that Google may use what it reads and that people may review it, unless you turn off telemetry in its settings. Antigravity saves every conversation on your computer, so jobproof deletes its own right after.

## From your AI agent

After `jobproof skill install`, open your agent and talk to it:

- "Set up jobproof with me. My resume is in this folder."
- "Can I apply to this one? https://…"
- "I applied to Northwind yesterday."

Here the agent reads the ad itself, and jobproof checks it in the same way.
