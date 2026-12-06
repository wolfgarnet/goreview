package syntax

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// kindsOf reads each span back as the text it covers.
func kindsOf(source string, spans [][]Span) []map[string]Kind {
	lines := splitLines(source)
	result := make([]map[string]Kind, len(spans))
	for index, lineSpans := range spans {
		result[index] = map[string]Kind{}
		for _, span := range lineSpans {
			result[index][lines[index][span.Start:span.End]] = span.Kind
		}
	}
	return result
}

func splitLines(source string) []string {
	var lines []string
	start := 0
	for index := 0; index < len(source); index++ {
		if source[index] == '\n' {
			lines = append(lines, source[start:index])
			start = index + 1
		}
	}
	return append(lines, source[start:])
}

func TestHighlight(t *testing.T) {
	testCases := []struct {
		name   string
		source string
		want   []map[string]Kind
	}{
		{
			name:   "keywords, builtins, calls, numbers",
			source: "func f() int { return len(x) + 42 }",
			want: []map[string]Kind{{
				"func": Keyword, "f": Function, "int": Builtin, "return": Keyword, "len": Builtin, "42": Number,
			}},
		},
		{
			name:   "line comment and string",
			source: "x := \"a // b\" // note",
			want:   []map[string]Kind{{`"a // b"`: String, "// note": Comment}},
		},
		{
			name:   "raw string across lines",
			source: "s := `one\ntwo`\nreturn",
			want:   []map[string]Kind{{"`one": String}, {"two`": String}, {"return": Keyword}},
		},
		{
			name:   "block comment across lines",
			source: "/* a\nb */ var",
			want:   []map[string]Kind{{"/* a": Comment}, {"b */": Comment, "var": Keyword}},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			spans := Highlight(testCase.source)
			require.Len(t, spans, len(testCase.want))
			assert.Equal(t, testCase.want, kindsOf(testCase.source, spans))
		})
	}
}

func TestHighlightSurvivesBrokenSource(t *testing.T) {
	spans := Highlight("func (( \"unterminated\n}")
	assert.Len(t, spans, 2)
}
