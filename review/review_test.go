package review

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/diff"
	"github.com/wolfgarnet/goreview/syntax"
)

// fileOf builds a diff file from lines written as "+text", "-text" or " text",
// with line numbers counted as git would.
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

func onlyChangeID(t *testing.T, file *diff.File) string {
	t.Helper()
	reviewed := New([]*diff.File{file})
	require.Len(t, reviewed.Files[0].Changes, 1)
	return reviewed.Files[0].Changes[0].ID
}

// unchanged returns count context lines named prefix0, prefix1, …
func unchanged(prefix string, count int) []string {
	lines := make([]string, count)
	for index := range lines {
		lines[index] = " " + prefix + strings.Repeat("x", index)
	}
	return lines
}

func join(parts ...[]string) []string {
	var result []string
	for _, part := range parts {
		result = append(result, part...)
	}
	return result
}

func TestIdentity(t *testing.T) {
	base := join(unchanged("above", 5), []string{"-old", "+new"}, unchanged("below", 5))

	testCases := []struct {
		name  string
		other *diff.File
		same  bool
	}{
		{
			name:  "same content is the same change",
			other: fileOf("a.go", base...),
			same:  true,
		},
		{
			name:  "lines added far above keep the identity",
			other: fileOf("a.go", join(unchanged("extra", 20), base)...),
			same:  true,
		},
		{
			name:  "unchanged lines beyond the context do not count",
			other: fileOf("a.go", join([]string{" different"}, base[1:])...),
			same:  true,
		},
		{
			name:  "edited change text is a new change",
			other: fileOf("a.go", join(unchanged("above", 5), []string{"-old", "+newer"}, unchanged("below", 5))...),
			same:  false,
		},
		{
			name:  "edited context next to the change is a new change",
			other: fileOf("a.go", join(unchanged("above", 4), []string{" edited", "-old", "+new"}, unchanged("below", 5))...),
			same:  false,
		},
		{
			name:  "the same edit in another file is another change",
			other: fileOf("b.go", base...),
			same:  false,
		},
		{
			name:  "an addition is not the removal of the same text",
			other: fileOf("a.go", join(unchanged("above", 5), []string{"-new", "+old"}, unchanged("below", 5))...),
			same:  false,
		},
	}

	baseID := onlyChangeID(t, fileOf("a.go", base...))
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			otherID := onlyChangeID(t, testCase.other)
			if testCase.same {
				assert.Equal(t, baseID, otherID)
			} else {
				assert.NotEqual(t, baseID, otherID)
			}
		})
	}
}

func TestIdentityIgnoresAnEditedNeighbour(t *testing.T) {
	first := New([]*diff.File{fileOf("a.go", " a", "-one", "+uno", " b", "-two", "+dos", " c")}).Files[0]
	second := New([]*diff.File{fileOf("a.go", " a", "-one", "+uno", " b", "-two", "+zwei", " c")}).Files[0]
	require.Len(t, first.Changes, 2)
	require.Len(t, second.Changes, 2)

	assert.Equal(t, first.Changes[0].ID, second.Changes[0].ID, "the untouched change")
	assert.NotEqual(t, first.Changes[1].ID, second.Changes[1].ID, "the edited change")
}

// memoryChecks is a Checks kept in a map.
type memoryChecks struct {
	reviewed map[string]bool
	marks    int
}

func (checks *memoryChecks) Reviewed(id string) bool { return checks.reviewed[id] }

func (checks *memoryChecks) MarkMany(ids []string, reviewed bool) error {
	checks.marks++
	for _, id := range ids {
		if reviewed {
			checks.reviewed[id] = true
		} else {
			delete(checks.reviewed, id)
		}
	}
	return nil
}

func TestChecksSurviveANewRevision(t *testing.T) {
	checks := &memoryChecks{reviewed: map[string]bool{}}

	before := New([]*diff.File{fileOf("a.go", join(
		unchanged("pad", 8),
		[]string{"-one", "+uno"}, unchanged("gap", 10), []string{"-two", "+dos"},
	)...)})
	before.UseChecks(checks)
	file := before.Files[0]
	require.NoError(t, before.SetChecked(file, 0, true))
	require.NoError(t, before.SetChecked(file, 1, true))

	// The author pushes a fix: code is added at the top, the second change is
	// reworked, and a new change appears.
	after := New([]*diff.File{fileOf("a.go", join(
		unchanged("header", 8), []string{"+brand new"}, unchanged("pad", 8),
		[]string{"-one", "+uno"}, unchanged("gap", 10), []string{"-two", "+deux"},
	)...)})
	after.UseChecks(checks)

	assert.Equal(t, []bool{false, true, false}, after.Files[0].Checked,
		"new change open, untouched change still checked, reworked change open")
}

