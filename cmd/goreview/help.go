package main

import (
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/pixframe/help"
)

// keySections are every key goreview has, grouped by where they work.
var keySections = []help.Section{
	{Name: "Anywhere", Keys: []help.Key{
		{Key: "shift shift, ctrl+p", Does: "find any action, file, symbol, text, note, thread or setting, and go there"},
		{Key: "ctrl+g", Does: "go to a line"},
		{Key: "? or F1", Does: "this help"},
		{Key: "ctrl+,", Does: "the settings page"},
		{Key: "esc", Does: "close the first open thing; with nothing open, press it twice to quit"},
		{Key: "ctrl+q", Does: "quit (checks and notes are already saved)"},
	}},
	{Name: "Reviewing", Keys: []help.Key{
		{Key: "n / N, F7 / shift+F7", Does: "next / previous change, across files"},
		{Key: "u", Does: "next unreviewed change"},
		{Key: "x or enter", Does: "mark the change reviewed and go to the next unreviewed one"},
		{Key: "space", Does: "toggle the change in focus; checking it goes on to the next unchecked change"},
		{Key: "shift+space", Does: "check every change in the file, or uncheck them all"},
		{Key: "[ / ]", Does: "previous / next file"},
		{Key: "< / >", Does: "previous / next commit of the range"},
		{Key: "r", Does: "reload: run the diff again, keeping checks and your place"},
	}},
	{Name: "Showing", Keys: []help.Key{
		{Key: "e", Does: "open every fold / close them all"},
		{Key: "s", Does: "switch between unified and side by side"},
		{Key: "t", Does: "open or close every thread and check message in the file"},
		{Key: "j k, arrows", Does: "scroll"},
		{Key: "pgup / pgdn", Does: "scroll a page"},
		{Key: "home / end", Does: "go to the top / end of the file"},
		{Key: "h l, shift+wheel", Does: "scroll sideways"},
	}},
	{Name: "Notes and copying", Keys: []help.Key{
		{Key: "c", Does: "write or edit the note on the change, or on the selected lines"},
		{Key: "m", Does: "export every note as Markdown: copied, and written to .git/goreview/notes.md"},
		{Key: "ctrl+c", Does: "copy the selection, or with none the change in focus"},
		{Key: "ctrl+shift+c", Does: "copy the change in focus as Markdown, with its note"},
		{Key: "drag", Does: "select text"},
	}},
	{Name: "Searching", Keys: []help.Key{
		{Key: "/ or ctrl+f", Does: "search this file; enter / shift+enter step through the matches"},
		{Key: "F3 / shift+F3", Does: "next / previous match, also after the search is closed"},
	}},
	{Name: "Going to code", Keys: []help.Key{
		{Key: "ctrl+click", Does: "go to the definition (Go)"},
		{Key: "ctrl+shift+click", Does: "list every reference"},
		{Key: "alt+←, backspace, mouse back", Does: "go back"},
		{Key: "alt+→, mouse forward", Does: "go forward"},
		{Key: "right-click, shift+F10", Does: "the menu: explain, ask, go to, mark, note, copy, move to group"},
	}},
	{Name: "AI and groups", Keys: []help.Key{
		{Key: "a", Does: "ask an AI agent about the change in focus"},
		{Key: "g", Does: "list the changes by group or by file"},
		{Key: "G", Does: "group the changes by what they do, with the AI agent"},
		{Key: "P", Does: "list the files under their packages (folders) or in one list; a click on a package folds it"},
		{Key: "- / +", Does: "broader / finer groups"},
		{Key: "o", Does: "an overview of the groups: their changes, lines and checks"},
	}},
	{Name: "Browsing", Keys: []help.Key{
		{Key: "B", Does: "browse the repository at what is reviewed, at the file and line on show; again, back to the review as left"},
		{Key: "click a folder / file", Does: "in the tree: fold or unfold it / show it whole"},
		{Key: "shift shift", Does: "find a file and show it, its folders unfolded"},
		{Key: "alt+← / alt+→", Does: "back / forward between the files shown"},
		{Key: "ctrl+click", Does: "go to a definition, in the working tree only"},
		{Key: "L", Does: "the branch's history in place of the tree, newest first; again or esc, the tree"},
		{Key: "F", Does: "the history of the file or folder picked in the tree"},
		{Key: "click a commit", Does: "its change, as a review shows it, read only; its message above the code"},
		{Key: "< / >", Does: "the older / newer commit of the history"},
		{Key: "[ ] / n N", Does: "in a commit's change: its files / its changes"},
		{Key: "b", Does: "beside a file browsed: who last changed each line, and when; again, hidden"},
		{Key: "hover the blame", Does: "the commit's whole message above the code"},
		{Key: "click the blame", Does: "the change of that line's commit, at the line"},
	}},
	{Name: "Activity", Keys: []help.Key{
		{Key: "A", Does: "what the team did over time: commits, lines, files, active days, pull requests and reviews per person"},
		{Key: "m / r / b", Does: "the next measure / range / period: by day, week or month"},
		{Key: "g", Does: "each period's people stacked, or side by side with their names under their bars"},
		{Key: "c", Does: "each period's own, or added up: everything from the range's start up to each period"},
		{Key: "← → ↑ ↓", Does: "pick a period and a person; the tooltip gives the numbers"},
		{Key: "t", Does: "the chart's numbers as a table"},
		{Key: "enter, click a bar", Does: "what that person did then; a commit goes to its change, a pull request opens"},
		{Key: "click a person", Does: "show only them in the chart; again, everyone"},
		{Key: "s, click a column's name", Does: "sort the people by the next column / by that one; again, the other way"},
		{Key: "click a name", Does: "in the legend: hide or show that person"},
		{Key: "rest on a person", Does: "their name and address, and what else they wrote as"},
		{Key: "right-click a person", Does: "say who they are: one of the people set, or their own, by a name; kept in your settings"},
		{Key: "esc or A", Does: "close"},
	}},
	{Name: "Group overview", Keys: []help.Key{
		{Key: "↑ ↓", Does: "pick a group"},
		{Key: "→ / ←, click", Does: "fold a group out / in"},
		{Key: "enter, double click", Does: "go to the group in the list"},
		{Key: "i, click (i)", Does: "the group's summary and counts; from there go to it, or ask the AI to explain it"},
		{Key: "esc or o", Does: "close"},
	}},
	{Name: "Pull requests", Keys: []help.Key{
		{Key: "p", Does: "list open pull requests and open one"},
		{Key: "i", Does: "show or hide the description"},
		{Key: "d", Does: "show or hide the discussion"},
		{Key: ", / .", Does: "previous / next unresolved thread"},
		{Key: "ctrl+s", Does: "send your notes as a review"},
	}},
	{Name: "Command line", Keys: []help.Key{
		{Key: "↑ ↓, pgup pgdn", Does: "pick an entry"},
		{Key: "enter", Does: "run it"},
		{Key: ":40, rows.go:40", Does: "go to a line of the file shown, or of a file"},
	}},
	{Name: "Theme editor", Keys: []help.Key{
		{Key: "type", Does: "filter the colours"},
		{Key: "↑ ↓", Does: "pick a row"},
		{Key: "enter or click", Does: "edit it; the window follows as you type"},
		{Key: "enter / esc", Does: "in the line: keep / undo"},
		{Key: "ctrl+p or a swatch", Does: "pick the row's colour by eye: ← → slide, ↑ ↓ pick a slider, shift for big steps"},
		{Key: "ctrl+delete", Does: "clear the row: back to the base's, or take it out"},
		{Key: "alt+↑ alt+↓", Does: "move a group colour"},
		{Key: "ctrl+s", Does: "save the theme to its file and use it"},
		{Key: "esc esc", Does: "close, dropping what isn't saved"},
	}},
	{Name: "Settings page", Keys: []help.Key{
		{Key: "type", Does: "filter the settings"},
		{Key: "↑ ↓", Does: "pick a setting"},
		{Key: "enter or click", Does: "edit it"},
		{Key: "← →", Does: "in the editor: choose between a setting's values"},
		{Key: "shift+enter", Does: "in the editor: add a line to a text, list or map"},
		{Key: "enter / esc", Does: "in the editor: save / cancel"},
	}},
}

// newHelpPage makes the page that lists goreview's keys.
func (app *app) newHelpPage(face *text.Face) {
	app.helpPage = help.New(app.kit, keySections)
}
