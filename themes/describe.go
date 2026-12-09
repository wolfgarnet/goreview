package themes

// ColourGroup is a set of colours that show in one part of the window, for
// the theme editor.
type ColourGroup struct {
	Name    string
	Colours []ColourHelp
}

// ColourHelp is a colour's name in the settings files and what it colours.
type ColourHelp struct {
	Name string
	Does string
}

// ColourGroups place every colour of ColourNames once, saying what each
// colours. A test keeps it whole.
var ColourGroups = []ColourGroup{
	{"Window", []ColourHelp{
		{"background", "behind the code and the window"},
		{"headerBackground", "behind the header, footer, lists and panels"},
		{"text", "text"},
		{"dim", "quiet text: hints, labels, what is out of focus"},
		{"accent", "the bar beside the change in focus, ticked boxes, links underlined"},
		{"strong", "bold text in Markdown"},
		{"overlay", "dims the window behind a modal"},
		{"shade", "dims the window, more lightly, behind the command line"},
		{"creature", "the ghost that looks on while work goes on"},
		{"notice", "a passing message in the footer; fresh's colour where left out"},
		{"problem", "a problem in the footer; removedMarker's colour where left out"},
		{"link", "links in Markdown; note's colour where left out"},
		{"highlight", "keys on the help page; fresh's colour where left out"},
		{"matchText", "the letters the command line matched; note's colour where left out"},
		{"border", "round tooltips, boxes and the file list's edge; tickChecked's colour where left out"},
		{"tooltipBackground", "behind tooltips; foldBackground's colour where left out"},
	}},
	{"Code", []ColourHelp{
		{"syntax.plain", "code that is none of the kinds below"},
		{"syntax.keyword", "keywords"},
		{"syntax.string", "strings"},
		{"syntax.number", "numbers"},
		{"syntax.comment", "comments"},
		{"syntax.builtin", "built-in names and types"},
		{"syntax.function", "function names"},
		{"syntax.type", "type names and type keywords; builtin's colour where left out"},
		{"syntax.constant", "constants: true, false, nil and the like; builtin's colour where left out"},
		{"syntax.operator", "operators: + = && and the like; plain where left out"},
		{"syntax.punctuation", "brackets, commas, dots, colons; plain where left out"},
		{"syntax.tag", "markup tags, as <div>; function's colour where left out"},
		{"syntax.attribute", "markup attributes, as class=; function's colour where left out"},
		{"syntax.decorator", "decorators and annotations, as @Override; function's colour where left out"},
		{"lineNumber", "line numbers"},
		{"foldBackground", "behind folded lines"},
		{"selection", "behind selected text"},
		{"match", "behind a search match"},
		{"matchCurrent", "behind the search match in focus"},
		{"jump", "behind the name gone to"},
		{"hover", "behind the name under the mouse, with Control held"},
	}},
	{"Changes", []ColourHelp{
		{"addedBackground", "behind an added line"},
		{"addedChecked", "behind an added line, once checked"},
		{"addedMarker", "the + mark of an added line"},
		{"addedWord", "behind the words that changed in an added line"},
		{"removedBackground", "behind a removed line"},
		{"removedChecked", "behind a removed line, once checked"},
		{"removedMarker", "the - mark of a removed line"},
		{"removedWord", "behind the words that changed in a removed line"},
		{"wordText", "the text of changed words; see-through keeps the code's colours"},
		{"modifiedMarker", "the mark of a modified file, and a thread's state"},
		{"tickChecked", "a checked change's tick, and the code's menu"},
		{"checkMark", "the tick in a checked box"},
		{"fresh", "the dot of what is new since you last looked"},
	}},
	{"Notes and threads", []ColourHelp{
		{"note", "a note's bar and label"},
		{"noteBackground", "behind a note"},
		{"annotationBackground", "behind threads and check messages"},
	}},
	{"Lists", []ColourHelp{
		{"listSelected", "behind the chosen entry"},
		{"listFocused", "behind the entry under the mouse or keys"},
		{"listMark", "the marks at an entry's start: boxes, progress, a commit's hash"},
		{"raised", "behind a block set off in a panel: a group's header, an entry read whole"},
	}},
	{"Buttons", []ColourHelp{
		{"button", "a button at rest"},
		{"buttonHover", "a button under the mouse"},
		{"buttonPressed", "a button pressed"},
		{"buttonOn", "the chosen button of a set, at rest"},
		{"buttonOnHover", "the chosen button of a set, under the mouse"},
		{"buttonOnPressed", "the chosen button of a set, pressed"},
		{"picked", "the value picked in a modal, at rest"},
		{"pickedHover", "the value picked in a modal, under the mouse"},
		{"pickedPressed", "the value picked in a modal, pressed"},
	}},
	{"Scrollbars", []ColourHelp{
		{"scrollTrack", "the code's scrollbar track"},
		{"scrollThumb", "the code's scrollbar thumb, and the command line's"},
		{"scrollHandle", "a panel's scrollbar handle at rest"},
		{"scrollHandleHover", "a panel's scrollbar handle under the mouse"},
		{"scrollHandlePressed", "a panel's scrollbar handle dragged"},
	}},
	{"Groups", []ColourHelp{
		{"flagged", "marks a change not mechanical in a group said to be"},
	}},
}

// ColourDoes says what a colour colours, "" for a name that isn't one.
func ColourDoes(name string) string {
	for _, group := range ColourGroups {
		for _, colour := range group.Colours {
			if colour.Name == name {
				return colour.Does
			}
		}
	}
	return ""
}
