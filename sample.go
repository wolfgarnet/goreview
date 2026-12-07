// Package goreview holds what the tool takes from the repository's root:
// the sample settings, whose comments describe each setting.
package goreview

import _ "embed"

// Sample is goreview.sample.yaml: every setting, its default and a comment.
//
//go:embed goreview.sample.yaml
var Sample []byte
