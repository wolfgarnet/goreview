package github

import (
	"bytes"
	"fmt"
	"os/exec"
	"path"
	"strings"
)

// HeadRef and BaseRef are where a pull request's commits are fetched to.
// Refs of goreview's own leave the reviewer's branches alone and keep the
// commits from being collected.
func HeadRef(number int) string { return fmt.Sprintf("refs/goreview/pr/%d/head", number) }

// BaseRef holds the tip of the pull request's base branch.
func BaseRef(number int) string { return fmt.Sprintf("refs/goreview/pr/%d/base", number) }

// Opened is a pull request fetched and ready to review.
type Opened struct {
	Pull Pull
	// Head is the commit fetched for the pull request's head, Base the one
	// the diff compares it with (from their merge base).
	Head string
	Base string
}

// Arguments are the git diff arguments for the pull request: GitHub's own
// comparison, from the merge base of base and head.
func (opened Opened) Arguments() []string {
	return []string{opened.Base + "..." + HeadRef(opened.Pull.Number)}
}

// Open reads a pull request and fetches it. A push landing between reading
// and fetching is caught by comparing heads, and read once more.
func Open(client Client, argument string) (Opened, error) {
	pull, err := client.View(argument)
	if err != nil {
		return Opened{}, err
	}
	opened, err := fetch(client.Directory, pull)
	if err != nil || opened.Head == pull.HeadRefOid {
		return opened, err
	}
	pull, err = client.View(fmt.Sprint(pull.Number))
	if err != nil {
		return Opened{}, err
	}
	return fetch(client.Directory, pull)
}

func fetch(directory string, pull Pull) (Opened, error) {
	repository, err := pull.Repository()
	if err != nil {
		return Opened{}, err
	}
	remote, err := FindRemote(directory, repository)
	if err != nil {
		return Opened{}, err
	}
	number := pull.Number
	// GitHub serves refs/pull/<n>/head from the base repository, forks too.
	_, err = git(directory, "fetch", "--quiet", "--no-tags", remote,
		fmt.Sprintf("+refs/pull/%d/head:%s", number, HeadRef(number)),
		fmt.Sprintf("+refs/heads/%s:%s", pull.BaseRefName, BaseRef(number)))
	if err != nil {
		return Opened{}, fmt.Errorf("fetching pull request #%d from %s: %w", number, remote, err)
	}
	head, err := git(directory, "rev-parse", "--verify", HeadRef(number))
	if err != nil {
		return Opened{}, err
	}
	base, err := git(directory, "rev-parse", "--verify", BaseRef(number))
	if err != nil {
		return Opened{}, err
	}
	// A merged pull request is already in its base branch, so base...head
	// would be empty. The merge commit's first parent is the base as it was
	// when merged, for merge, squash and rebase merges alike.
	if pull.State == "MERGED" && pull.MergeCommit != nil && pull.MergeCommit.Oid != "" {
		if before, err := git(directory, "rev-parse", "--verify", "--quiet", pull.MergeCommit.Oid+"^1^{commit}"); err == nil {
			base = before
		}
	}
	return Opened{Pull: pull, Head: head, Base: base}, nil
}

// FindRemote names the git remote that points at a repository. A remote
// matches by owner and name; when several do, the one on the same host wins.
// Hosts are not required to match, since SSH host aliases rename them.
func FindRemote(directory string, repository Repository) (string, error) {
	output, err := git(directory, "remote")
	if err != nil {
		return "", err
	}
	var matches, sameHost []string
	for _, remote := range strings.Fields(output) {
		address, err := git(directory, "remote", "get-url", remote)
		if err != nil {
			continue
		}
		host, owner, name := parseRemote(address)
		if !strings.EqualFold(owner, repository.Owner) || !strings.EqualFold(name, repository.Name) {
			continue
		}
		matches = append(matches, remote)
		if strings.EqualFold(host, repository.Host) {
			sameHost = append(sameHost, remote)
		}
	}
	switch {
	case len(sameHost) > 0:
		return sameHost[0], nil
	case len(matches) > 0:
		return matches[0], nil
	}
	return "", fmt.Errorf("no git remote points at %s/%s/%s: add one with git remote add", repository.Host, repository.Owner, repository.Name)
}

// parseRemote reads host, owner and name from a remote URL: https://host/o/n,
// ssh://user@host:port/o/n, user@host:o/n, or a local path ending in o/n.
// A trailing .git is dropped.
func parseRemote(address string) (host string, owner string, name string) {
	rest := address
	if scheme, after, ok := strings.Cut(rest, "://"); ok && !strings.ContainsAny(scheme, "/:") {
		rest = after
		if scheme == "file" {
			host, rest = "", "/"+strings.TrimPrefix(rest, "/")
		} else {
			host, rest, _ = strings.Cut(rest, "/")
		}
	} else if colon := strings.Index(rest, ":"); colon > 0 && !strings.Contains(rest[:colon], "/") {
		host, rest = rest[:colon], rest[colon+1:]
	}
	if at := strings.LastIndex(host, "@"); at >= 0 {
		host = host[at+1:]
	}
	if colon := strings.Index(host, ":"); colon >= 0 {
		host = host[:colon]
	}
	rest = strings.TrimSuffix(strings.TrimRight(rest, "/"), ".git")
	name = path.Base(rest)
	owner = path.Base(path.Dir(rest))
	if owner == "." || owner == "/" {
		owner = ""
	}
	return host, owner, name
}

// DefaultBranch is the remote branch to compare a branch with when it has no
// pull request: the default branch of origin, else master.
func DefaultBranch(directory string) string {
	branch, err := git(directory, "rev-parse", "--abbrev-ref", "origin/HEAD")
	if err != nil || branch == "" || branch == "origin/HEAD" {
		return "master"
	}
	return branch
}

// AtHead says whether the repository's checkout is at a commit.
func AtHead(directory string, commit string) bool {
	head, err := git(directory, "rev-parse", "--verify", "HEAD")
	return err == nil && head == commit
}

// git runs git and gives its output trimmed; a failure carries what git
// printed.
func git(directory string, arguments ...string) (string, error) {
	command := exec.Command("git", arguments...)
	command.Dir = directory
	var stderr bytes.Buffer
	command.Stderr = &stderr
	output, err := command.Output()
	if err != nil {
		message := strings.TrimSpace(stderr.String())
		if message == "" {
			return "", fmt.Errorf("git %s: %w", arguments[0], err)
		}
		return "", fmt.Errorf("git %s: %s: %w", arguments[0], message, err)
	}
	return strings.TrimSpace(string(output)), nil
}
