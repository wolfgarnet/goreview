package ask

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
)

// maxLine is the longest output line read; stream-json lines carrying a
// whole file the agent read can be long. A variable for tests.
var maxLine = 16 << 20

// Run asks agent a question: it starts the agent in directory with prompt on
// standard input, continuing session when it is not "", and delivers what
// the agent reports on the channel, closed when the agent is done. A
// failure the agent did not report itself — it could not start, or exited
// with an error — arrives as a last Error event, with the end of what it
// wrote to standard error. Cancelling ctx stops the agent.
func Run(ctx context.Context, agent Agent, directory string, session string, prompt string) <-chan Event {
	events := make(chan Event, 64)
	// send delivers an event unless the reviewer has stopped listening.
	send := func(event Event) {
		select {
		case events <- event:
		case <-ctx.Done():
		}
	}
	go func() {
		defer close(events)
		// The agent stops with ctx, or when its output can't be read.
		running, stop := context.WithCancel(ctx)
		defer stop()
		arguments := agent.Arguments(session)
		command := exec.CommandContext(running, arguments[0], arguments[1:]...)
		command.Dir = directory
		if len(agent.Environment) > 0 {
			command.Env = append(os.Environ(), agent.Environment...)
		}
		command.Stdin = strings.NewReader(prompt)
		ownProcessGroup(command)
		var stderr bytes.Buffer
		command.Stderr = &stderr
		stdout, err := command.StdoutPipe()
		if err != nil {
			send(Event{Error: err.Error()})
			return
		}
		if err := command.Start(); err != nil {
			send(Event{Error: "cannot start " + arguments[0] + ": " + err.Error()})
			return
		}

		var parser Parser = plainParser{}
		if agent.NewParser != nil {
			parser = agent.NewParser()
		}
		reported := false
		scanner := bufio.NewScanner(stdout)
		scanner.Buffer(make([]byte, 64<<10), maxLine)
		for scanner.Scan() {
			for _, event := range parser.Line(scanner.Text()) {
				reported = reported || event.Error != ""
				send(event)
			}
		}
		if err := scanner.Err(); err != nil {
			// Unread, the agent would block writing, and never end.
			if ctx.Err() == nil {
				send(Event{Error: "reading " + arguments[0] + "'s output: " + err.Error()})
				reported = true
			}
			stop()
		}
		err = command.Wait()
		switch {
		case ctx.Err() != nil:
			// Stopped by the reviewer: nothing to report.
		case err != nil && !reported:
			message := err.Error()
			var exit *exec.ExitError
			if errors.As(err, &exit) {
				message = arguments[0] + " " + message
			}
			if tail := lastLines(stderr.String(), 4); tail != "" {
				message += ": " + tail
			}
			send(Event{Error: message})
		}
	}()
	return events
}

// lastLines is the last count non-empty lines of text, joined by " / ".
func lastLines(text string, count int) string {
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	if len(lines) > count {
		lines = lines[len(lines)-count:]
	}
	return strings.Join(lines, " / ")
}
