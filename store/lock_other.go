//go:build !unix

package store

// lock takes no lock: two goreview windows writing at the same moment may
// lose one change. Reading the file again before each write still keeps
// what the other wrote earlier.
func lock(path string) (func(), error) { return func() {}, nil }
