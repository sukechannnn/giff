package git

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// PullRequest is a pull request, as the GitHub CLI lists it
type PullRequest struct {
	Number  int    `json:"number"`
	Title   string `json:"title"`
	Head    string `json:"headRefName"`
	Base    string `json:"baseRefName"`
	IsDraft bool   `json:"isDraft"`
	// State is OPEN, MERGED or CLOSED, "" from a GitHub CLI that does not
	// tell, which lists the open ones only
	State string `json:"state"`
	// ReviewDecision is APPROVED, CHANGES_REQUESTED, REVIEW_REQUIRED or ""
	ReviewDecision string `json:"reviewDecision"`
	// Author is who opened the pull request
	Author struct {
		Login string `json:"login"`
	} `json:"author"`
	// Mine is whether that is the user of the GitHub CLI
	Mine bool `json:"-"`
	// Closes is the issues the pull request says it closes
	Closes []struct {
		Number int `json:"number"`
	} `json:"closingIssuesReferences"`
}

// Branch is a branch that can be switched to: a local branch, or the head
// branch of an open pull request
type Branch struct {
	Name  string
	Local bool         // there is a local branch of the name
	PR    *PullRequest // the open pull request of the branch, if any
	// BaseDepth is how far up the chain of pull request bases from the
	// current branch the branch is: 1 for the base of the current branch's
	// pull request, 2 for the base of that one's, and so on; 0 off the chain.
	// The chain stops at the default branch.
	BaseDepth int
	// Issue is the number of the issue the branch works on, 0 when neither
	// its name nor its pull request tells: several branches are often cut
	// for one issue
	Issue int
	// SameIssue is whether that is the issue of the current branch too
	SameIssue bool
	// Current is whether the branch is the one checked out, listed to show
	// where it stands among the others
	Current bool
}

var branchIssue = regexp.MustCompile(`(?:^|/)#?(\d{2,})(?:[-_/]|$)`)