func TestSetChecked(t *testing.T) {
	checks := &memoryChecks{reviewed: map[string]bool{}}
	reviewed := New([]*diff.File{fileOf("a.go", "+x")})
	reviewed.UseChecks(checks)
	file := reviewed.Files[0]

	require.NoError(t, reviewed.SetChecked(file, 0, true))
	require.NoError(t, reviewed.SetChecked(file, 0, true))
	assert.Equal(t, 1, checks.marks, "setting the same state again records nothing")
	assert.True(t, checks.reviewed[file.Changes[0].ID])

	require.NoError(t, reviewed.SetChecked(file, 0, false))
	assert.Empty(t, checks.reviewed)
	assert.Equal(t, []bool{false}, file.Checked)
}

func TestCompare(t *testing.T) {
	before := New([]*diff.File{
		fileOf("a.go", join([]string{"-one", "+uno"}, unchanged("gap", 10), []string{"-two", "+dos"})...),
		fileOf("same.go", "+same"),
		fileOf("gone.go", "+bye"),
	})
	before.Files[0].Expanded[2] = true
	before.Files[1].Expanded[0] = true

	after := New([]*diff.File{
		fileOf("a.go", join([]string{"-one", "+uno"}, unchanged("gap", 10), []string{"-two", "+deux"})...),
		fileOf("same.go", "+same"),
		fileOf("new.go", "+hello"),
	})
	fresh, gone := after.Compare(before)

	assert.Equal(t, 2, fresh, "the reworked change and the new file's change")
	assert.Equal(t, 2, gone, "the old version of the reworked change and the deleted file's change")
	assert.Equal(t, []bool{false, true}, after.Files[0].Fresh)
	assert.Equal(t, []bool{false}, after.Files[1].Fresh)
	assert.Equal(t, []bool{true}, after.Files[2].Fresh)

	assert.Empty(t, after.Files[0].Expanded, "a file whose lines changed starts with its folds closed")
	assert.Equal(t, map[int]bool{0: true}, after.Files[1].Expanded, "an unchanged file keeps its open folds")
}

func TestFirstLoadHasNothingFresh(t *testing.T) {
	reviewed := New([]*diff.File{fileOf("a.go", "+x", " y", "-z")})
	assert.Equal(t, []bool{false, false}, reviewed.Files[0].Fresh)
	assert.Zero(t, reviewed.Files[0].FreshOpen())
}

func TestFreshOpen(t *testing.T) {
	reviewed := New([]*diff.File{fileOf("a.go", "+x", " y", "-z", " w", "+v")})
	file := reviewed.Files[0]
	file.Fresh = []bool{true, true, false}
	file.Checked = []bool{false, true, false}
	assert.Equal(t, 1, file.FreshOpen(), "fresh and unchecked only")
}

// memoryNotes is a Notes kept in a map.
type memoryNotes map[string]string

func (notes memoryNotes) Note(id string) string { return notes[id] }

func (notes memoryNotes) SetNote(id string, note string) error {
	if note == "" {
		delete(notes, id)
	} else {
		notes[id] = note
	}
	return nil
}

func TestNotesFollowTheChange(t *testing.T) {
	notes := memoryNotes{}
	before := New([]*diff.File{fileOf("a.go", join(unchanged("pad", 4), []string{"-one", "+uno"}, unchanged("gap", 8), []string{"-two", "+dos"})...)})
	before.UseNotes(notes)
	require.NoError(t, before.SetNote(before.Files[0], 0, "why uno?"))
	require.NoError(t, before.SetNote(before.Files[0], 1, "and dos?"))
	assert.Equal(t, 2, before.Files[0].NoteCount())

	after := New([]*diff.File{fileOf("a.go", join(unchanged("top", 10), unchanged("pad", 4), []string{"-one", "+uno"}, unchanged("gap", 8), []string{"-two", "+deux"})...)})
	after.UseNotes(notes)

	assert.Equal(t, []string{"why uno?", ""}, after.Files[0].Notes,
		"a note stays on a change that moved, and does not follow one that was reworked")

	require.NoError(t, after.SetNote(after.Files[0], 0, ""))
	assert.Equal(t, memoryNotes{before.Files[0].Changes[1].ID: "and dos?"}, notes, "an empty note is removed")
}

