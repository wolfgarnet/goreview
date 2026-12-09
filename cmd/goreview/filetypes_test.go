package main

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFileTypesRows(t *testing.T) {
	names := []string{"user", "repository", "private"}
	testCases := []struct {
		name   string
		values []string
		target int
		want   []fileTypeRow
	}{
		{name: "none", values: []string{"", "", ""}, target: 2},
		{
			name:   "the target's own",
			values: []string{"", "", `{"*.pxlvl":"json"}`},
			target: 2,
			want:   []fileTypeRow{{pattern: "*.pxlvl", kind: "json", own: true}},
		},
		{
			name:   "inherited from a file below",
			values: []string{`{"*.txt":"lines"}`, `{"*.txt":"indentation"}`, ""},
			target: 2,
			want:   []fileTypeRow{{pattern: "*.txt", kind: "indentation", note: "from repository"}},
		},
		{
			name:   "own over a file below",
			values: []string{`{"*.txt":"lines"}`, "", `{"*.txt":"json"}`},
			target: 2,
			want:   []fileTypeRow{{pattern: "*.txt", kind: "json", own: true, note: "over user: lines"}},
		},
		{
			name:   "a file above decides",
			values: []string{`{"*.txt":"lines"}`, `{"*.txt":"json"}`, ""},
			target: 0,
			want:   []fileTypeRow{{pattern: "*.txt", kind: "lines", own: true, note: "repository decides: json"}},
		},
		{
			name:   "sorted by pattern",
			values: []string{`{"b/*":"lines"}`, "", `{"*.a":"go"}`},
			target: 2,
			want: []fileTypeRow{
				{pattern: "*.a", kind: "go", own: true},
				{pattern: "b/*", kind: "lines", note: "from user"},
			},
		},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			types, err := newFileTypes(testCase.values, names, testCase.target)
			require.NoError(t, err)
			assert.Equal(t, testCase.want, types.rows())
		})
	}
}

func TestFileTypesAdd(t *testing.T) {
	testCases := []struct {
		name     string
		pattern  string
		kind     string
		want     string
		wantKind string
		problem  string
	}{
		{name: "an extension", pattern: " .pxlvl ", kind: "json", want: "*.pxlvl"},
		{name: "a pattern", pattern: "*.pxmap", kind: "json", want: "*.pxmap"},
		{name: "a path", pattern: "levels/*.dat", kind: "indentation", want: "levels/*.dat"},
		{name: "a dotfile pattern stays", pattern: ".config/*", kind: "lines", want: ".config/*"},
		{name: "a language picked", pattern: "*.mts", kind: "typescript", want: "*.mts"},
		{name: "a language typed", pattern: "*.tmpl html", kind: "json", want: "*.tmpl", wantKind: "html"},
		{name: "an alias typed, saved by its name", pattern: ".mts ts", kind: "json", want: "*.mts", wantKind: "typescript"},
		{name: "an extension as the language", pattern: ".conf yml", kind: "json", want: "*.conf", wantKind: "yaml"},
		{name: "empty", pattern: "  ", kind: "json", problem: "type a pattern"},
		{name: "a lone dot", pattern: ".", kind: "json", want: "."},
		{name: "bad pattern", pattern: "[", kind: "json", problem: "not a valid pattern"},
		{name: "unknown language", pattern: "*.x klingon", kind: "json", problem: "not a kind or a language"},
		{name: "too many words", pattern: "*.x html more", kind: "json", problem: "and a language after it"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			types, err := newFileTypes([]string{""}, []string{"private"}, 0)
			require.NoError(t, err)
			pattern, kind, err := types.add(testCase.pattern, testCase.kind)
			if testCase.problem != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), testCase.problem)
				assert.Empty(t, types.own)
				return
			}
			require.NoError(t, err)
			wantKind := testCase.wantKind
			if wantKind == "" {
				wantKind = testCase.kind
			}
			assert.Equal(t, testCase.want, pattern)
			assert.Equal(t, wantKind, kind)
			assert.Equal(t, map[string]string{testCase.want: wantKind}, types.own)
		})
	}
}

// reloadingApp is the settings app able to reload the review, as saving
// file types does.
func reloadingApp(t *testing.T) *app {
	t.Helper()
	application := settingsApp(t)
	application.newCommitPicker(application.face)
	return application
}

func TestFileTypesModal(t *testing.T) {
	application := reloadingApp(t)
	application.openSettingsPage()
	private := application.layers[2].Base

	modal := editInModal(t, application, fileTypesKey)
	require.NotNil(t, modal.types)
	assert.Same(t, modal.types.pattern, modal.box, "Enter in the pattern box adds")

	modal.box.SetText("[")
	application.addFileType()
	assert.Contains(t, modal.status.Label, "not a valid pattern")
	assert.Empty(t, modal.types.types.own)

	for _, pattern := range []string{".pxlvl", ".pxmap"} {
		modal.box.SetText(pattern)
		application.addFileType()
	}
	assert.Equal(t, "", modal.box.GetText(), "cleared for the next")
	modal.types.adding = "lines"
	modal.box.SetText("vendor/*")
	application.addFileType()
	modal.types.types.setKind("vendor/*", "indentation")
	assert.Equal(t, "", fileText(t, private), "nothing written before Save")

	application.addFileType() // nothing typed: Enter saves
	assert.False(t, application.settingModalOpen())
	assert.Equal(t, map[string]string{"*.pxlvl": "json", "*.pxmap": "json", "vendor/*": "indentation"}, application.settings.FileTypes, "in use at once")
	assert.Contains(t, fileText(t, private), "fileTypes:\n  '*.pxlvl': json\n")

	modal = editInModal(t, application, fileTypesKey)
	assert.Len(t, modal.types.types.rows(), 3, "as the file sets it")
	for _, pattern := range []string{"*.pxlvl", "*.pxmap", "vendor/*"} {
		modal.types.types.remove(pattern)
	}
	application.saveSettingModal()
	assert.False(t, application.settingModalOpen())
	assert.Empty(t, application.settings.FileTypes)
	assert.NotContains(t, fileText(t, private), "fileTypes", "no rows left: the setting goes")

	modal = editInModal(t, application, fileTypesKey)
	application.saveSettingModal()
	assert.True(t, application.settingModalOpen(), "nothing to save")
	assert.Equal(t, "No file types to save in private", modal.status.Label)
}

func TestFileTypesModalFollowsTheTarget(t *testing.T) {
	application := reloadingApp(t)
	user := application.layers[0].Base
	require.NoError(t, os.WriteFile(user+".yaml", []byte("fileTypes:\n  \"*.data\": json\n"), 0o644))
	application.openSettingsPage()

	modal := editInModal(t, application, fileTypesKey)
	assert.Equal(t, []fileTypeRow{{pattern: "*.data", kind: "json", note: "from user"}}, modal.types.types.rows(), "inherited in private")

	application.chooseModalTarget(0)
	assert.Equal(t, []fileTypeRow{{pattern: "*.data", kind: "json", own: true}}, modal.types.types.rows(), "the user's own")
	modal.types.types.setKind("*.data", "lines")
	application.saveSettingModal()
	assert.Contains(t, fileText(t, user), "'*.data': lines")
	assert.Equal(t, map[string]string{"*.data": "lines"}, application.settings.FileTypes)
}