// BranchIssue returns the number of the issue a branch is named after, as
// in fix/1234-short-name or feature/1234, or 0
func BranchIssue(name string) int {
	m := branchIssue.FindStringSubmatch(name)
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

// Branches lists the branches to switch to, and the current one among them,
// which it returns as well. The branches of the issue the current one works
// on come first, then the bases of the current branch's pull request,
// followed by the default branch. The others follow in four groups: the
// branches of the user's own pull requests, the user's branches without one,
// the branches of the pull requests of others, and the branches of others
// without one. Those with a pull request are in the order the pull requests
// were opened, those without have the one created last first.
//
// Without the GitHub CLI, or outside GitHub, only the local branches are
// listed.
func Branches(repoRoot string) (branches []Branch, current string, err error) {
	local, err := ReadLocalBranches(repoRoot)
	if err != nil {
		return nil, "", err
	}
	return local.With(local.PullRequests(repoRoot)), local.Current, nil
}

// LocalBranches is what Git alone tells of the branches, at once: the
// pull requests are asked of GitHub, which takes seconds
type LocalBranches struct {
	Names   []string // the one with the latest commit first
	Current string   // "" on a detached HEAD
	Default string   // origin's default branch, "" when it is not known
	// Created is when each branch was created, in seconds: the oldest entry
	// of its reflog, or its last commit when the reflog tells nothing
	Created map[string]int64
	// Mine is the branches the user made, as far as Git tells: those
	// created here other than from the remote branch of the name, and those
	// whose last commit is the user's
	Mine map[string]bool
}

// ReadLocalBranches reads the local branches of the repository
func ReadLocalBranches(repoRoot string) (LocalBranches, error) {
	names, current, err := localBranches(repoRoot)
	if err != nil {
		return LocalBranches{}, err
	}
	local := LocalBranches{Names: names, Current: current, Default: defaultBranch(repoRoot)}
	local.Created, local.Mine = branchOrigins(repoRoot)
	return local, nil
}

// branchOrigins tells of each local branch when it was created and whether
// the user made it, as LocalBranches has them
func branchOrigins(repoRoot string) (created map[string]int64, mine map[string]bool) {
	created, mine = map[string]int64{}, map[string]bool{}
	git := func(args ...string) string {
		cmd := exec.Command("git", args...)
		cmd.Dir = repoRoot
		output, _ := cmd.Output()
		return strings.TrimRight(string(output), "\n")
	}
	email := "<" + git("config", "user.email") + ">"
	for _, line := range strings.Split(git("for-each-ref", "--format=%(refname:short)%09%(committerdate:unix)%09%(authoremail)", "refs/heads"), "\n") {
		fields := strings.Split(line, "\t")
		if len(fields) != 3 {
			continue
		}
		created[fields[0]], _ = strconv.ParseInt(fields[1], 10, 64)
		mine[fields[0]] = email != "<>" && strings.EqualFold(fields[2], email)
	}
	// The reflogs, the newest entry of each first: the last one of a branch
	// is the oldest, of when it was created unless that has expired
	selector := regexp.MustCompile(`^(.+)@\{(\d+)\}$`)
	for _, line := range strings.Split(git("log", "-g", "--branches", "--date=unix", "--format=%gd%x09%gs"), "\n") {
		entry, subject, _ := strings.Cut(line, "\t")
		m := selector.FindStringSubmatch(entry)
		if m == nil {
			continue
		}
		name := m[1]
		if _, local := mine[name]; !local {
			continue
		}
		if at, err := strconv.ParseInt(m[2], 10, 64); err == nil {
			created[name] = at
		}
		// A branch checked out from the remote one of its name is as likely
		// someone else's
		if from, ok := strings.CutPrefix(subject, "branch: Created from "); ok && from != name && !strings.HasSuffix(from, "/"+name) {
			mine[name] = true
		}
	}
	return created, mine
}

// withoutDefault returns the local branches but the default one, which is
// the head of no pull request
func (l LocalBranches) withoutDefault() []string {
	var names []string
	for _, name := range l.Names {
		if name != l.Default {
			names = append(names, name)
		}
	}
	return names
}

// PullRequests returns the pull requests to list the branches with: the
// latest of the repository, and those of the local branches
func (l LocalBranches) PullRequests(repoRoot string) []PullRequest {
	return PullRequests(repoRoot, l.withoutDefault()...)
}

// With lists the branches to switch to with what the pull requests prs
// tell of them, in the order Branches describes
func (l LocalBranches) With(prs []PullRequest) []Branch {
	return orderBranches(l, prs)
}

// PullRequests returns the latest pull requests of the repository, as
// Branches lists them, and those of the branches named: the pull request of
// an old branch is not among the latest of a busy repository
func PullRequests(repoRoot string, branches ...string) []PullRequest {
	const perQuery = 50
	var asked []chan []PullRequest
	for start := 0; start < len(branches); start += perQuery {
		end := min(start+perQuery, len(branches))
		found := make(chan []PullRequest, 1)
		asked = append(asked, found)
		go func(names []string) { found <- pullRequestsOf(repoRoot, names) }(branches[start:end])
	}
	viewer := make(chan string, 1)
	go func() { viewer <- viewerLogin(repoRoot) }()
	prs := openPullRequests(repoRoot)
	defer func() {
		login := <-viewer
		for i := range prs {
			prs[i].Mine = login != "" && prs[i].Author.Login == login
		}
	}()
	listed := map[int]bool{}
	for _, pr := range prs {
		listed[pr.Number] = true
	}
	for _, found := range asked {
		for _, pr := range <-found {
			if !listed[pr.Number] {
				listed[pr.Number] = true
				prs = append(prs, pr)
			}
		}
	}
	return prs
}

var viewer struct {
	sync.Mutex
	login string
}

// viewerLogin returns the GitHub login of the user of the GitHub CLI, asked
// once, or "" when the GitHub CLI is missing or fails
func viewerLogin(repoRoot string) string {
	viewer.Lock()
	defer viewer.Unlock()
	if viewer.login == "" {
		cmd := exec.Command("gh", "api", "user", "--jq", ".login")
		cmd.Dir = repoRoot
		if output, err := cmd.Output(); err == nil {
			viewer.login = strings.TrimSpace(string(output))
		}
	}
	return viewer.login
}

// pullRequestsQuery is the GraphQL query for the latest pull requests of
// each of the branches named, the newest first
func pullRequestsQuery(branches []string) string {
	var query strings.Builder
	query.WriteString("query($owner: String!, $repo: String!) { repository(owner: $owner, name: $repo) {")
	for i, name := range branches {
		quoted, _ := json.Marshal(name)
		fmt.Fprintf(&query, " b%d: pullRequests(headRefName: %s, first: 5, orderBy: {field: CREATED_AT, direction: DESC})"+
			" { nodes { number title headRefName baseRefName isDraft state author { login } } }", i, quoted)
	}
	query.WriteString(" } }")
	return query.String()
}

// parsePullRequestsOf reads the answer to pullRequestsQuery for count
// branches, in the order they were named
func parsePullRequestsOf(output []byte, count int) []PullRequest {
	var answer struct {
		Data struct {
			Repository map[string]struct {
				Nodes []PullRequest `json:"nodes"`
			} `json:"repository"`
		} `json:"data"`
	}
	if json.Unmarshal(output, &answer) != nil {
		return nil
	}
	var prs []PullRequest
	for i := 0; i < count; i++ {
		prs = append(prs, answer.Data.Repository[fmt.Sprintf("b%d", i)].Nodes...)
	}
	return prs
}

// pullRequestsOf asks GitHub for the pull requests of the branches named,
// merged and closed included, in one query. It returns nothing when the
// GitHub CLI is missing or fails.
func pullRequestsOf(repoRoot string, branches []string) []PullRequest {
	if len(branches) == 0 {
		return nil
	}
	cmd := exec.Command("gh", "api", "graphql", "-F", "owner={owner}", "-F", "repo={repo}", "-f", "query="+pullRequestsQuery(branches))
	cmd.Dir = repoRoot
	output, err := cmd.Output()
	if err != nil {
		return nil
	}
	return parsePullRequestsOf(output, len(branches))
}

// orderBranches merges the local branches, newest first, with the head
// branches of the open pull requests, also newest first, in the order
// Branches describes
func orderBranches(l LocalBranches, prs []PullRequest) []Branch {
	locals, current, defaultName := l.Names, l.Current, l.Default
	prByHead := map[string]*PullRequest{}
	for i := range prs {
		// Pull requests from forks can share a head name, and a branch can
		// have had several: an open one wins, then the newest
		if old, ok := prByHead[prs[i].Head]; !ok || (!old.IsOpen() && prs[i].IsOpen()) {
			prByHead[prs[i].Head] = &prs[i]
		}
	}
	isLocal := map[string]bool{}
	for _, name := range locals {
		isLocal[name] = true
	}

	// The issue of a branch: the one it is named after, or the one its pull
	// request closes
	issueOf := func(name string) int {
		if n := BranchIssue(name); n > 0 {
			return n
		}
		if pr := prByHead[name]; pr != nil && len(pr.Closes) > 0 {
			return pr.Closes[0].Number
		}
		return 0
	}
	currentIssue := issueOf(current)
	// A branch that is gone but for its merged or closed pull request is
	// not one to switch to
	var openHeads []string
	for _, pr := range prs {
		if pr.IsOpen() {
			openHeads = append(openHeads, pr.Head)
		}
	}
	names := append(append([]string{}, locals...), openHeads...)

	var ordered []Branch
	listed := map[string]bool{}
	add := func(name string, depth int) {
		if name == "" || listed[name] {
			return
		}
		listed[name] = true
		issue := issueOf(name)
		ordered = append(ordered, Branch{Name: name, Local: isLocal[name], PR: prByHead[name], BaseDepth: depth,
			Issue: issue, SameIssue: issue > 0 && issue == currentIssue, Current: name == current})
	}
	// ofIssue returns the branches of an issue: those with a pull request
	// first, in the order the pull requests were opened, then the others,
	// the newest first
	ofIssue := func(issue int) []string {
		var with, without []string
		for _, name := range names {
			if issueOf(name) != issue {
				continue
			}
			if prByHead[name] != nil {
				with = append(with, name)
			} else {
				without = append(without, name)
			}
		}
		sort.SliceStable(with, func(i, j int) bool { return prByHead[with[i]].Number < prByHead[with[j]].Number })
		return append(with, without...)
	}

	// The chain of bases, worked out before any is listed
	type base struct {
		name  string
		depth int
	}
	var bases []base
	seen := map[string]bool{current: true}
	for pr := prByHead[current]; pr != nil && pr.Base != defaultName && !seen[pr.Base]; pr = prByHead[pr.Base] {
		seen[pr.Base] = true
		bases = append(bases, base{pr.Base, len(bases) + 1})
	}
	depthOf := map[string]int{}
	for _, b := range bases {
		depthOf[b.name] = b.depth
	}
	// The current branch among those of its issue, or first on its own
	if currentIssue > 0 {
		for _, name := range ofIssue(currentIssue) {
			add(name, depthOf[name])
		}
	}
	add(current, 0)

	for _, b := range bases {
		add(b.name, b.depth)
	}
	if isLocal[defaultName] || prByHead[defaultName] != nil {
		add(defaultName, 0)
	}

	// The others: one's own before those of others, and of each those with
	// a pull request first
	var rest []string
	for _, name := range names {
		if name != "" && !listed[name] {
			rest = append(rest, name)
		}
	}
	group := func(name string) int {
		switch pr := prByHead[name]; {
		case pr != nil && pr.Mine:
			return 0
		case pr == nil && l.Mine[name]:
			return 1
		case pr != nil:
			return 2
		}
		return 3
	}
	sort.SliceStable(rest, func(i, j int) bool {
		a, b := rest[i], rest[j]
		if group(a) != group(b) {
			return group(a) < group(b)
		}
		if prByHead[a] != nil {
			// The numbers follow the order the pull requests were opened
			return prByHead[a].Number < prByHead[b].Number
		}
		return l.Created[a] > l.Created[b]
	})
	for _, name := range rest {
		add(name, 0)
	}
	return ordered
}

// CurrentBranch returns the name of the branch checked out, or on a
// detached HEAD its abbreviated commit, or "" outside a repository
func CurrentBranch(repoRoot string) string {
	cmd := exec.Command("git", "symbolic-ref", "--quiet", "--short", "HEAD")
	cmd.Dir = repoRoot
	if output, err := cmd.Output(); err == nil {
		return strings.TrimSpace(string(output))
	}
	cmd = exec.Command("git", "rev-parse", "--short", "HEAD")
	cmd.Dir = repoRoot
	if output, err := cmd.Output(); err == nil {
		return "detached at " + strings.TrimSpace(string(output))
	}
	return ""
}

// localBranches returns the local branches, the one with the latest commit
// first, and the current branch ("" on a detached HEAD)
func localBranches(repoRoot string) ([]string, string, error) {
	cmd := exec.Command("git", "for-each-ref", "--sort=-committerdate", "--format=%(HEAD)%(refname:short)", "refs/heads")
	cmd.Dir = repoRoot
	output, err := cmd.Output()
	if err != nil {
		return nil, "", fmt.Errorf("failed to list the branches: %w", err)
	}
	var names []string
	current := ""
	for _, line := range strings.Split(strings.TrimRight(string(output), "\n"), "\n") {
		if len(line) < 2 {
			continue
		}
		name := line[1:]
		if line[0] == '*' {
			current = name
		}
		names = append(names, name)
	}
	return names, current, nil
}

// defaultBranch returns the name of origin's default branch, or "" when it
// is not known
func defaultBranch(repoRoot string) string {
	cmd := exec.Command("git", "symbolic-ref", "--quiet", "--short", "refs/remotes/origin/HEAD")
	cmd.Dir = repoRoot
	output, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(strings.TrimSpace(string(output)), "origin/")
}

// IsOpen reports whether the pull request is open
func (pr PullRequest) IsOpen() bool {
	return pr.State == "" || pr.State == "OPEN"
}

// openPullRequests returns the pull requests of the repository, the newest
// first: the latest ones, merged and closed included, to tell what became of
// a local branch. It returns nothing when the GitHub CLI is missing or fails.
func openPullRequests(repoRoot string) []PullRequest {
	list := func(state, limit, fields string, more ...string) ([]byte, error) {
		cmd := exec.Command("gh", append([]string{"pr", "list", "--state", state, "--limit", limit, "--json", fields}, more...)...)
		cmd.Dir = repoRoot
		return cmd.Output()
	}
	const fields = "number,title,headRefName,baseRefName,isDraft,author"
	// How the reviews stand is slow to ask of every pull request, and is
	// asked of one's own open ones only, meanwhile. The issues a pull
	// request closes are slower still, and left out.
	reviews := make(chan map[int]string, 1)
	go func() {
		decisions := map[int]string{}
		if output, err := list("open", "100", "number,reviewDecision", "--author", "@me"); err == nil {
			var mine []PullRequest
			if json.Unmarshal(output, &mine) == nil {
				for _, pr := range mine {
					decisions[pr.Number] = pr.ReviewDecision
				}
			}
		}
		reviews <- decisions
	}()
	output, err := list("all", "300", fields+",state")
	if err != nil {
		// A GitHub CLI too old to tell the state
		output, err = list("open", "200", fields)
	}
	decisions := <-reviews
	if err != nil {
		return nil
	}
	var prs []PullRequest
	if json.Unmarshal(output, &prs) != nil {
		return nil
	}
	for i := range prs {
		prs[i].ReviewDecision = decisions[prs[i].Number]
	}
	return prs
}

// SwitchBranch switches to b. The branch of an open pull request is checked out
// with the GitHub CLI, which fetches it and brings the local branch up to
// date, so what is shown is what the pull request has; any other branch is
// switched to with git switch. On failure the error carries what the command
// printed. A DivergedError tells that the branch is switched to all the same.
func SwitchBranch(repoRoot string, b Branch) error {
	var cmd *exec.Cmd
	if b.PR != nil && b.PR.IsOpen() {
		cmd = exec.Command("gh", "pr", "checkout", fmt.Sprint(b.PR.Number))
	} else {
		cmd = exec.Command("git", "switch", b.Name)
	}
	cmd.Dir = repoRoot
	if output, err := cmd.CombinedOutput(); err != nil {
		if m := usedByWorktree.FindStringSubmatch(string(output)); m != nil {
			return &WorktreeInUseError{Branch: b.Name, Path: m[1], Short: shortWorktreePath(repoRoot, m[1])}
		}
		// gh checks the branch out before it fast-forwards it
		if strings.Contains(string(output), "Not possible to fast-forward") && CurrentBranch(repoRoot) == b.Name {
			return &DivergedError{Branch: b.Name}
		}
		if msg := failureDetail(string(output)); msg != "" {
			return fmt.Errorf("%s", msg)
		}
		return err
	}
	return nil
}

// DivergedError tells that a branch is switched to but not brought up to
// date: it and its pull request each have commits the other has not, as
// after a force push, and which to keep is not for giff to say
type DivergedError struct {
	Branch string
}

func (e *DivergedError) Error() string {
	return e.Branch + " has diverged from its pull request"
}

// WorktreeInUseError is why a branch cannot be switched to: another
// worktree has it checked out
type WorktreeInUseError struct {
	Branch string
	Path   string // the worktree
	Short  string // the worktree, as told from the main one
}

func (e *WorktreeInUseError) Error() string {
	return "in use by the worktree " + e.Short
}

// Git says "is already used by worktree at", and before 2.42 "is already
// checked out at"
var usedByWorktree = regexp.MustCompile(`is already (?:used by worktree|checked out) at '([^']+)'`)

// shortWorktreePath tells the worktree at path from the main one of the
// repository: its path inside it, such as .wt/fix/x, the name of the main
// one for that one, or else its last two directories
func shortWorktreePath(repoRoot, path string) string {
	cmd := exec.Command("git", "rev-parse", "--path-format=absolute", "--git-common-dir")
	cmd.Dir = repoRoot
	if output, err := cmd.Output(); err == nil {
		main := filepath.Dir(strings.TrimSpace(string(output)))
		if resolved, err := filepath.EvalSymlinks(path); err == nil {
			path = resolved
		}
		if resolved, err := filepath.EvalSymlinks(main); err == nil {
			main = resolved
		}
		if path == main {
			return filepath.Base(main) + " (the main one)"
		}
		if rel, err := filepath.Rel(main, path); err == nil && !strings.HasPrefix(rel, "..") {
			return rel
		}
	}
	return filepath.Join(filepath.Base(filepath.Dir(path)), filepath.Base(path))
}

// failureDetail is failureReason with what the line announces, when it ends
// with a colon: the files a checkout would overwrite, and what to do about
// them. It has several lines then.
func failureDetail(output string) string {
	lines := strings.Split(strings.ReplaceAll(output, "\t", "    "), "\n")
	for i, line := range lines {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "error:") && !strings.HasPrefix(line, "fatal:") {
			continue
		}
		if !strings.HasSuffix(line, ":") {
			return line
		}
		detail := []string{line}
		for _, next := range lines[i+1:] {
			next = strings.TrimRight(next, " \r")
			if strings.TrimSpace(next) == "" || strings.TrimSpace(next) == "Aborting" {
				continue
			}
			detail = append(detail, next)
		}
		return strings.Join(detail, "\n")
	}
	return failureReason(output)
}

// failureReason picks the line saying why git or gh failed: the first
// "error:" or "fatal:" line, or else the last line that is not blank
func failureReason(output string) string {
	reason := ""
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "error:") || strings.HasPrefix(line, "fatal:") {
			return line
		}
		if line != "" {
			reason = line
		}
	}
	return reason
}
