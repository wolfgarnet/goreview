package main

import (
	"fmt"
	"os/exec"
	"strings"

	"github.com/wolfgarnet/pixframe/palette"

	"github.com/wolfgarnet/goreview"
	"github.com/wolfgarnet/goreview/ask"
	"github.com/wolfgarnet/goreview/codeview"
	"github.com/wolfgarnet/goreview/config"
)

// maxValueShown is how much of a value shows beside its setting.
const maxValueShown = 24

// settingComments are the sample's comments, by key.
var settingComments = config.Comments(goreview.Sample)

// fixedSettings are read only when goreview starts: the command line shows
// them but can't change them.
var fixedSettings = map[string]string{
	"display.fontSize": "the font is made at start; -fontsize sets it for a run",
	"github.detect":    "the pull request is looked up at start",
}

// onThePage is why the command line leaves a list or map to the settings
// page, "" for any other setting.
func onThePage(kind string) string {
	if kind == "list" || kind == "map" {
		return "a " + kind + ": edit it on the settings page, Ctrl+,"
	}
	return ""
}

// settingChoices are the values a setting takes, for those with few.
var settingChoices = map[string][]string{
	"display.layout": {"unified", "split"},
	"ai.agent":       agentChoices(),
}

// choices are the values a setting takes, for those with few: the fixed
// ones, and the themes, the reviewer's own included.
func (app *app) choices(key string) ([]string, bool) {
	if key == "display.theme" {
		return app.settings.ThemeNames(), true
	}
	choices, ok := settingChoices[key]
	return choices, ok
}

func agentChoices() []string {
	choices := []string{""}
	for _, profile := range ask.Profiles {
		choices = append(choices, profile.Name)
	}
	return choices
}

// settingEdit is a setting being given a new value in the command line.
type settingEdit struct {
	key string
	// query is what was typed before, to go back to.
	query string
	// problem says why the last value was refused.
	problem string
}

// settingComment is a setting's comment from the sample, else its
// section's.
func settingComment(key string) string {
	for at := key; at != ""; {
		if comment, ok := settingComments[at]; ok {
			return comment
		}
		dot := strings.LastIndex(at, ".")
		if dot < 0 {
			break
		}
		at = at[:dot]
	}
	return ""
}

// settingSummary is a setting's comment up to its first example, for a
// line of its own.
func settingSummary(key string) string {
	summary, _, _ := strings.Cut(settingComment(key), "\n")
	return summary
}

// shownValue is a value as the list shows it: short, "" written as "".
func shownValue(value string) string {
	if value == "" {
		return `""`
	}
	if runes := []rune(value); len(runes) > maxValueShown {
		return string(runes[:maxValueShown-1]) + "…"
	}
	return value
}

// settingEntries are the settings whose keys match query, best first; all
// of them, in order, for the Settings section in full.
func (app *app) settingEntries(query string) []*commandEntry {
	if query == "" && app.commands.expanded != sectionSettings {
		return nil
	}
	var all []*commandEntry
	if _, _, ok := palette.Match(query, "settings"); ok && query != "" && app.commands.expanded != sectionSettings {
		all = append(all, &commandEntry{section: sectionSettings, label: "Show all settings", more: len(config.Keys()), clear: true})
	}
	type scored struct {
		entry *commandEntry
		score int
	}
	var found []scored
	for _, key := range config.Keys() {
		score, positions, ok := palette.Match(query, key)
		if !ok {
			continue
		}
		value, _ := app.settings.Get(key)
		kind, _ := app.settings.Kind(key)
		chosen := key
		entry := &commandEntry{
			section: sectionSettings, label: key, positions: positions, hint: shownValue(value),
			detail: settingSummary(key), stay: true,
		}
		switch {
		case fixedSettings[key] != "" || onThePage(kind) != "":
			reason := fixedSettings[key] + onThePage(kind)
			entry.detail += " (" + reason + ")"
			entry.run = func() { app.notices.Notify(chosen + ": " + reason) }
			entry.stay = false
		case kind == "bool":
			// Flipped and done: the box closes, as for an action.
			entry.stay = false
			entry.run = func() {
				current, _ := app.settings.Get(chosen)
				app.applySetting(chosen, fmt.Sprint(current != "true"))
			}
		default:
			entry.run = func() { app.editSetting(chosen) }
		}
		found = append(found, scored{entry, score})
	}
	if query != "" {
		sortScored(found, func(index int) int { return found[index].score })
	}
	entries := all
	for _, one := range found {
		entries = append(entries, one.entry)
	}
	return entries
}

// editSetting asks for a setting's new value in the box: its choices to
// pick from, or the value to edit.
func (app *app) editSetting(key string) {
	line := app.commands
	line.editing = &settingEdit{key: key, query: line.input.GetText()}
	value, _ := app.settings.Get(key)
	if _, ok := app.choices(key); ok {
		value = ""
	}
	line.input.SetText(value)
	app.buildCommands()
}

