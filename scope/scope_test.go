package scope

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/diff"
	"github.com/wolfgarnet/goreview/review"
	"github.com/wolfgarnet/goreview/syntax"
)

// fileOf builds a diff file from lines written as "+text", "-text" or " text".
func fileOf(name string, lines ...string) *diff.File {
	file := &diff.File{OldPath: name, NewPath: name}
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

// visible applies settings and returns the text of every line kept visible,
// changed lines included, joined by "|".
func visible(t *testing.T, file *diff.File, settings Settings) string {
	t.Helper()
	reviewed := review.New([]*diff.File{file}).Files[0]
	Apply(reviewed, settings)
	shown := make([]bool, len(file.Lines))
	for index, line := range file.Lines {
		shown[index] = line.Kind != diff.Context
	}
	for _, kept := range reviewed.Keep {
		for index := max(0, kept.First); index <= min(len(file.Lines)-1, kept.Last); index++ {
			shown[index] = true
		}
	}
	var texts []string
	for index, line := range file.Lines {
		if shown[index] {
			texts = append(texts, strings.TrimSpace(line.Text))
		}
	}
	return strings.Join(texts, "|")
}

// tight keeps no fixed lines unless a unit is missing or capped, so tests see
// exactly what the unit finders choose.
var tight = Settings{Lines: 1, Always: 0, GoMaxLines: 150, JSONMaxLines: 40, BracketsMaxLines: 150, IndentationMaxLines: 40, TabWidth: 4}

func with(change func(settings *Settings)) Settings {
	settings := tight
	change(&settings)
	return settings
}

func TestGoUnits(t *testing.T) {
	source := []string{
		" package p",       // 0
		" ",                // 1
		" import \"fmt\"",  // 2
		" ",                // 3
		" // Hello greets", // 4
		" func Hello() {",  // 5
		"  a := 1",         // 6
		"  b := 2",         // 7
		"  fmt.Println(a)", // 8
		"  _ = b",          // 9
		" }",               // 10
		" ",                // 11
		" func Other() {",  // 12
		"  c := 3",         // 13
		"  _ = c",          // 14
		" }",               // 15
	}
	replace := func(index int, lines ...string) []string {
		result := append([]string{}, source[:index]...)
		result = append(result, lines...)
		return append(result, source[index+1:]...)
	}

	testCases := []struct {
		name     string
		lines    []string
		settings Settings
		want     string
	}{
		{
			name:     "a change shows its whole function and doc comment",
			lines:    replace(7, "-  b := 2", "+  b := 20"),
			settings: tight,
			want:     "// Hello greets|func Hello() {|a := 1|b := 2|b := 20|fmt.Println(a)|_ = b|}",
		},
		{
			name:     "a pure removal is placed by the old file",
			lines:    replace(13, "-  c := 3"),
			settings: tight,
			want:     "func Other() {|c := 3|_ = c|}",
		},
		{
			name: "a deleted function shows whole",
			lines: append(append([]string{}, source[:11]...),
				"- ", "- func Other() {", "-  c := 3", "-  _ = c", "- }"),
			settings: tight,
			want:     "|func Other() {|c := 3|_ = c|}",
		},
		{
			name:     "a function over the cap shows its first and last line and fixed lines",
			lines:    replace(7, "-  b := 2", "+  b := 20"),
			settings: with(func(settings *Settings) { settings.GoMaxLines = 3 }),
			want:     "// Hello greets|a := 1|b := 2|b := 20|fmt.Println(a)|}",
		},
		{
			name:     "a change outside any declaration falls back to fixed lines",
			lines:    replace(0, "- package p", "+ package q"),
			settings: tight,
			want:     "package p|package q|",
		},
		{
			name:     "Always adds lines beyond the unit",
			lines:    replace(14, "-  _ = c", "+  _ = c + 1"),
			settings: with(func(settings *Settings) { settings.Always = 2 }),
			want:     "func Other() {|c := 3|_ = c|_ = c + 1|}",
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.want, visible(t, fileOf("p.go", testCase.lines...), testCase.settings))
		})
	}
}

