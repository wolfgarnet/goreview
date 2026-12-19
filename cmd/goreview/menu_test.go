package main

import (
	"context"
	"image/color"
	"os"
	"path/filepath"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/codeview"
	"github.com/wolfgarnet/goreview/config"
	"github.com/wolfgarnet/goreview/diff"
	"github.com/wolfgarnet/goreview/github"
	"github.com/wolfgarnet/goreview/navigate"
	"github.com/wolfgarnet/goreview/review"
)

func labels(items []codeview.MenuItem) []string {
	var result []string
	for _, item := range items {
		if item.Separator {
			result = append(result, "—")
			continue
		}
		result = append(result, item.Label)
	}
	return result
}

func TestContextMenu(t *testing.T) {
	application := askApp(t, echoAgent)
	application.quick = []config.Quick{{Label: "Risks", Question: "What could break?"}}
	file := application.view.Review().Files[0]

	onChange := application.contextMenu(codeview.Target{File: file, Line: 1, Change: 0})
	assert.Equal(t, []string{
		"Explain this change", "Ask about this change…",
		"Explain var x", "Ask about var x…",
		"Risks",
		"—", "Mark reviewed", "Write note", "Copy as Markdown",
	}, labels(onChange))

	onPackage := application.contextMenu(codeview.Target{File: file, Line: 0, Change: -1})
	assert.Empty(t, onPackage, "the package clause is in no unit and no change")
}

func TestQuickQuestionsAskTheMostSpecific(t *testing.T) {
	application := askApp(t, echoAgent)
	application.quick = []config.Quick{{Label: "Risks", Question: "What could break?"}}
	file := application.view.Review().Files[0]

	items := application.contextMenu(codeview.Target{File: file, Line: 1, Change: 0})
	risks := items[4]
	require.Equal(t, "Risks", risks.Label)
	risks.Action()
	waitForAnswer(t, application)
	assert.Contains(t, application.asker.target.key, "change:", "on a change, quick questions are about the change")

	unit, ok := application.unitTarget(codeview.Target{File: file, Line: 1, Change: -1})
	require.True(t, ok)
	assert.Equal(t, "var x", unit.name)
	assert.Equal(t, -1, unit.change)
	assert.Contains(t, unit.context.Subject, "var x in a.go, lines 2–2")
}

func TestExplainAUnit(t *testing.T) {
	application := askApp(t, echoAgent)
	application.explain = config.Default().AI.Explain
	file := application.view.Review().Files[0]

	items := application.contextMenu(codeview.Target{File: file, Line: 1, Change: -1})
	require.Equal(t, []string{"Explain var x", "Ask about var x…"}, labels(items))
	items[0].Action()
	waitForAnswer(t, application)

	require.Len(t, application.asker.turns, 1)
	prompt := application.asker.turns[0].Answer // the echo agent answers with its prompt
	assert.Contains(t, prompt, "The question is about var x in a.go")
	assert.Contains(t, prompt, application.explain.Unit)

	application.saveAnswerAsNote()
	assert.Empty(t, file.Notes[0], "an answer about a unit is not saved as a change's note")
}

// moduleApp is an app reviewing main.go of a small module, whose changed
// line calls helper, declared in helper.go, with the Go index built.
func moduleApp(t *testing.T) *app {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"go.mod":    "module example.com/m\n\ngo 1.22\n",
		"helper.go": "package main\n\n// helper gives one.\nfunc helper() int {\n\treturn 1\n}\n",
		"main.go":   "package main\n\nfunc main() {\n\tprintln(helper())\n}\n",
	}
	for name, content := range files {
		require.NoError(t, os.WriteFile(filepath.Join(root, name), []byte(content), 0o644))
	}
	application := askApp(t, echoAgent)
	application.explain = config.Default().AI.Explain
	mainFile := &diff.File{NewPath: "main.go", OldPath: "main.go", Lines: []diff.Line{
		{Kind: diff.Context, Old: 1, New: 1, Text: "package main"},
		{Kind: diff.Context, Old: 2, New: 2, Text: ""},
		{Kind: diff.Context, Old: 3, New: 3, Text: "func main() {"},
		{Kind: diff.Added, New: 4, Text: "\tprintln(helper())"},
		{Kind: diff.Context, Old: 4, New: 5, Text: "}"},
	}}
	reviewed := review.New([]*diff.File{mainFile})
	reviewed.UseNotes(memoryNotes{})
	application.view.SetReview(reviewed)
	index, err := navigate.Load(context.Background(), root, root, nil)
	require.NoError(t, err)
	application.navigator = &navigator{root: root, index: index, sources: map[string]*review.File{}}
	return application
}