// stopEditing goes back from a setting's value to the list it was picked
// from.
func (app *app) stopEditing() {
	line := app.commands
	query := line.editing.query
	line.editing = nil
	line.input.SetText(query)
	app.buildCommands()
}

// editEntries are the rows while a setting is edited: a heading with what
// went wrong, if anything, then its choices that match what is typed, or
// the value typed to set.
func (app *app) editEntries() []*commandEntry {
	line := app.commands
	edit := line.editing
	key := edit.key
	current, _ := app.settings.Get(key)
	heading := "Set " + key + " (now " + shownValue(current) + ")"
	if edit.problem != "" {
		heading = edit.problem
	}
	entries := []*commandEntry{{heading: true, section: sectionSettings, label: heading}}
	set := func(value string) func() {
		return func() {
			// Set and done: the box closes. Refused, it stays to say why.
			if app.applySetting(key, value) {
				line.lastQuery = edit.query
				line.editing = nil
				app.closeCommandLine()
			}
		}
	}
	typed := line.input.GetText()
	if choices, ok := app.choices(key); ok {
		for _, choice := range choices {
			label := choice
			if choice == "" && key == "ai.agent" {
				label = `"" (the first found on PATH)`
			}
			_, positions, matches := palette.Match(typed, label)
			if !matches {
				continue
			}
			entry := &commandEntry{section: sectionSettings, label: label, positions: positions, run: set(choice), stay: true}
			if choice == current {
				entry.hint = "now"
			}
			entries = append(entries, entry)
		}
		return entries
	}
	return append(entries, &commandEntry{
		section: sectionSettings, label: "Set to " + typed, run: set(typed), stay: true,
		detail: settingSummary(key),
	})
}

// applySetting changes a setting for this run, as a settings file would
// set it, and puts it to use. A value refused says why in the box and
// returns false.
func (app *app) applySetting(key string, text string) bool {
	changed, err := app.settings.With(key, text)
	if err != nil {
		if app.commands != nil && app.commands.editing != nil {
			app.commands.editing.problem = err.Error()
		}
		app.notices.Notify(err.Error())
		return false
	}
	value, _ := changed.Get(key)
	if app.runSettings != nil {
		app.runSettings[key] = value
	}
	app.useSettings(changed)
	app.notices.Notify(key + " is " + shownValue(value) + " until goreview exits")
	return true
}

// reloadSettings reads the settings files again, with this run's changes
// over them, and puts what changed to use.
func (app *app) reloadSettings() error {
	loaded, report, err := config.Load(app.layers)
	if err != nil {
		return err
	}
	if len(report.Warnings) > 0 {
		app.notices.SetProblem(strings.Join(report.Warnings, " · "))
	}
	for key, text := range app.runSettings {
		if changed, err := loaded.With(key, text); err == nil {
			loaded = changed
		} else {
			delete(app.runSettings, key) // no longer valid over the files
		}
	}
	app.useSettings(loaded)
	return nil
}

// useSettings puts settings in use, applying each that differs from those
// in use now, and reloads the review once if one of them needs it.
func (app *app) useSettings(changed config.Config) {
	previous := app.settings
	app.settings = changed
	reload := false
	for _, key := range config.Keys() {
		before, _ := previous.Get(key)
		after, _ := changed.Get(key)
		if before == after {
			continue
		}
		switch {
		case key == "display.layout":
			app.view.SetSplit(changed.Display.Layout == "split")
		case key == "display.filesByPackage":
			if app.packages.on != changed.Display.FilesByPackage {
				app.toggleFilesByPackage()
			}
		case key == "display.theme" || key == "themes":
			// A theme's colours changed, perhaps the one in use: switch to
			// it as it is now. The settings were checked, so it is there.
			if theme, err := changed.Theme(); err == nil {
				app.switchTheme(theme)
			}
		case key == "fold.minimum" || key == "context.lines":
			app.view.SetFolds(codeview.FoldSettings{Context: changed.Context.Lines, Minimum: changed.Fold.Minimum})
			reload = reload || key == "context.lines"
		case key == "display.tabWidth":
			app.view.SetTabWidth(changed.Display.TabWidth)
			app.tabWidth = changed.Display.TabWidth
			reload = true
		case strings.HasPrefix(key, "context.") || key == "fileTypes" || key == "display.colourMaxKB":
			reload = true
		case key == "generated":
			if app.loader != nil {
				app.loader.Generated = changed.Generated
			}
			reload = true
		case key == "ai.agent" || key == "ai.command" || key == "ai.environment":
			if app.asker != nil {
				agent, err := ask.Choose(changed.AI.Agent, changed.AI.Command, exec.LookPath)
				app.asker.agent, app.asker.agentErr = agent.WithEnvironment(changed.AI.Environment), err
			}
		case key == "ai.quick":
			app.quick = changed.AI.Quick
		case strings.HasPrefix(key, "ai.explain."):
			app.explain = changed.AI.Explain
		case key == "github.markViewed":
			app.markViewed = changed.GitHub.MarkViewed
		}
	}
	if reload && app.loader != nil {
		app.loader.Scope = changed.Scope()
		app.reloadReview("")
	}
}