func TestJSONUnits(t *testing.T) {
	orders := []string{
		" {",                      // 0
		"  \"name\": \"shop\",",   // 1
		"  \"orders\": [",         // 2
		"   {",                    // 3
		"    \"item\": \"a\",",    // 4
		"    \"count\": 1",        // 5
		"   },",                   // 6
		"   {",                    // 7
		"    \"item\": \"b\",",    // 8
		"    \"count\": 2",        // 9
		"   }",                    // 10
		"  ],",                    // 11
		"  \"note\": \"{ not [\"", // 12
		" }",                      // 13
	}
	replace := func(index int, lines ...string) []string {
		result := append([]string{}, orders[:index]...)
		result = append(result, lines...)
		return append(result, orders[index+1:]...)
	}

	testCases := []struct {
		name     string
		lines    []string
		settings Settings
		want     string
	}{
		{
			name:     "widens while the wider container fits",
			lines:    replace(9, "-    \"count\": 2", "+    \"count\": 3"),
			settings: tight,
			want:     strings.Join([]string{"{", `"name": "shop",`, `"orders": [`, "{", `"item": "a",`, `"count": 1`, "},", "{", `"item": "b",`, `"count": 2`, `"count": 3`, "}", "],", `"note": "{ not ["`, "}"}, "|"),
		},
		{
			name:     "stops at the cap: one order object",
			lines:    replace(9, "-    \"count\": 2", "+    \"count\": 3"),
			settings: with(func(settings *Settings) { settings.JSONMaxLines = 4 }),
			want:     `{|"item": "b",|"count": 2|"count": 3|}`,
		},
		{
			name:     "stops at the cap: the order list",
			lines:    replace(9, "-    \"count\": 2", "+    \"count\": 3"),
			settings: with(func(settings *Settings) { settings.JSONMaxLines = 10 }),
			want:     strings.Join([]string{`"orders": [`, "{", `"item": "a",`, `"count": 1`, "},", "{", `"item": "b",`, `"count": 2`, `"count": 3`, "}", "],"}, "|"),
		},
		{
			name:     "innermost over the cap keeps its opening line and fixed lines",
			lines:    replace(9, "-    \"count\": 2", "+    \"count\": 3"),
			settings: with(func(settings *Settings) { settings.JSONMaxLines = 3 }),
			want:     `{|"item": "b",|"count": 2|"count": 3|}`,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.want, visible(t, fileOf("shop.data", testCase.lines...), testCase.settings))
		})
	}
}

func TestIndentationUnits(t *testing.T) {
	yaml := []string{
		" top: 1",      // 0
		" server:",     // 1
		"   host: a",   // 2
		"   port: 80",  // 3
		" ",            // 4
		"   tls: true", // 5
		" ",            // 6
		" other: 2",    // 7
		" more: 3",     // 8
	}
	replace := func(index int, lines ...string) []string {
		result := append([]string{}, yaml[:index]...)
		result = append(result, lines...)
		return append(result, yaml[index+1:]...)
	}

	testCases := []struct {
		name     string
		lines    []string
		settings Settings
		want     string
	}{
		{
			name:     "a nested change shows its block, blank lines inside, not after",
			lines:    replace(3, "-  port: 80", "+  port: 81"),
			settings: tight,
			want:     "server:|host: a|port: 80|port: 81||tls: true",
		},
		{
			name:     "a top-level change has no block and falls back",
			lines:    replace(7, "-other: 2", "+other: 9"),
			settings: tight,
			want:     "|other: 2|other: 9|more: 3",
		},
		{
			name:     "a block over the cap keeps its header and fixed lines",
			lines:    replace(3, "-  port: 80", "+  port: 81"),
			settings: with(func(settings *Settings) { settings.IndentationMaxLines = 2 }),
			want:     "server:|host: a|port: 80|port: 81|",
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.want, visible(t, fileOf("c.yaml", testCase.lines...), testCase.settings))
		})
	}
}

func TestIndentationTakesTheClosingLine(t *testing.T) {
	lines := []string{" if x {", "   a()", "-  b()", "+  c()", " }", " d()"}
	assert.Equal(t, "if x {|a()|b()|c()|}", visible(t, fileOf("x.js", lines...), tight))
}

