package groups

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/diff"
	"github.com/wolfgarnet/goreview/review"
)

// sample is three files: two changes in a.go, one in lib/b.go, one in
// lib/c.txt.
const sample = `diff --git a/a.go b/a.go
--- a/a.go
+++ b/a.go
@@ -1,7 +1,7 @@
 package a
-var x = 1
+var x = 2
 
 
 
-var y = 1
+var y = 2
diff --git a/lib/b.go b/lib/b.go
--- a/lib/b.go
+++ b/lib/b.go
@@ -1,2 +1,3 @@
 package lib
+func B() {}
 // end
diff --git a/lib/c.txt b/lib/c.txt
new file mode 100644
--- /dev/null
+++ b/lib/c.txt
@@ -0,0 +1 @@
+hello
`

func sampleReview(t *testing.T) *review.Review {
	t.Helper()
	files, err := diff.Parse(strings.NewReader(sample))
	require.NoError(t, err)
	reviewed := review.New(files)
	require.Len(t, reviewed.Files[0].Changes, 2)
	return reviewed
}

func TestPrompt(t *testing.T) {
	reviewed := sampleReview(t)
	prompt, refs := Prompt(reviewed, Request{
		Reviewing:    "main..feature",
		Pull:         "#7 Better values\n\nMakes the values better.",
		Commits:      "Raise x\n\nAnd y.",
		Docs:         "Read these first:\n- docs/values.md (changed under review)\n",
		MaxDiffLines: 1,
		Unit: func(file *review.File, change int) string {
			return map[bool]string{true: "var x"}[file.Diff.Path() == "a.go" && change == 0]
		},
	})
	require.Len(t, refs, 4)
	assert.Equal(t, Ref{Path: "a.go", ID: reviewed.Files[0].Changes[0].ID}, refs[0])
	assert.Equal(t, "lib/c.txt", refs[3].Path)
	for _, want := range []string{
		DefaultInstructions,
		`"mechanical": true`,
		"Under review: main..feature",
		"not proof of what the code does",
		"The pull request:\n#7 Better values",
		"The commit messages, oldest first:\nRaise x\n\nAnd y.",
		"- docs/values.md (changed under review)",
		"- lib/c.txt (added)",
		"[c1] a.go:2 in var x\n-var x = 1\n… (1 more lines)\n",
		"[c2] a.go:6\n",
		"[c4] lib/c.txt:1\n+hello\n",
	} {
		assert.Contains(t, prompt, want)
	}

	plain, _ := Prompt(reviewed, Request{Instructions: "Group it."})
	assert.True(t, strings.HasPrefix(plain, "Group it.\n"))
	assert.NotContains(t, plain, "author's account", "said only when there is one")
}

