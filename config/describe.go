package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Keys are the dotted YAML keys of every setting, in the order Config
// declares them: sections are walked into, anything else (a value, a
// list, a map) is a setting.
func Keys() []string { return keysOf(reflect.TypeOf(Config{}), "") }

func keysOf(structure reflect.Type, prefix string) []string {
	var keys []string
	for index := 0; index < structure.NumField(); index++ {
		field := structure.Field(index)
		name := strings.Split(field.Tag.Get("yaml"), ",")[0]
		if name == "" || name == "-" {
			continue
		}
		key := prefix + name
		if field.Type.Kind() == reflect.Struct {
			keys = append(keys, keysOf(field.Type, key+".")...)
			continue
		}
		keys = append(keys, key)
	}
	return keys
}

// field is the setting at a dotted key in a config reached through a
// pointer, so it can be set.
func field(config *Config, key string) (reflect.Value, error) {
	value := reflect.ValueOf(config).Elem()
	for _, part := range strings.Split(key, ".") {
		found := false
		for index := 0; index < value.NumField(); index++ {
			if strings.Split(value.Type().Field(index).Tag.Get("yaml"), ",")[0] == part {
				value, found = value.Field(index), true
				break
			}
		}
		if !found {
			return reflect.Value{}, fmt.Errorf("no setting %s", key)
		}
	}
	if value.Kind() == reflect.Struct {
		return reflect.Value{}, fmt.Errorf("%s is a section, not a setting", key)
	}
	return value, nil
}

// Kind is the type of a setting's value: "bool", "int", "float", "string",
// or "list" and "map" for the rest.
func (config Config) Kind(key string) (string, error) {
	value, err := field(&config, key)
	if err != nil {
		return "", err
	}
	switch value.Kind() {
	case reflect.Bool:
		return "bool", nil
	case reflect.Int:
		return "int", nil
	case reflect.Float64:
		return "float", nil
	case reflect.String:
		return "string", nil
	case reflect.Map:
		return "map", nil
	}
	return "list", nil
}

// Get is a setting's value as text: a string as it is, a list or map in
// one line.
func (config Config) Get(key string) (string, error) {
	value, err := field(&config, key)
	if err != nil {
		return "", err
	}
	switch value.Kind() {
	case reflect.String:
		return value.String(), nil
	case reflect.Bool, reflect.Int, reflect.Float64:
		return fmt.Sprint(value.Interface()), nil
	}
	data, err := json.Marshal(value.Interface())
	if err != nil {
		return "", fmt.Errorf("showing %s: %w", key, err)
	}
	if string(data) == "null" {
		return map[bool]string{true: "{}", false: "[]"}[value.Kind() == reflect.Map], nil
	}
	return string(data), nil
}

// With is the config with one setting changed to a value written as text,
// checked as a settings file is: a value of the wrong type, or one out of
// range, is an error and changes nothing.
func (config Config) With(key string, text string) (Config, error) {
	changed, err := config.withValue(key, text)
	if err != nil {
		return config, err
	}
	if err := changed.validate(); err != nil {
		return config, err
	}
	return changed, nil
}

// withValue is the config with one setting changed to a value written as
// text, read for its type only: whether it fits the rest is not checked.
func (config Config) withValue(key string, text string) (Config, error) {
	changed := config
	value, err := field(&changed, key)
	if err != nil {
		return config, err
	}
	switch value.Kind() {
	case reflect.String:
		value.SetString(text)
	case reflect.Bool:
		parsed, err := strconv.ParseBool(strings.TrimSpace(text))
		if err != nil {
			return config, fmt.Errorf("%s is true or false", key)
		}
		value.SetBool(parsed)
	case reflect.Int:
		parsed, err := strconv.Atoi(strings.TrimSpace(text))
		if err != nil {
			return config, fmt.Errorf("%s is a whole number", key)
		}
		value.SetInt(int64(parsed))
	case reflect.Float64:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
		if err != nil {
			return config, fmt.Errorf("%s is a number", key)
		}
		value.SetFloat(parsed)
	default:
		target := reflect.New(value.Type())
		decoder := yaml.NewDecoder(strings.NewReader(text))
		decoder.KnownFields(true) // a misspelt field is an error, as in a file
		if err := decoder.Decode(target.Interface()); err != nil && !errors.Is(err, io.EOF) {
			return config, fmt.Errorf("%s: %w", key, err)
		}
		value.Set(target.Elem())
	}
	return changed, nil
}

// Comments are the sample's comment on each setting, by dotted key: the
// comment on its line and the comment lines under it that line up with
// it. Prose is joined into one line. A line indented further after its #
// is an example, as YAML, and keeps a line of its own and its indentation.
func Comments(sample []byte) map[string]string {
	comments := map[string]string{}
	var path []string
	var current string
	column := -1
	example := false // the last line joined was an example's
	for _, line := range strings.Split(string(sample), "\n") {
		trimmed := strings.TrimLeft(line, " ")
		indent := len(line) - len(trimmed)
		if strings.HasPrefix(trimmed, "#") {
			if current == "" || indent != column {
				continue
			}
			text := strings.TrimRight(strings.TrimPrefix(strings.TrimPrefix(trimmed, "#"), " "), " ")
			switch {
			case strings.HasPrefix(text, " "):
				comments[current] += "\n" + text
				example = true
			case example:
				comments[current] += "\n" + text
				example = false
			default:
				comments[current] += " " + text
			}
			continue
		}
		current, column, example = "", -1, false
		colon := strings.Index(trimmed, ":")
		if trimmed == "" || colon <= 0 || strings.HasPrefix(trimmed, "-") || strings.ContainsAny(trimmed[:colon], " \"") {
			continue
		}
		level := indent / 2
		if level > len(path) {
			continue
		}
		path = append(path[:level], trimmed[:colon])
		key := strings.Join(path, ".")
		if at := commentStart(line); at >= 0 {
			comments[key] = strings.TrimSpace(line[at+1:])
			current, column = key, at
		}
	}
	return comments
}

// commentStart is where a line's comment begins: a # after a space,
// outside quotes. -1 when there is none.
func commentStart(line string) int {
	quoted := false
	for index, character := range line {
		switch {
		case character == '"':
			quoted = !quoted
		case character == '#' && !quoted && index > 0 && line[index-1] == ' ':
			return index
		}
	}
	return -1
}

// Block is a setting's value as YAML to edit, a list or map one item a
// line; an empty one as [] or {}.
func (config Config) Block(key string) (string, error) {
	value, err := field(&config, key)
	if err != nil {
		return "", err
	}
	if (value.Kind() == reflect.Slice || value.Kind() == reflect.Map) && value.Len() == 0 {
		return map[bool]string{true: "{}", false: "[]"}[value.Kind() == reflect.Map], nil
	}
	data, err := yaml.Marshal(value.Interface())
	if err != nil {
		return "", fmt.Errorf("showing %s: %w", key, err)
	}
	return strings.TrimRight(string(data), "\n"), nil
}