func TestIdentifierEntries(t *testing.T) {
	application := moduleApp(t)
	file := application.view.Review().Files[0]
	// Column 10 is in "helper" in "\tprintln(helper())".
	target := codeview.Target{File: file, Line: 3, Change: 0, Identifier: codeview.Request{Path: "main.go", Line: 4, Column: 10}, HasIdentifier: true}

	assert.Equal(t, []string{
		"Explain helper", "Ask about helper…",
		"Explain this change", "Ask about this change…",
		"Explain func main", "Ask about func main…",
		"—", "Go to definition", "Find references",
		"—", "Mark reviewed", "Write note", "Copy as Markdown",
	}, labels(application.contextMenu(target)))

	identifier, ok := application.identifierTarget(target)
	require.True(t, ok)
	require.NotNil(t, identifier.declaration)
	context := identifier.declaration.context
	assert.Contains(t, context.Subject, "helper, as used at main.go:4 (println(helper()))")
	assert.Contains(t, context.Subject, "declared in func helper in helper.go, lines 3–6")
	assert.Contains(t, context.Code, "    4  func helper() int {", "the declaration, read from its file")
	assert.Contains(t, context.Code, "    3  // helper gives one.", "with its doc comment")
}

func TestIdentifierAtItsDeclaration(t *testing.T) {
	application := moduleApp(t)
	source, err := application.navigator.source("helper.go")
	require.NoError(t, err)
	// "helper" in "func helper() int {" on line 4.
	target := codeview.Target{File: source, Line: 3, Change: -1, Identifier: codeview.Request{Path: "helper.go", Line: 4, Column: 6}, HasIdentifier: true}

	assert.Equal(t, []string{
		"Explain func helper", "Ask about func helper…",
		"—", "Find references",
	}, labels(application.contextMenu(target)), "no second Explain for the same unit, no going to where it already is")
}

func TestBuiltinHasReferencesOnly(t *testing.T) {
	application := moduleApp(t)
	file := application.view.Review().Files[0]
	// "println" at column 1.
	target := codeview.Target{File: file, Line: 3, Change: 0, Identifier: codeview.Request{Path: "main.go", Line: 4, Column: 1}, HasIdentifier: true}
	items := labels(application.contextMenu(target))
	assert.NotContains(t, items, "Go to definition")
	assert.NotContains(t, items, "Explain println")
	assert.Contains(t, items, "Find references")
}

func TestSelectionEntries(t *testing.T) {
	application := askApp(t, echoAgent)
	application.explain = config.Default().AI.Explain
	application.quick = []config.Quick{{Label: "Risks", Question: "What could break?"}}
	file := application.view.Review().Files[0]
	target := codeview.Target{File: file, Line: 1, Change: 0, Selection: "x = 1"}

	items := application.contextMenu(target)
	assert.Equal(t, []string{
		"Write note on selection…",
		"—", "Explain the selection's mechanics", "Explain the selection", "Ask about the selection…",
		"Explain this change", "Ask about this change…",
		"Explain var x", "Ask about var x…",
		"Risks",
		"—", "Copy selection",
		"—", "Mark reviewed", "Write note", "Copy as Markdown",
	}, labels(items))

	items[3].Action()
	waitForAnswer(t, application)
	prompt := application.asker.turns[0].Answer
	assert.Contains(t, prompt, "selected this text:\nx = 1", "the selection")
	assert.Contains(t, prompt, "+var x = 1", "with the change it is in")
	assert.Contains(t, prompt, application.explain.Selection)
	assert.Equal(t, 0, application.asker.target.change, "an answer about a selection in a change can be saved as its note")

	items[9].Action() // Risks: a quick question about the selection
	waitForAnswer(t, application)
	assert.Contains(t, application.asker.target.key, "selection:")
}