func TestDetect(t *testing.T) {
	testCases := []struct {
		name      string
		path      string
		source    string
		fileTypes map[string]Kind
		want      Kind
	}{
		{name: "go by extension", path: "a/b.go", source: "package b", want: Go},
		{name: "json by content", path: "shop.data", source: `{"a": [1]}`, want: JSON},
		{name: "invalid json is not json", path: "x.txt", source: `{"a": `, want: Indentation},
		{name: "markdown link is not json", path: "x.md", source: "[link](url)", want: Indentation},
		{name: "a file type overrides content", path: "data.json", source: `{"a": 1}`, fileTypes: map[string]Kind{"*.json": Lines}, want: Lines},
		{name: "a pattern with a slash matches the path", path: "fixtures/maps/m.data", source: "x", fileTypes: map[string]Kind{"fixtures/*/*.data": JSON}, want: JSON},
		{name: "a pattern without a slash matches the name only", path: "fixtures/m.go", source: "x", fileTypes: map[string]Kind{"fixtures*": Lines}, want: Go},
		{
			name: "the longest matching pattern wins", path: "m.data", source: "x",
			fileTypes: map[string]Kind{"*": Lines, "*.data": JSON}, want: JSON,
		},
		{name: "a bare extension", path: "levels/one.pxlvl", source: "x", fileTypes: map[string]Kind{".pxlvl": JSON}, want: JSON},
		{name: "a bare extension matches the end only", path: "one.pxlvl.bak", source: "x", fileTypes: map[string]Kind{".pxlvl": JSON}, want: Indentation},
		{
			name: "written out beats a bare extension", path: "a.pxlvl", source: "x",
			fileTypes: map[string]Kind{".pxlvl": Lines, "*.pxlvl": JSON}, want: JSON,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			file := fileOf(testCase.path, " "+testCase.source)
			oldSide, newSide := file.Sides()
			assert.Equal(t, testCase.want, Detect(file, newSide, oldSide, testCase.fileTypes))
		})
	}
}

func TestPattern(t *testing.T) {
	testCases := []struct{ written, want string }{
		{".pxlvl", "*.pxlvl"},
		{" .pxmap ", "*.pxmap"},
		{"*.pxlvl", "*.pxlvl"},
		{".config/*", ".config/*"},
		{".env*", ".env*"},
		{".", "."},
		{"Makefile", "Makefile"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.written, func(t *testing.T) {
			assert.Equal(t, testCase.want, Pattern(testCase.written))
		})
	}
}

func TestApplyColoursByFileType(t *testing.T) {
	// Content with comments isn't strict JSON, so only a pattern makes it so.
	commented := []string{" // level one", ` {"tiles": [1, 2],`, `+  "name": "start"`, " }"}
	testCases := []struct {
		name      string
		path      string
		lines     []string
		fileTypes map[string]Kind
		want      syntax.Language
	}{
		{name: "guessed json", path: "a.pxmap", lines: []string{` {"a":`, "+1", " }"}, want: syntax.JSON},
		{name: "commented json without a pattern", path: "a.pxlvl", lines: commented, want: syntax.None},
		{name: "commented json with a pattern", path: "a.pxlvl", lines: commented, fileTypes: map[string]Kind{"*.pxlvl": JSON}, want: syntax.JSON},
		{name: "a pattern colours a file without changes", path: "a.pxlvl", lines: []string{" // x", " {}"}, fileTypes: map[string]Kind{"*.pxlvl": JSON}, want: syntax.JSON},
		{name: "go named by pattern", path: "main.tmpl", lines: []string{"+func f() {}"}, fileTypes: map[string]Kind{"*.tmpl": Go}, want: syntax.Go},
		{name: "lines keeps the guessed colours", path: "vendor/a.go", lines: []string{"+func f() {}"}, fileTypes: map[string]Kind{"vendor/*": Lines}, want: syntax.Go},
		{name: "typescript by name", path: "src/a.tsx", lines: []string{"+const a = 1;"}, want: "typescript"},
		{name: "a language named by pattern", path: "page.tmpl", lines: []string{"+<p>hi</p>"}, fileTypes: map[string]Kind{"*.tmpl": "html"}, want: "html"},
		{name: "an alias named by pattern", path: "a.mts", lines: []string{"+const a = 1;"}, fileTypes: map[string]Kind{"*.mts": "ts"}, want: "typescript"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			reviewed := review.New([]*diff.File{fileOf(testCase.path, testCase.lines...)}).Files[0]
			settings := DefaultSettings
			settings.FileTypes = testCase.fileTypes
			Apply(reviewed, settings)
			assert.Equal(t, testCase.want, reviewed.Language)
			if testCase.want == syntax.None {
				assert.Nil(t, reviewed.Spans)
			} else {
				assert.Len(t, reviewed.Spans, len(testCase.lines))
			}
		})
	}
}