func TestSource(t *testing.T) {
	testCases := []struct {
		name    string
		content string
		want    []string
	}{
		{name: "a final newline adds no line", content: "a\nb\n", want: []string{"a", "b"}},
		{name: "no final newline", content: "a\nb", want: []string{"a", "b"}},
		{name: "carriage returns dropped", content: "a\r\nb\r\n", want: []string{"a", "b"}},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			file := Source("p.go", testCase.content)
			var texts []string
			for index, line := range file.Diff.Lines {
				texts = append(texts, line.Text)
				assert.Equal(t, diff.Context, line.Kind)
				assert.Equal(t, index+1, line.New)
			}
			assert.Equal(t, testCase.want, texts)
			assert.Empty(t, file.Changes)
			assert.Equal(t, "p.go", file.Diff.Path())
		})
	}
}

// Two changes that read the same, context and all, are two changes: each
// is checked and noted on its own. The first keeps its identity.
func TestRepeatedChangesHaveIdentitiesOfTheirOwn(t *testing.T) {
	// Three unchanged lines either side: all the context an identity has.
	block := []diff.Line{
		{Kind: diff.Context, Text: "\tvalue, err := read()"},
		{Kind: diff.Context, Text: "\tif err != nil {"},
		{Kind: diff.Context, Text: "\t\treturn err"},
		{Kind: diff.Added, Text: "\t}"},
		{Kind: diff.Context, Text: "\tuse(value)"},
		{Kind: diff.Context, Text: ""},
		{Kind: diff.Context, Text: "\t// next"},
	}
	var lines []diff.Line
	for range 3 {
		lines = append(lines, block...)
	}
	file := &diff.File{NewPath: "a.go", OldPath: "a.go", Lines: lines}
	alone := &diff.File{NewPath: "a.go", OldPath: "a.go", Lines: block}

	reviewed := New([]*diff.File{file})
	changes := reviewed.Files[0].Changes
	require.Len(t, changes, 3)
	assert.NotEqual(t, changes[0].ID, changes[1].ID)
	assert.NotEqual(t, changes[1].ID, changes[2].ID)
	assert.NotEqual(t, changes[0].ID, changes[2].ID)
	assert.Equal(t, New([]*diff.File{alone}).Files[0].Changes[0].ID, changes[0].ID, "the first keeps the plain identity")
	assert.Equal(t, changes[1].ID, New([]*diff.File{file}).Files[0].Changes[1].ID, "the same on every load")

	checks := &memoryChecks{reviewed: map[string]bool{}}
	reviewed.UseChecks(checks)
	require.NoError(t, reviewed.SetChecked(reviewed.Files[0], 1, true))
	again := New([]*diff.File{file})
	again.UseChecks(checks)
	assert.Equal(t, []bool{false, true, false}, again.Files[0].Checked)
}

// Many changes are recorded in one go, and only those that change.
func TestSetCheckedMany(t *testing.T) {
	checks := &memoryChecks{reviewed: map[string]bool{}}
	reviewed := New([]*diff.File{fileOf("a.go", join(
		[]string{"-one", "+uno"}, unchanged("gap", 10), []string{"-two", "+dos"}, unchanged("gap", 10), []string{"-three", "+tres"},
	)...)})
	reviewed.UseChecks(checks)
	file := reviewed.Files[0]
	require.Len(t, file.Changes, 3)

	require.NoError(t, reviewed.SetChecked(file, 1, true))
	require.NoError(t, reviewed.SetCheckedMany(file, []int{0, 1, 2}, true))
	assert.Equal(t, []bool{true, true, true}, file.Checked)
	assert.Equal(t, 2, checks.marks, "one record for the one, one for the rest")
	assert.Len(t, checks.reviewed, 3)

	require.NoError(t, reviewed.SetCheckedMany(file, []int{0, 2}, true))
	assert.Equal(t, 2, checks.marks, "nothing to record")
	require.NoError(t, reviewed.SetCheckedMany(file, []int{0, 2}, false))
	assert.Equal(t, []bool{false, true, false}, file.Checked)
	assert.Equal(t, map[string]bool{file.Changes[1].ID: true}, checks.reviewed)
}

