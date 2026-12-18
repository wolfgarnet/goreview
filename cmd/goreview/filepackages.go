package main

import (
	"fmt"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/markdown"

	"github.com/wolfgarnet/goreview/review"
)

// topFolder is the folder of files at the repository's top.
const topFolder = "."

// packageRow is a package's header in the file list, its files under it.
type packageRow struct {
	// folder is the package's folder from the repository's top,
	// topFolder for the top itself.
	folder string
	files  []*review.File
}

// title names the package in the list: its folder.
func (row *packageRow) title() string {
	if row.folder == topFolder {
		return "(top folder)"
	}
	return row.folder + "/"
}

// filePackages are the review's files by package, for the file list.
type filePackages struct {
	// on lists the files under their packages; off, in one list.
	on   bool
	rows []*packageRow
	of   map[*review.File]*packageRow
	// closed are the folders of packages folded in. Kept by folder, so a
	// reload keeps them.
	closed map[string]bool
}

// findPackages sorts the review's files into packages, a package being
// the files of one folder: the top folder first, then by folder.
func (app *app) findPackages(reviewed *review.Review) {
	byFolder := map[string]*packageRow{}
	app.packages.rows = nil
	app.packages.of = map[*review.File]*packageRow{}
	for _, file := range reviewed.Files {
		folder := path.Dir(file.Diff.Path())
		row := byFolder[folder]
		if row == nil {
			row = &packageRow{folder: folder}
			byFolder[folder] = row
			app.packages.rows = append(app.packages.rows, row)
		}
		row.files = append(row.files, file)
		app.packages.of[file] = row
	}
	slices.SortStableFunc(app.packages.rows, func(first *packageRow, second *packageRow) int {
		switch {
		case first.folder == second.folder:
			return 0
		case first.folder == topFolder:
			return -1
		case second.folder == topFolder:
			return 1
		}
		return strings.Compare(first.folder, second.folder)
	})
}

// showFiles fills the list with the files: in one list, or under their
// packages with those folded in left out. Notes in other files come last.
func (app *app) showFiles() {
	if !app.packages.on {
		app.list.SetEntries(app.entries)
		return
	}
	var entries []any
	for _, row := range app.packages.rows {
		entries = append(entries, row)
		if !app.packages.closed[row.folder] {
			for _, file := range row.files {
				entries = append(entries, file)
			}
		}
	}
	for _, entry := range app.entries {
		if notes, ok := entry.(*otherNotes); ok {
			entries = append(entries, notes)
		}
	}
	app.list.SetEntries(entries)
}

// toggleFilesByPackage lists the files under their packages, or in one
// list, switching the list to files if it shows groups.
func (app *app) toggleFilesByPackage() {
	app.packages.on = !app.packages.on
	if app.grouper != nil && app.grouper.byGroup {
		app.showByGroup(false) // shows the files, as they now are
	} else {
		app.showFiles()
		app.selectShownFile()
	}
	if app.packages.on {
		app.notices.Notify(fmt.Sprintf("Files by package: %s · P lists them in one", plural(len(app.packages.rows), "package")))
	} else {
		app.notices.Notify("Files in one list · P lists them by package")
	}
}

// togglePackage folds a package's files in or out.
func (app *app) togglePackage(row *packageRow) {
	if app.packages.closed == nil {
		app.packages.closed = map[string]bool{}
	}
	app.packages.closed[row.folder] = !app.packages.closed[row.folder]
	app.showFiles()
	app.selectShownFile()
}

// selectListFile selects a file in the list, without showing it anew,
// first folding out its package if that is folded in.
func (app *app) selectListFile(file *review.File) {
	if app.grouper != nil && app.grouper.byGroup {
		return // the list shows groups
	}
	if row := app.packages.of[file]; app.packages.on && row != nil && app.packages.closed[row.folder] {
		delete(app.packages.closed, row.folder)
		app.showFiles()
	}
	app.following = true
	app.list.SetSelectedEntry(file)
	app.following = false
}

// refreshPackage updates the counts on a file's package header.
func (app *app) refreshPackage(file *review.File) {
	if row := app.packages.of[file]; app.packages.on && row != nil {
		app.list.UpdateEntry(row)
	}
}

// listedFileLabel is a file's line in the list, fit to its width: under
// its package, set in, with just its name.
func (app *app) listedFileLabel(file *review.File, mark func(text string) string) string {
	if !app.packages.on || app.packages.of[file] == nil {
		return pathLabel(file, file.Diff.Path(), "", app.listColumns(), mark)
	}
	return pathLabel(file, path.Base(file.Diff.Path()), packageIndent, app.listColumns(), mark)
}

// packageIndent sets a package's files in under its header.
const packageIndent = "  "

// packageLabel is a package's header as shown: its folder bright, the rest
// dim, fit to the list's width.
func (app *app) packageLabel(row *packageRow) string {
	strong := func(text string) string {
		return "[color=" + look.Format(app.palette.Strong)[:7] + "]" + text + "[/color]"
	}
	return packageLabel(row, app.packages.closed[row.folder], app.listColumns(), strong, app.listMark)
}

// packageLabel is a package's header: an arrow and its folder, which
// strong marks, then what dim marks: its files, and how many of its
// changes are checked. A long folder is cut from the left to columns, 0
// for not known yet.
func packageLabel(row *packageRow, closed bool, columns int, strong func(text string) string, dim func(text string) string) string {
	checked, total := 0, 0
	for _, file := range row.files {
		checked += file.Reviewed()
		total += len(file.Changes)
	}
	arrow := "▼ "
	if closed {
		arrow = "► "
	}
	details := plural(len(row.files), "file") + " · " + fmt.Sprintf("%d/%d checked", checked, total)
	title := row.title()
	if columns > 0 {
		title = shortenFolder(title, max(minimumPath, columns-utf8.RuneCountInString(arrow)-1-utf8.RuneCountInString(details)))
	}
	// A folder is anyone's text: what reads as a colour tag stays text.
	return strong(arrow+markdown.Text(title, "")) + " " + dim(details)
}

// shortenFolder cuts a folder to room characters from the left.
func shortenFolder(folder string, room int) string {
	runes := []rune(folder)
	if len(runes) <= room {
		return folder
	}
	return "..." + string(runes[len(runes)-max(0, room-3):])
}