// Settings change while the review is open: a pattern taken away gives the
// file back its guessed colours.
func TestApplyAgainWithoutThePattern(t *testing.T) {
	reviewed := review.New([]*diff.File{fileOf("a.pxlvl", " // x", "+{}")}).Files[0]
	settings := DefaultSettings
	settings.FileTypes = map[string]Kind{"*.pxlvl": JSON}
	Apply(reviewed, settings)
	require.Equal(t, syntax.JSON, reviewed.Language)
	Apply(reviewed, DefaultSettings)
	assert.Equal(t, syntax.None, reviewed.Language)
	assert.Nil(t, reviewed.Spans)
}

func TestDetectLanguages(t *testing.T) {
	testCases := []struct {
		name      string
		path      string
		fileTypes map[string]Kind
		want      Kind
	}{
		{name: "typescript by brackets", path: "src/a.ts", want: Script},
		{name: "tsx may hold elements", path: "src/App.tsx", want: ScriptJSX},
		{name: "javascript may hold elements", path: "a.js", want: ScriptJSX},
		{name: "jsx", path: "a.jsx", want: ScriptJSX},
		{name: "css", path: "src/index.css", want: CSS},
		{name: "scss has line comments", path: "a.scss", want: SCSS},
		{name: "yaml folds by indentation", path: "ci.yml", want: Indentation},
		{name: "typescript named for another extension", path: "a.foo", fileTypes: map[string]Kind{"*.foo": "ts"}, want: Script},
		{name: "jsonc by extension", path: "wrangler.jsonc", want: JSON},
		{name: "a language named folds by indentation", path: "a.tmpl", fileTypes: map[string]Kind{"*.tmpl": "html"}, want: Indentation},
		{name: "go named as a language folds as go", path: "a.tmpl", fileTypes: map[string]Kind{"*.tmpl": "golang"}, want: Go},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			file := fileOf(testCase.path, " x")
			oldSide, newSide := file.Sides()
			assert.Equal(t, testCase.want, Detect(file, newSide, oldSide, testCase.fileTypes))
		})
	}
}

func TestValid(t *testing.T) {
	for _, kind := range []Kind{Go, JSON, Indentation, Lines, "typescript", "ts", "yaml", "bash"} {
		assert.True(t, Valid(kind), kind)
	}
	for _, kind := range []Kind{"", "klingon", "*.ts"} {
		assert.False(t, Valid(kind), kind)
	}
}

func TestApplyKeepsBigFilesPlain(t *testing.T) {
	reviewed := review.New([]*diff.File{fileOf("a.ts", "+const a = 1;")}).Files[0]
	settings := DefaultSettings
	settings.ColourMaxBytes = 4
	Apply(reviewed, settings)
	assert.Equal(t, syntax.None, reviewed.Language)
}

func TestApplyKeepsNothingForBinaryFiles(t *testing.T) {
	file := &diff.File{NewPath: "a.png", Binary: true}
	reviewed := review.New([]*diff.File{file}).Files[0]
	Apply(reviewed, DefaultSettings)
	require.NotNil(t, reviewed.Keep)
	assert.Empty(t, reviewed.Keep)
}

func TestBrokenGoStillFindsReadableDeclarations(t *testing.T) {
	lines := []string{" package p", " func A() {", "-  x := 1", "+  x := 2", " }", " func B( {"}
	assert.Equal(t, "func A() {|x := 1|x := 2|}", visible(t, fileOf("p.go", lines...), tight))
}