func TestParse(t *testing.T) {
	refs := []Ref{{"a.go", "1"}, {"a.go", "2"}, {"lib/b.go", "3"}, {"lib/c.txt", "4"}}
	testCases := []struct {
		name    string
		answer  string
		want    []*Group
		repairs Repairs
	}{
		{
			name:   "as asked, in a code fence",
			answer: "Here:\n```json\n" + `{"groups": [{"title": "Values", "summary": "Raises them.", "groups": [{"title": "x and y", "changes": ["c1", "c2"]}, {"title": "Docs", "mechanical": true, "changes": ["c4", "c3"]}]}]}` + "\n```",
			want: []*Group{{Title: "Values", Summary: "Raises them.", Groups: []*Group{
				{Title: "x and y", Changes: []Ref{refs[0], refs[1]}},
				{Title: "Docs", Mechanical: true, Changes: []Ref{refs[3], refs[2]}},
			}}},
		},
		{
			name:    "listed twice, unknown and left out",
			answer:  `{"groups": [{"title": "A", "changes": ["c1", "c9", "x"]}, {"title": "B", "changes": ["c1", "c2"]}]}`,
			want:    []*Group{{Title: "A", Changes: []Ref{refs[0]}}, {Title: "B", Changes: []Ref{refs[1]}}, {Title: UngroupedTitle, Changes: []Ref{refs[2], refs[3]}}},
			repairs: Repairs{Duplicates: 1, Unknown: 2, Ungrouped: 2},
		},
		{
			name:    "groups and changes both, and an empty group",
			answer:  `{"groups": [{"title": "A", "changes": ["c1"], "groups": [{"title": "A.1", "changes": ["c2", "c3", "c4"]}, {"title": "Nothing"}]}]}`,
			want:    []*Group{{Title: "A", Groups: []*Group{{Title: "A", Changes: []Ref{refs[0]}}, {Title: "A.1", Changes: []Ref{refs[1], refs[2], refs[3]}}}}},
			repairs: Repairs{Mixed: 1, Empty: 1},
		},
		{
			name:    "too deep",
			answer:  `{"groups": [{"title": "1", "groups": [{"title": "2", "groups": [{"title": "3", "changes": ["c1"], "groups": [{"title": "4", "changes": ["c2"], "groups": [{"title": "5", "changes": ["c3", "c4"]}]}]}]}]}]}`,
			want:    []*Group{{Title: "1", Groups: []*Group{{Title: "2", Groups: []*Group{{Title: "3", Changes: refs}}}}}},
			repairs: Repairs{Deep: 1},
		},
		{
			name:   "long and blank titles",
			answer: `{"groups": [{"title": "` + strings.Repeat("a", 70) + `", "changes": ["c1", "c2"]}, {"title": "  ", "changes": ["c3", "c4"]}]}`,
			want:   []*Group{{Title: strings.Repeat("a", 59) + "…", Changes: refs[:2]}, {Title: "Untitled", Changes: refs[2:]}},
		},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			set, err := Parse(testCase.answer, refs)
			require.NoError(t, err)
			assert.Equal(t, testCase.want, set.Groups)
			assert.Equal(t, testCase.repairs, set.Repairs)
		})
	}

	failures := []struct{ name, answer string }{
		{"no JSON", "I can't do that."},
		{"broken JSON", `{"groups": [}`},
		{"no known change", `{"groups": [{"title": "A", "changes": ["c7"]}]}`},
	}
	for _, failure := range failures {
		t.Run(failure.name, func(t *testing.T) {
			_, err := Parse(failure.answer, refs)
			assert.Error(t, err)
		})
	}
}

func TestRepairsString(t *testing.T) {
	assert.Equal(t, "", Repairs{}.String())
	assert.Equal(t, "3 changes placed in Ungrouped, 1 change listed twice", Repairs{Ungrouped: 3, Duplicates: 1}.String())
}

func TestPlace(t *testing.T) {
	reviewed := sampleReview(t)
	ref := func(file int, change int) Ref {
		return Ref{Path: reviewed.Files[file].Diff.Path(), ID: reviewed.Files[file].Changes[change].ID}
	}
	set := Set{Groups: []*Group{
		{Title: "Values", Groups: []*Group{
			{Title: "x", Changes: []Ref{ref(0, 0), {Path: "gone.go", ID: "old"}}},
			{Title: "Gone", Changes: []Ref{{Path: "gone.go", ID: "older"}}},
		}},
		{Title: "B", Changes: []Ref{ref(1, 0)}},
	}}
	nodes := Place(set, reviewed)
	require.Len(t, nodes, 3)
	assert.Equal(t, "Values", nodes[0].Group.Title)
	require.Len(t, nodes[0].Children, 1, "a group left empty is dropped")
	assert.Equal(t, []Change{{reviewed.Files[0], 0}}, nodes[0].Children[0].Changes, "a change gone is left out")
	assert.Equal(t, nodes[0], nodes[0].Children[0].Parent)
	assert.Equal(t, 2, nodes[0].Children[0].Depth)
	assert.Equal(t, UngroupedTitle, nodes[2].Group.Title)
	assert.Equal(t, []Change{{reviewed.Files[0], 1}, {reviewed.Files[2], 0}}, nodes[2].Changes, "changes no group holds")

	require.NoError(t, reviewed.SetChecked(reviewed.Files[0], 1, true))
	checked, total := nodes[2].Progress()
	assert.Equal(t, [2]int{1, 2}, [2]int{checked, total})

	added, removed := nodes[2].Lines()
	assert.Equal(t, [2]int{2, 1}, [2]int{added, removed}, "y's line changed and c.txt's added")
	added, removed = nodes[0].Lines()
	assert.Equal(t, [2]int{1, 1}, [2]int{added, removed}, "counted through the groups in it")
}

