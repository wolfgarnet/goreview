package main

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/wolfgarnet/goreview/diff"
	"github.com/wolfgarnet/goreview/review"
)

// listLabels are the file list's entries as shown.
func listLabels(application *app) []string {
	var labels []string
	for _, entry := range application.list.Entries() {
		switch entry := entry.(type) {
		case *packageRow:
			labels = append(labels, packageLabel(entry, application.packages.closed[entry.folder], 0, plain, plain))
		case *review.File:
			labels = append(labels, application.listedFileLabel(entry, plain))
		}
	}
	return labels
}

func TestFilesByPackage(t *testing.T) {
	application := groupsApp(t, t.TempDir(), echoAgent)
	files := application.view.Review().Files
	assert.Equal(t, []string{"[ ] 0/2    M a.go", "[ ] 0/1    M lib/b.go"}, listLabels(application), "one list by default")

	application.toggleFilesByPackage()
	assert.Equal(t, []string{
		"▼ (top folder) 1 file · 0/2 checked",
		"  [ ] 0/2    M a.go",
		"▼ lib/ 1 file · 0/1 checked",
		"  [ ] 0/1    M b.go",
	}, listLabels(application), "under their packages, by name")

	application.view.ToggleFile(files[0])
	assert.Equal(t, "▼ (top folder) 1 file · 2/2 checked", listLabels(application)[0], "the header counts every change in it")

	application.togglePackage(application.packages.of[files[1]])
	assert.Equal(t, []string{
		"▼ (top folder) 1 file · 2/2 checked",
		"  [x] 2/2    M a.go",
		"► lib/ 1 file · 0/1 checked",
	}, listLabels(application), "folded in")

	application.view.ShowFile(0)
	application.view.StepFile(1)
	assert.Len(t, listLabels(application), 4, "stepping to a file folds its package out")
	assert.Same(t, files[1], application.list.SelectedEntry())

	application.toggleFilesByPackage()
	assert.Equal(t, []string{"[x] 2/2    M a.go", "[ ] 0/1    M lib/b.go"}, listLabels(application), "back to one list")
}

func TestFilesByPackageFromGroups(t *testing.T) {
	application := groupsApp(t, t.TempDir(), echoAgent)
	application.showByGroup(true)
	application.toggleFilesByPackage()
	assert.False(t, application.grouper.byGroup, "P shows the files")
	assert.Len(t, application.list.Entries(), 4)
}

func TestFindPackagesOrder(t *testing.T) {
	application := groupsApp(t, t.TempDir(), echoAgent)
	reviewed := review.New([]*diff.File{
		{NewPath: "web/src/app.tsx", OldPath: "web/src/app.tsx"},
		{NewPath: "cmd/tool/main.go", OldPath: "cmd/tool/main.go"},
		{NewPath: "README.md", OldPath: "README.md"},
		{NewPath: "cmd/tool/flags.go", OldPath: "cmd/tool/flags.go"},
	})
	application.findPackages(reviewed)
	var folders []string
	for _, row := range application.packages.rows {
		folders = append(folders, row.folder)
	}
	assert.Equal(t, []string{".", "cmd/tool", "web/src"}, folders, "the top first, then by folder")
	assert.Len(t, application.packages.rows[1].files, 2)
}

func TestPackageLabelFitsColumns(t *testing.T) {
	row := &packageRow{folder: "service/internal/handlers"}
	assert.Equal(t, "▼ service/internal/handlers/ 0 files · 0/0 checked", packageLabel(row, false, 80, plain, plain))
	assert.Equal(t, "► ...l/handlers/ 0 files · 0/0 checked", packageLabel(row, true, 38, plain, plain), "a narrow list cuts the folder from the left")
}

func TestPathLabelFitsColumns(t *testing.T) {
	file := review.New([]*diff.File{{NewPath: "service/internal/handlers/user.go", OldPath: "service/internal/handlers/user.go"}}).Files[0]
	tests := []struct {
		name    string
		columns int
		want    string
	}{
		{name: "unknown width fits 30", columns: 0, want: "    0/0    M ...e/internal/handlers/user.go"},
		{name: "wide shows the whole path", columns: 60, want: "    0/0    M service/internal/handlers/user.go"},
		{name: "narrower cuts folders first", columns: 35, want: "    0/0    M ...al/handlers/user.go"},
		{name: "never below the minimum", columns: 5, want: "    0/0    M ...s/user.go"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.want, pathLabel(file, file.Diff.Path(), "", test.columns, plain))
		})
	}
}
