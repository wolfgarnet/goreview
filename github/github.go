// Package github reads a pull request through the gh command and fetches
// its commits into refs of goreview's own, so it can be reviewed like any
// local range. It writes to GitHub only when the reviewer asks: a review
// with its comments, a reply, a thread resolved or unresolved, and a file
// marked viewed (write.go).
package github

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os/exec"
	"strings"
)

// ErrNoGH says the gh command is not installed.
var ErrNoGH = errors.New("the gh command is not installed (https://cli.github.com), or not on PATH")

// ErrNoPull says gh found no pull request, as for a branch that has none.
var ErrNoPull = errors.New("no pull request")

// commandError is a failed gh call: what gh printed, which says what went
// wrong and what to do, without the exit status, which says nothing more.
type commandError struct {
	message string
	err     error
}

func (failure *commandError) Error() string { return failure.message }
func (failure *commandError) Unwrap() error { return failure.err }

// fields are what gh pr view is asked for. Older gh lacks some fields
// (baseRefOid), so only those every version has are asked for.
const fields = "id,number,title,url,author,body,state,isDraft,baseRefName,headRefName," +
	"headRefOid,isCrossRepository,headRepositoryOwner,mergeCommit"

// Pull is a pull request as gh reports it.
type Pull struct {
	// ID is the pull request's GraphQL node id, for writing to it.
	ID     string `json:"id"`
	Number int    `json:"number"`
	Title  string `json:"title"`
	URL    string `json:"url"`
	Body   string `json:"body"`
	// State is OPEN, CLOSED or MERGED.
	State   string `json:"state"`
	IsDraft bool   `json:"isDraft"`
	Author  struct {
		Login string `json:"login"`
	} `json:"author"`
	BaseRefName         string `json:"baseRefName"`
	HeadRefName         string `json:"headRefName"`
	HeadRefOid          string `json:"headRefOid"`
	IsCrossRepository   bool   `json:"isCrossRepository"`
	HeadRepositoryOwner struct {
		Login string `json:"login"`
	} `json:"headRepositoryOwner"`
	MergeCommit *struct {
		Oid string `json:"oid"`
	} `json:"mergeCommit"`
}

// Repository is where a pull request lives.
type Repository struct {
	Host  string
	Owner string
	Name  string
}

// Repository is read from the pull request's URL,
// https://host/owner/name/pull/number.
func (pull Pull) Repository() (Repository, error) {
	parsed, err := url.Parse(pull.URL)
	if err != nil {
		return Repository{}, fmt.Errorf("pull request URL: %w", err)
	}
	segments := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(segments) < 4 || segments[2] != "pull" {
		return Repository{}, fmt.Errorf("pull request URL %q: not host/owner/name/pull/number", pull.URL)
	}
	return Repository{Host: parsed.Host, Owner: segments[0], Name: segments[1]}, nil
}

// StateLabel is the state as the header shows it.
func (pull Pull) StateLabel() string {
	switch {
	case pull.State == "MERGED":
		return "merged"
	case pull.State == "CLOSED":
		return "closed"
	case pull.IsDraft:
		return "draft"
	default:
		return "open"
	}
}

// Name is the pull request's name as the window and the export show it.
func (pull Pull) Name() string {
	return fmt.Sprintf("#%d %s", pull.Number, pull.Title)
}

// Header is the line above the code: number, title, author, branches, state.
func (pull Pull) Header() string {
	head := pull.HeadRefName
	if pull.IsCrossRepository && pull.HeadRepositoryOwner.Login != "" {
		head = pull.HeadRepositoryOwner.Login + ":" + head
	}
	return fmt.Sprintf("%s · %s · %s ← %s · %s", pull.Name(), pull.Author.Login, pull.BaseRefName, head, pull.StateLabel())
}

// Client runs gh in a repository.
type Client struct {
	// Program is the gh command; empty means "gh" from PATH.
	Program   string
	Directory string
}

// View reads a pull request: a number, a URL or a branch, or "" for the
// current branch's.
func (client Client) View(argument string) (Pull, error) {
	arguments := []string{"pr", "view"}
	if argument != "" {
		arguments = append(arguments, argument)
	}
	output, err := client.run(append(arguments, "--json", fields)...)
	if err != nil {
		return Pull{}, err
	}
	var pull Pull
	if err := json.Unmarshal(output, &pull); err != nil {
		return Pull{}, fmt.Errorf("reading gh pr view: %w", err)
	}
	return pull, nil
}

// State reads only a pull request's state, for pruning.
func (client Client) State(number int) (string, error) {
	output, err := client.run("pr", "view", fmt.Sprint(number), "--json", "state")
	if err != nil {
		return "", err
	}
	var result struct {
		State string `json:"state"`
	}
	if err := json.Unmarshal(output, &result); err != nil {
		return "", fmt.Errorf("reading gh pr view: %w", err)
	}
	return result.State, nil
}

// run runs gh and gives its output; a failure carries what gh printed, which
// says what to do (no pull request for the branch, gh auth login, ...).
func (client Client) run(arguments ...string) ([]byte, error) {
	return client.runInput(nil, arguments...)
}

// BlobURL links to lines first to last of a file at a commit, in the pull
// request's repository: GitHub shows such a link as a snippet of code.
func (pull Pull) BlobURL(commit string, path string, first int, last int) string {
	repository := pull.URL
	if cut := strings.LastIndex(repository, "/pull/"); cut >= 0 {
		repository = repository[:cut]
	}
	var segments []string
	for _, segment := range strings.Split(path, "/") {
		segments = append(segments, url.PathEscape(segment))
	}
	anchor := fmt.Sprintf("#L%d", first)
	if last != first {
		anchor = fmt.Sprintf("#L%d-L%d", first, last)
	}
	return repository + "/blob/" + commit + "/" + strings.Join(segments, "/") + anchor
}

// runInput is run with input on gh's standard input, for a request body.
func (client Client) runInput(input []byte, arguments ...string) ([]byte, error) {
	program := client.Program
	if program == "" {
		program = "gh"
	}
	command := exec.Command(program, arguments...)
	command.Dir = client.Directory
	if input != nil {
		command.Stdin = bytes.NewReader(input)
	}
	var stderr bytes.Buffer
	command.Stderr = &stderr
	output, err := command.Output()
	if errors.Is(err, exec.ErrNotFound) || errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNoGH
	}
	if err != nil {
		message := strings.TrimSpace(stderr.String())
		switch {
		case strings.HasPrefix(message, "no pull requests found"):
			return nil, &commandError{message: message, err: ErrNoPull}
		case message == "":
			return nil, fmt.Errorf("%s: %w", commandName(arguments), err)
		}
		return nil, &commandError{message: commandName(arguments) + ": " + message, err: err}
	}
	return output, nil
}

// commandName names a gh call by its command and subcommand, "gh pr view",
// "gh api graphql", leaving flags out.
func commandName(arguments []string) string {
	words := []string{"gh"}
	for index := 0; index < len(arguments) && len(words) < 3; index++ {
		argument := arguments[index]
		switch {
		case argument == "--method" || argument == "-X" || argument == "--input" || argument == "--json":
			index++ // its value
		case !strings.HasPrefix(argument, "-"):
			words = append(words, argument)
		}
	}
	return strings.Join(words, " ")
}
