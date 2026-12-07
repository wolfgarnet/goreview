package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/codeview"
	"github.com/wolfgarnet/goreview/config"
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
