---
name: giff
description: >
  Answer the questions and requests left on lines of code with `i` in giff,
  the Git diff viewer, and write each answer back for giff to show.
  Requires the giff CLI.
allowed-tools:
  - Bash
  - Read
  - Grep
  - Glob
  - Edit
  - Write
---

# Answer the comments left in giff

Someone reading a diff or a file in giff puts the cursor on a line (or selects lines with `V`), presses `i`, and leaves a question or a request about those lines as a comment. This skill picks those comments up, answers them, and gives the answers back to giff.

Comments are kept per repository. `giff comment` only handles those of the Git repository of the current directory, so run it inside the repository you are working on.

## Basic flow

Wait for comments in the background. End your turn while waiting, so that you can go on with the user's normal chat.

1. Start `giff comment next --forever` with the Bash tool, **with `run_in_background: true`** (it waits until a comment arrives, and never times out). Once it is started, say in one short sentence that you are waiting for comments from giff, and end your turn. Do not stay in the same turn waiting for the result
2. When a comment arrives, the command ends and you are notified. Read its output (JSON)
   - `path` and `startLine` / `endLine`: the file and the lines the comment is on (relative to the root of the repository, 1-based)
   - `view`: what was being looked at in giff (`unstaged diff`, `staged diff`, `file`, `PR diff`, `commit <hash>` and so on). With `commit`, the line numbers are those of the file in that commit
   - `code`: the lines the comment is on, with `+` / `-` when they are of a diff
   - `question`: the question or the request to answer now
   - `thread`: the whole exchange of the comment (`from` is `you` for the user of giff, and `claude` for the answers so far). When it has two messages or more, answer `question` in light of what came before. The user can add to it without waiting for an answer, so several `you` may follow one another. Everything not answered yet is gathered in `question`
3. Read around the lines, and elsewhere in the repository as needed, and answer `question`
   - For a question, write the answer
   - When asked to change the code, change it, then write what you changed and how
4. Give the answer back to giff, through standard input:
   ```bash
   giff comment answer <id> <<'EOF'
   (the answer)
   EOF
   ```
   - When the user added to the comment while you were answering, `answer` prints `... more message(s) came in ...`. The next wait returns the same comment at once with what was added, so answer it there
5. Start waiting in the background again as in 1, and end your turn. Do not say that you are waiting this time (that sentence is only for the first start with `/giff`)
6. When the command ends without a comment (an error, or it was stopped from outside), say in one sentence that the waiting has stopped and why, and finish. Do not start it again yourself (the user resumes it by running `/giff` again)

## Rules for waiting

- The user's chat comes first. When they bring up something else while you wait (a question, a commit, a push and so on), answer only that. Do not add that you are still waiting, or how the waiting is going
- Mention the waiting only twice: in the one sentence when it first starts, and in the one sentence when it has stopped
- Wait only once at a time. When `giff comment next --forever` is already running in the background, do not start another
- When the user tells you to stop waiting, stop that background command
- When the notification comes in the middle of other work, answer the comment at a good stopping point of that work. A comment picked up stays `in_progress` until it is answered, and running `giff comment next` returns the same one again

## How to answer

- The answer shows in a plain text area of giff, so use no Markdown tables or headings, and keep it short. Code can be written as it is
- Answer in the same language as `question`
- Do not do anything the comment does not ask for
- When you cannot answer, or are not sure what to do, give that and the reason back as the answer
