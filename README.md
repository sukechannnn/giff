<p align="center">
<img src="./docs/images/giff_icon.png" width="120" alt="giff">
</p>

# giff

English | [日本語](https://github.com/sukechannnn/giff/blob/main/README.ja.md)

**Leave a question on a line of the diff, and Claude Code answers it right there.**

`giff` is a terminal tool for reviewing changes with Claude Code, your own or those it is writing. Read the diff as it changes, ask about a line or have it fixed on the spot, and follow the code from the diff to its definitions and its pull request.

![giff demo](./docs/images/demo.gif)

- **Ask on the line** — `i` leaves a question or a request on a line. Claude Code, waiting with `/giff`, answers under it and changes the code when you ask for that. Reply there to go on. ([Asking Claude Code](#asking-claude-code))
- **Follow the code** — `go` jumps from the diff to the definition of a word, and from a definition to its uses. `f` opens the whole file among those of the repository, and `Ctrl+B` there shows its blame. ([Jump to definition](./docs/definition-jump.md))
- **From local changes to the pull request** — `pr` shows the diff of the pull request, and `ppr` that with your local changes on top, the lines not pushed yet marked. `b` lists the branches with the state of their pull requests, to switch to one.
- **Live** — the diff follows the files as you or Claude Code edit them.

giff is for reading: it does not stage, discard or commit.

`ppr`, the diff of the pull request with your local changes on top:

![The PR diff with the local changes on top](./docs/images/ppr.gif)

## Install

giff runs on macOS and Linux (amd64 / arm64).

**homebrew (macOS / Linux):**

```console
$ brew install --cask sukechannnn/tap/giff
```

To update, run `brew upgrade --cask giff`, then `giff comment install-skill` again if you use the Claude Code skill.

**go install:**

```console
$ go install github.com/sukechannnn/giff@latest
```

**prebuilt binary:**

Download the archive for your platform from the [releases page](https://github.com/sukechannnn/giff/releases), extract it, and put `giff` on your `PATH`:

```console
$ tar -xzf giff_<version>_linux_amd64.tar.gz
$ sudo mv giff /usr/local/bin/
```

**build from source:**

```console
$ git clone https://github.com/sukechannnn/giff.git
$ cd giff
$ go build -o giff
```

## Usage

```console
$ giff              # view current changes, refreshed as files change
$ giff --no-watch   # do not refresh when files change
$ giff -v           # show version
```

To have Claude Code answer, install its skill once with `giff comment install-skill`, and run `/giff` in Claude Code in the same repository. The pull request features (`pr`, `ppr`, `b`, `o`) use the [GitHub CLI](https://cli.github.com/) (`gh`).

### File List

| Key | Action |
|-----|--------|
| `j` / `k` | Move cursor |
| `H` / `L` | Collapse/expand directory |
| `s` | Split view |
| `w` | Hide whitespace |
| `W` | Wrap the lines that run off the right edge of the diff (again to turn it off) |
| `/` / `Ctrl+G` | Grep the diffs (narrows the list to files with matching changed lines; in the file browser, files with matching lines). With no match the grep is dropped |
| `Ctrl+F` | Filter files by name (globs, and comma separated lists) |
| `!` | Hide files by path — the inverse of `Ctrl+F`, e.g. `generated,node_modules` |
| `v` | Open in `$EDITOR`, which may have options, as in `code --wait` (at the current hit while a `/` grep is active) |
| `n` / `N` | Next / prev grep hit (while a `/` grep is active) |
| `Ctrl+L` | Git log: the commits of the pull request of the branch (those its base branch does not have), or the whole log when there are none |
| `pr` | PR diff — the branch's changes as GitHub shows them, even after they are committed and pushed |
| `ppr` | PR + local diff — the pull request diff and the local changes as one, from where the branch forked off its base up to the working tree; the lines not pushed yet are marked `┃`, and it follows the files as they change |
| `b` | Switch branches — the local branches and those of the open pull requests, with their titles and what became of them: draft, approved, merged... (first the other branches of the issue the current one works on, by the number in their names as in `fix/1234-short-name`, marked `┃`; then the bases of the current branch's pull request and the default branch; the others follow in four groups — the branches of your own pull requests, your branches without one, the branches of others' pull requests, and others' branches without one — those with a pull request in the order the pull requests were opened, those without the newest branch first; an open pull request's branch is checked out up to date with `gh pr checkout`; `y` copies the name of the branch under the cursor, and `o` opens its pull request in the browser). It works in the file browser (`f`) and the PR diff (`pr`) too, which then shows the pull request diff of the branch switched to |
| `o` | Open the pull request of the branch checked out in the browser, or the branch on GitHub when it has none yet (with the GitHub CLI; works in every view) |
| `Ctrl+B` | In the file browser (`f`), show or hide the blame: the commit that last changed each line on its left, and the one of the cursor's line in the status bar |
| `f` | File browser — the files of the repository, those Git does not track in gray (ignored ones included), opened at the file under the cursor (`f` again or `Esc` returns to the diffs) |
| `.` | In the file browser, hide or show what Git does not track. A directory with nothing tracked in it, such as `node_modules/` or a `tmp/` directory, is listed closed and read only when it is opened, so the list stays as fast. The grep (`/`, `Ctrl+G`) and the jump to a definition (`go`) leave these files out |
| `I` | The comments left with `i` in the diff view and their answers |
| `t` | Open a terminal pane — run a command, `Tab` scrolls its output |
| `Enter` | Switch to diff view |
| `q` | Quit |

### Diff View

| Key | Action |
|-----|--------|
| `j` / `k` | Move cursor |
| `gg` / `G` | Top / bottom |
| `V` | Select lines |
| `/` | Search |
| `Ctrl+G` | Grep every diff, as `/` in the file list does |
| `n` / `N` | Next / prev match of the search, or of the word under the `]` cursor (steps into the next file while a `/` grep is active) |
| `]` / `[` | Move a cursor word by word, on to the next / prev line at the end, highlighting every occurrence of the word, which `n` / `N` walk; `Ctrl+G` greps every diff for the word, as `/` in the file list does; `Esc` drops it |
| `l` / `h` (on a word) | Stretch the word under the `]` cursor over the next / previous word, with what lies between, e.g. `scheduled` → `scheduled-ecs` → `scheduled-ecs-task` (outside a word, they scroll sideways) |
| `go` | Jump to the definition of the word under the `]` cursor, found with `git grep`. From a diff, a definition in a file with changes is shown in its diff, and any other in the whole file (several candidates are listed with a preview of their code to pick from, those in the diffs before any other; on the `source` of a Terraform module, the module's files; see [the details](./docs/definition-jump.md)). On a definition, it jumps to where the word is used instead, listed after its other definitions |
| `Ctrl+O` / `Ctrl+I` | Back to where `go` was pressed, and forward again, as in Vim (`Ctrl+I` only in a terminal that tells it from `Tab`, such as Ghostty or kitty) |
| `i` | Leave a question or a request on the line under the cursor, or the lines selected with `V`, for Claude Code to answer (see [Asking Claude Code](#asking-claude-code)). On a line with a comment, open it, and `i` again to reply to Claude Code there |
| `I` | The chat with Claude Code on the comment of the line under the cursor, or else the list of all the comments |
| `D` | Delete the comment on the line under the cursor |
| `v` | Open in `$EDITOR` at the line under the cursor |
| `e` | Toggle fold |
| `s` | Split view |
| `w` | Hide whitespace |
| `W` | Wrap the lines that run off the right edge of the diff (again to turn it off) |
| `y` | Yank lines, without the indentation they share (the word while `]` / `[` is on one) |
| `Y` | Copy file path |
| `f` | Show the whole file at the cursor (`f` again or `Esc` returns to the diff) |
| `L` / `Ctrl+L` | Copy `path:line` of the line under the cursor (`path:start-end` of the lines selected with `V`) |
| `pr` | PR diff |
| `ppr` | PR + local diff — the pull request diff and the local changes as one, from where the branch forked off its base up to the working tree; the lines not pushed yet are marked `┃`, and it follows the files as they change |
| `b` | Switch branches |
| `o` | Open the branch's pull request in the browser (the branch on GitHub when it has none) |
| `Ctrl+B` | In the file browser, show / hide the blame |
| `Ctrl+F` | Filter files by name (the focus goes to the file list) |
| `Ctrl+E` / `Ctrl+Y` | Scroll |
| `Ctrl+D` / `Ctrl+U` | Scroll half a page down / up |
| `Ctrl+N` / `Ctrl+P` (`PgDn` / `PgUp`) | Scroll a page down / up |
| `Esc` | Back to file list |
| Mouse drag | Copy the text dragged over, within the pane or the comment it starts in: no line numbers, borders or file list, and wrapped lines joined. Hold `Shift` (`Option` in iTerm2) to select with the terminal instead |
| `q` | Quit |

The PR diff (`pr`) and the commits of the Git log (`Ctrl+L`) take the keys above too, except opening the PR diff, and, in the Git log, opening the Git log and switching branches (`b`). The file browser (`f`, from where `f` or `Esc` comes back) and jumping to a definition (`go`) work in the PR diff, whose files are those of the branch checked out, but not in the Git log. The PR + local diff (`ppr`) is the PR diff with the local changes on top, committed or not, untracked files included: its lines are those of the files as they are now, so a comment left for Claude Code stays on its lines, and what Claude Code changes shows there within a couple of seconds, marked `┃` until it is pushed. In the PR diff, `r` reloads it after new commits, and `b` switches branches and shows the PR diff of the one switched to.

## Asking Claude Code

`i` in the diff view (or the file view) opens a text area right under the line under the cursor, or the lines selected with `V`, as GitHub does for a review comment, to leave a question or a request on them. `Enter` saves it as a comment (`Shift+Enter` for a new line, or `Option+Enter` in a terminal that cannot tell `Shift+Enter` from `Enter`), with the file, its lines and their code. A Claude Code session started in the same repository picks the comments up and answers them, and giff tells when an answer arrives.

A line with comments has a mark on its line number, yellow while they wait for an answer and green once answered. So does the file in the file list: yellow while any of its comments waits, green once they are all answered. `i` on it opens the exchange under it, the first question and the latest messages, and `i` again a reply box under that: `Enter` sends the reply, Claude Code answers it with the whole exchange in mind, and the answer shows up there as it arrives (`Esc` closes the reply box, keeping what was written for the next time, and `Esc` again the exchange; so does the cursor leaving the line). A comment just written stays open the same way. `I` there opens the chat on it, with the whole exchange (`Tab` moves to the chat to scroll it, `Esc` closes it). `D` on the line deletes the comment. Elsewhere, `I` lists all the comments (`Enter` shows a comment's lines, `i` opens its chat, `D` deletes it).

Install the `giff` skill for Claude Code once:

```console
$ giff comment install-skill
```

Then run `/giff` in Claude Code, in the repository you review with giff. It waits for comments, answers each one (making the change when the comment asks for one) and writes the answer back.

The comments are kept in `~/.giff/comments`, one file per repository (and per worktree): a Claude Code session only ever sees the comments of the repository it works in. `giff comment` reads and writes them from the command line:

```console
$ giff comment list [--all]       # the comments not answered yet (--all: and the answered ones)
$ giff comment next [--wait 10]   # pick up the next comment, as JSON, waiting 10 minutes for one
$ giff comment next --forever     # the same, waiting until there is one (what the skill runs)
$ giff comment answer <id>        # answer a comment, the text read from stdin
$ giff comment reply <id>         # reply to the answer, the text read from stdin
$ giff comment rm <id>            # delete a comment
$ giff comment clear [--all]      # delete the answered comments (--all: every comment)
```

## License

MIT
