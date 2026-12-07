package export

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/wolfgarnet/goreview/diff"
	"github.com/wolfgarnet/goreview/review"
)

// fileOf builds a diff file from lines written as "+text", "-text" or " text".
func fileOf(path string, lines ...string) *diff.File {
	file := &diff.File{OldPath: path, NewPath: path}
	oldLine, newLine := 1, 1
	for _, line := range lines {
		text := line[1:]
		switch line[0] {
		case '+':
			file.Lines = append(file.Lines, diff.Line{Kind: diff.Added, New: newLine, Text: text})
			newLine++
		case '-':
			file.Lines = append(file.Lines, diff.Line{Kind: diff.Removed, Old: oldLine, Text: text})
			oldLine++
		default:
			file.Lines = append(file.Lines, diff.Line{Kind: diff.Context, Old: oldLine, New: newLine, Text: text})
			oldLine++
			newLine++
		}
	}
	return file
}

func TestMarkdown(t *testing.T) {
	reviewed := review.New([]*diff.File{
		fileOf("a.go", " keep", "-old", "+new", "+more", " keep", "-gone"),
		fileOf("quiet.go", "+no note here"),
		fileOf("b.go", "+x := \"```\""),
	})
	reviewed.Files[0].Notes[0] = "Why rename?\nIt was clearer."
	reviewed.Files[0].Notes[1] = "Was this used?"
	reviewed.Files[2].Notes[0] = "fence"

	want := "# Review notes: master...HEAD\n" +
		"\n## a.go\n" +
		"\n### a.go:2-3\n\n" +
		"```diff\n-old\n+new\n+more\n```\n\n" +
		"> Why rename?\n> It was clearer.\n" +
		"\n### a.go:4 (removed; old line numbers)\n\n" +
		"```diff\n-gone\n```\n\n" +
		"> Was this used?\n" +
		"\n## b.go\n" +
		"\n### b.go:1\n\n" +
		"````diff\n+x := \"```\"\n````\n\n" +
		"> fence\n"
	assert.Equal(t, want, Markdown(reviewed, "master...HEAD"))
}

func TestMarkdownWithoutNotes(t *testing.T) {
	reviewed := review.New([]*diff.File{fileOf("a.go", "+x")})
	assert.Equal(t, "# Review notes: HEAD\n\nNo notes.\n", Markdown(reviewed, "HEAD"))
}

func TestLongChangesAreCut(t *testing.T) {
	lines := make([]string, MaxSnippetLines+5)
	for index := range lines {
		lines[index] = "+line"
	}
	reviewed := review.New([]*diff.File{fileOf("a.go", lines...)})
	reviewed.Files[0].Notes[0] = "long"

	markdown := Markdown(reviewed, "HEAD")
	assert.Equal(t, MaxSnippetLines, strings.Count(markdown, "+line\n"))
	assert.Contains(t, markdown, "… 5 more lines\n")
}

func TestLocation(t *testing.T) {
	testCases := []struct {
		name string
		file *diff.File
		want string
	}{
		{name: "one added line", file: fileOf("a.go", " x", "+y"), want: "a.go:2"},
		{name: "replacement uses new numbers", file: fileOf("a.go", " x", "-y", "+z", "+w"), want: "a.go:2-3"},
		{name: "removal uses old numbers", file: fileOf("a.go", " x", " y", "-z", "-w"), want: "a.go:3-4 (removed; old line numbers)"},
		{
			name: "deleted file names the old path",
			file: &diff.File{OldPath: "gone.go", Status: diff.DeletedFile, Lines: []diff.Line{{Kind: diff.Removed, Old: 1, Text: "x"}}},
			want: "gone.go:1 (removed; old line numbers)",
		},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			reviewed := review.New([]*diff.File{testCase.file})
			assert.Equal(t, testCase.want, Location(testCase.file, reviewed.Files[0].Changes[0]))
		})
	}
}

func TestChange(t *testing.T) {
	reviewed := review.New([]*diff.File{fileOf("a.go", " keep", "-old", "+new", " keep", "+x")})
	file := reviewed.Files[0]
	file.Notes[0] = "Why?"

	assert.Equal(t, "### a.go:2\n\n```diff\n-old\n+new\n```\n\n> Why?\n", Change(file, 0), "with its note")
	assert.Equal(t, "### a.go:4\n\n```diff\n+x\n```\n", Change(file, 1), "without a note, no quote")
}

type memoryRanges []review.RangeNote

func (memory *memoryRanges) RangeNotes() []review.RangeNote { return *memory }
func (memory *memoryRanges) SetRangeNote(note review.RangeNote) error {
	*memory = append(*memory, note)
	return nil
}
func (memory *memoryRanges) DeleteRangeNote(string) error { return nil }

func TestMarkdownWithRangeNotes(t *testing.T) {
	reviewed := review.New([]*diff.File{fileOf("a.go", " one", " two", "+three", " four")})
	reviewed.Files[0].Notes[0] = "Change note"
	reviewed.UseRangeNotes(&memoryRanges{
		{Path: "a.go", Side: review.SideNew, First: 1, Last: 2, Text: "one\ntwo", Note: "Before the change"},
		{Path: "a.go", Side: review.SideNew, First: 4, Last: 4, Text: "four", Note: "After it"},
		{Path: "z.go", Side: review.SideOld, First: 7, Last: 7, Text: "func z() {}", Note: "Elsewhere"},
	})

	want := "# Review notes: HEAD\n" +
		"\n## a.go\n" +
		"\n### a.go:1-2\n\n```\none\ntwo\n```\n\n> Before the change\n" +
		"\n### a.go:3\n\n```diff\n+three\n```\n\n> Change note\n" +
		"\n### a.go:4\n\n```\nfour\n```\n\n> After it\n" +
		"\n## Other files\n" +
		"\n### z.go:7 (old line numbers)\n\n```\nfunc z() {}\n```\n\n> Elsewhere\n"
	assert.Equal(t, want, Markdown(reviewed, "HEAD"))
}

func TestMarkdownWithOldNotes(t *testing.T) {
	reviewed := review.New([]*diff.File{fileOf("a.go", " one", "+two")})
	reviewed.Files[0].Notes[0] = "Current"
	reviewed.Files[0].Old = []review.OldNote{{ID: "x", Note: "Was here", NoteRecord: review.NoteRecord{Path: "a.go", Where: "a.go:5", Diff: "-old\n+new"}}}

	want := "# Review notes: HEAD\n" +
		"\n## a.go\n" +
		"\n### a.go:5 (no longer in this diff)\n\n```diff\n-old\n+new\n```\n\n> Was here\n" +
		"\n### a.go:2\n\n```diff\n+two\n```\n\n> Current\n"
	assert.Equal(t, want, Markdown(reviewed, "HEAD"))
}
