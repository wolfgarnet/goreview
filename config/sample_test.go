package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

const sample = "../goreview.sample"

// The sample lists every setting with its default, so it must load and
// equal the defaults: a setting changed without the sample fails here.
func TestSampleIsTheDefaults(t *testing.T) {
	loaded, used, err := Load([]string{sample})
	require.NoError(t, err)
	require.Len(t, used, 1, "the sample was read")
	// An empty list in the sample is no list in the defaults.
	if len(loaded.AI.Command) == 0 {
		loaded.AI.Command = nil
	}
	if len(loaded.AI.Quick) == 0 {
		loaded.AI.Quick = nil
	}
	if len(loaded.Generated) == 0 {
		loaded.Generated = nil
	}
	assert.Equal(t, Default(), loaded)
}

// Every setting is in the sample: a setting added without it fails here.
func TestSampleHasEverySetting(t *testing.T) {
	content, err := os.ReadFile(filepath.FromSlash(sample + ".yaml"))
	require.NoError(t, err)
	var written map[string]any
	require.NoError(t, yaml.Unmarshal(content, &written))

	for _, key := range settingKeys(reflect.TypeOf(Config{}), "") {
		t.Run(key, func(t *testing.T) {
			var node any = written
			for _, part := range strings.Split(key, ".") {
				mapping, isMapping := node.(map[string]any)
				require.True(t, isMapping, "%s is not a section in the sample", key)
				value, found := mapping[part]
				require.True(t, found, "%s is missing from goreview.sample.yaml", key)
				node = value
			}
		})
	}
}

// settingKeys lists the dotted YAML keys of every setting: sections are
// walked into, anything else (a value, a list, a map) is a setting.
func settingKeys(structure reflect.Type, prefix string) []string {
	var keys []string
	for index := 0; index < structure.NumField(); index++ {
		field := structure.Field(index)
		name := strings.Split(field.Tag.Get("yaml"), ",")[0]
		if name == "" || name == "-" {
			continue
		}
		key := prefix + name
		if field.Type.Kind() == reflect.Struct {
			keys = append(keys, settingKeys(field.Type, key+".")...)
			continue
		}
		keys = append(keys, key)
	}
	return keys
}
