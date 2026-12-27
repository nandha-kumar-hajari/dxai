package proc

import (
	"errors"
	"os"
	"os/exec"
	"os/signal"
)

// Replace runs the program to its end and returns its exit code. Windows has
// no way to replace a process, so Ctrl-C is left for the child to handle.
func Replace(path string, args, env []string) (int, error) {
	signal.Ignore(os.Interrupt)
	cmd := exec.Command(path, args...)
	cmd.Env, cmd.Stdin, cmd.Stdout, cmd.Stderr = env, os.Stdin, os.Stdout, os.Stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), nil
	}
	if err != nil {
		return 1, err
	}
	return 0, nil
}
