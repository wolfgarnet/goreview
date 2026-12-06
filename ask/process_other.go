//go:build !unix

package ask

import "os/exec"

// ownProcessGroup leaves the command as it is: stopping kills the agent
// alone, which is exec's default.
func ownProcessGroup(command *exec.Cmd) {}