func TestNewGuessesTheLanguage(t *testing.T) {
	testCases := []struct {
		name string
		file *diff.File
		want syntax.Language
	}{
		{name: "go", file: fileOf("a.go", "+package a"), want: syntax.Go},
		{name: "json by content", file: fileOf("level.pxlvl", " {", `+"a": 1`, " }"), want: syntax.JSON},
		{name: "a deleted json file by its old content", file: deleted(fileOf("m.pxmap", "-[1]")), want: syntax.JSON},
		{name: "text", file: fileOf("a.txt", "+hello"), want: syntax.None},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			reviewed := New([]*diff.File{testCase.file}).Files[0]
			assert.Equal(t, testCase.want, reviewed.Language)
			assert.Equal(t, testCase.want == syntax.None, reviewed.Spans == nil)
		})
	}
}

func TestHighlightColoursEachSide(t *testing.T) {
	reviewed := New([]*diff.File{fileOf("a.data", " {", `-"old": 1,`, `+"new": true,`, " }")}).Files[0]
	reviewed.Highlight(syntax.JSON)
	require.Len(t, reviewed.Spans, 4)
	key := syntax.Span{Start: 0, End: 5, Kind: syntax.Function, Base: syntax.Function}
	colon := syntax.Span{Start: 5, End: 6, Kind: syntax.Punctuation, Base: syntax.Plain}
	assert.Equal(t, []syntax.Span{key, colon, {Start: 7, End: 8, Kind: syntax.Number, Base: syntax.Number}, {Start: 8, End: 9, Kind: syntax.Punctuation, Base: syntax.Plain}}, reviewed.Spans[1])
	assert.Equal(t, []syntax.Span{key, colon, {Start: 7, End: 11, Kind: syntax.Constant, Base: syntax.Builtin}, {Start: 11, End: 12, Kind: syntax.Punctuation, Base: syntax.Plain}}, reviewed.Spans[2])

	reviewed.Highlight(syntax.None)
	assert.Nil(t, reviewed.Spans)
}

func TestColourKeepsBigFilesPlain(t *testing.T) {
	file := fileOf("a.ts", "+const a = 1;", "+const b = 2;")
	reviewed := New([]*diff.File{file}).Files[0]
	require.Equal(t, syntax.Language("typescript"), reviewed.Language)

	reviewed.Colour("typescript", 10)
	assert.Equal(t, syntax.None, reviewed.Language, "a side over the cap")
	assert.Nil(t, reviewed.Spans)

	reviewed.Colour("typescript", 1<<10)
	assert.Equal(t, syntax.Language("typescript"), reviewed.Language, "coloured again under a larger cap")
	assert.NotNil(t, reviewed.Spans)

	reviewed.Colour("typescript", 0)
	assert.Equal(t, syntax.None, reviewed.Language, "0 colours none")
}

// Files colour several at once; each gets what it would alone.
func TestNewColoursFilesAtOnce(t *testing.T) {
	var files []*diff.File
	for index := range 24 {
		name := []string{"a%d.ts", "b%d.yaml", "c%d.go", "d%d.json"}[index%4]
		files = append(files, fileOf(fmt.Sprintf(name, index), fmt.Sprintf("+x%d: \"%d\" // %d", index, index, index)))
	}
	reviewed := New(files)
	for index, file := range reviewed.Files {
		alone := &File{Diff: files[index]}
		alone.Colour(guess(files[index]), syntax.DefaultMaxBytes)
		assert.Equal(t, alone.Language, file.Language, file.Diff.Path())
		assert.Equal(t, alone.Spans, file.Spans, file.Diff.Path())
	}
}

func deleted(file *diff.File) *diff.File {
	file.Status = diff.DeletedFile
	return file
}
