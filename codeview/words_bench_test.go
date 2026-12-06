package codeview

import (
	"fmt"
	"strings"
	"testing"

	"github.com/wolfgarnet/goreview/diff"
	"github.com/wolfgarnet/goreview/review"
)

// BenchmarkWordChanges is a file of 2000 replaced lines of about 100
// tokens each, far past a usual change.
func BenchmarkWordChanges(b *testing.B) {
	const pairs = 2000
	var lines []diff.Line
	for index := range pairs {
		lines = append(lines, diff.Line{Kind: diff.Removed, Text: strings.Repeat(fmt.Sprintf("word%d ", index), 50)})
	}
	for index := range pairs {
		lines = append(lines, diff.Line{Kind: diff.Added, Text: strings.Repeat(fmt.Sprintf("word%d ", index), 49) + "other"})
	}
	changes := []review.Change{{First: 0, Last: len(lines) - 1}}
	for b.Loop() {
		WordChanges(lines, changes)
	}
}