func TestByFolder(t *testing.T) {
	reviewed := sampleReview(t)
	set := ByFolder(reviewed)
	require.Len(t, set.Groups, 2)
	assert.Equal(t, "(top folder)", set.Groups[0].Title)
	assert.Equal(t, "lib/", set.Groups[1].Title)
	require.Len(t, set.Groups[1].Groups, 2)
	assert.Equal(t, "b.go", set.Groups[1].Groups[0].Title)
	assert.Len(t, set.Groups[0].Groups[0].Changes, 2)
	assert.Equal(t, "", set.Agent)
	nodes := Place(set, reviewed)
	assert.Len(t, nodes, 2, "nothing ungrouped")
}

func TestSaving(t *testing.T) {
	checks := filepath.Join(t.TempDir(), "goreview", "checks.json")
	path := Path(checks, "main..feature")
	assert.Equal(t, filepath.Join(filepath.Dir(checks), "groups"), filepath.Dir(path))
	assert.NotEqual(t, path, Path(checks, "main..other"))

	_, ok, err := Read(path)
	require.NoError(t, err)
	assert.False(t, ok)

	set := Set{Agent: "claude", Groups: []*Group{{Title: "A", Summary: "Does a.", Changes: []Ref{{"a.go", "1"}}}}, Repairs: Repairs{Ungrouped: 1}}
	require.NoError(t, Write(path, set))
	read, ok, err := Read(path)
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, set, read)
}

func TestMove(t *testing.T) {
	reviewed := sampleReview(t)
	ref := func(file int, change int) Ref {
		return Ref{Path: reviewed.Files[file].Diff.Path(), ID: reviewed.Files[file].Changes[change].ID}
	}
	titles := func(nodes []*Node) []string {
		var shown []string
		var walk func(nodes []*Node)
		walk = func(nodes []*Node) {
			for _, node := range nodes {
				shown = append(shown, fmt.Sprintf("%s%s %d", strings.Repeat("  ", node.Depth-1), node.Group.Title, len(node.Changes)))
				walk(node.Children)
			}
		}
		walk(nodes)
		return shown
	}
	sampleSet := func() (Set, *Group, *Group, *Group) {
		x := &Group{Title: "x", Changes: []Ref{ref(0, 0)}}
		y := &Group{Title: "y", Changes: []Ref{ref(0, 1)}}
		b := &Group{Title: "B", Changes: []Ref{ref(1, 0)}}
		return Set{Groups: []*Group{{Title: "Values", Groups: []*Group{x, y}}, b}}, x, y, b
	}

	tests := []struct {
		name  string
		moves func(set *Set, x *Group, y *Group, b *Group)
		want  []string
		moved int
	}{
		{"to another group", func(set *Set, x *Group, y *Group, b *Group) { set.Move(ref(0, 0), y) },
			[]string{"Values 0", "  y 2", "B 1", "Ungrouped 1"}, 1},
		{"its group left empty is dropped", func(set *Set, x *Group, y *Group, b *Group) { set.Move(ref(1, 0), x) },
			[]string{"Values 0", "  x 2", "  y 1", "Ungrouped 1"}, 1},
		{"emptied all the way up", func(set *Set, x *Group, y *Group, b *Group) {
			set.Move(ref(0, 0), b)
			set.Move(ref(0, 1), b)
		}, []string{"B 3", "Ungrouped 1"}, 2},
		{"to a new group, at the top", func(set *Set, x *Group, y *Group, b *Group) { set.Move(ref(0, 0), &Group{Title: "New"}) },
			[]string{"Values 0", "  y 1", "B 1", "New 1", "Ungrouped 1"}, 1},
		{"from Ungrouped", func(set *Set, x *Group, y *Group, b *Group) { set.Move(ref(2, 0), b) },
			[]string{"Values 0", "  x 1", "  y 1", "B 2"}, 1},
		{"to Ungrouped", func(set *Set, x *Group, y *Group, b *Group) {
			set.Move(ref(1, 0), &Group{Title: UngroupedTitle})
		}, []string{"Values 0", "  x 1", "  y 1", "Ungrouped 2"}, 1},
		{"moved twice is one move", func(set *Set, x *Group, y *Group, b *Group) {
			set.Move(ref(0, 0), y)
			set.Move(ref(0, 0), b)
		}, []string{"Values 0", "  y 1", "B 2", "Ungrouped 1"}, 1},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			set, x, y, b := sampleSet()
			test.moves(&set, x, y, b)
			assert.Equal(t, test.want, titles(Place(set, reviewed)))
			assert.Len(t, set.Moved, test.moved)
		})
	}
}