func TestSelectionMechanics(t *testing.T) {
	application := askApp(t, echoAgent)
	application.explain = config.Default().AI.Explain
	application.pull = &pullRequest{opened: github.Opened{Pull: github.Pull{Number: 7, Title: "Better values"}}}
	file := application.view.Review().Files[0]
	target := codeview.Target{File: file, Line: 1, Change: 0, Selection: "x = 1"}

	items := application.contextMenu(target)
	require.Equal(t, "Explain the selection's mechanics", items[2].Label)
	items[2].Action()
	waitForAnswer(t, application)
	prompt := application.asker.turns[0].Answer
	assert.Contains(t, prompt, application.explain.Mechanics)
	assert.Contains(t, prompt, "The question is about the selected code, inside var x in a.go.")
	assert.Contains(t, prompt, "    2  var x = 1", "the unit's code")
	assert.Contains(t, prompt, "selected this text:\nx = 1")
	for _, left := range []string{"Better values", "Under review", "The changes under review", "documentation"} {
		assert.NotContains(t, prompt, left, "the code alone: no review, no pull request, no documents")
	}
	assert.True(t, application.asker.target.plain)
}

func TestFileLabel(t *testing.T) {
	file := &review.File{Diff: &diff.File{NewPath: "a.go", OldPath: "a.go", Status: diff.Modified}, Changes: make([]review.Change, 2), Checked: make([]bool, 2), Fresh: make([]bool, 2)}
	assert.Equal(t, "[ ] 0/2    M a.go", fileLabel(file, plain))
	file.Checked[0] = true
	assert.Equal(t, "[-] 1/2    M a.go", fileLabel(file, plain), "partly checked")
	file.Checked[1] = true
	assert.Equal(t, "[x] 2/2    M a.go", fileLabel(file, plain))
	file.Generated = "go-swagger"
	assert.Equal(t, "[x] 2/2    M a.go · gen", fileLabel(file, plain))

	angled := func(text string) string { return "<" + text + ">" }
	assert.Equal(t, "<[x] 2/2>    <M> a.go · gen", fileLabel(file, angled), "the box, progress and status marked, not the path")
	application := settingsApp(t)
	application.palette.ListMark = color.NRGBA{0xff, 0xff, 0xff, 0xff}
	assert.Equal(t, "[color=#ffffff]M[/color]", application.listMark("M"))
}

func TestToggleFile(t *testing.T) {
	application := askApp(t, echoAgent)
	file := application.view.Review().Files[0]
	progressed := 0
	application.view.OnProgress = func(*review.File) { progressed++ }

	application.view.ToggleFile(file)
	assert.True(t, file.Done(), "every change checked")
	application.view.ToggleFile(file)
	assert.Zero(t, file.Reviewed(), "all checked: unchecks all")
	assert.Equal(t, 2, progressed, "one progress event each")
}

// A long path is cut from the left by character, and a name that reads as
// a colour tag stays text.
func TestFileLabelPath(t *testing.T) {
	tests := []struct {
		name string
		path string
		want string
	}{
		{name: "short", path: "a/b.go", want: "a/b.go"},
		{name: "cut by character", path: "æøå/ääää/öööö/üüüü/ßßßß/ææææ/name.go", want: "...öööö/üüüü/ßßßß/ææææ/name.go"},
		{name: "a colour tag", path: "docs/[color=#ff0000]red.md", want: "docs/[ color=#ff0000]red.md"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			file := review.New([]*diff.File{{NewPath: test.path, OldPath: test.path}}).Files[0]
			label := fileLabel(file, plain)
			assert.True(t, utf8.ValidString(label))
			assert.Equal(t, "    0/0    M "+test.want, label)
		})
	}
}
