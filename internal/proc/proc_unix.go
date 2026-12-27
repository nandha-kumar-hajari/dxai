//go:build !windows

package proc

import "syscall"

// Replace turns this process into the given program, so signals, the terminal
// and the exit code all belong to it. It only returns on failure.
func Replace(path string, args, env []string) (int, error) {
	return 1, syscall.Exec(path, append([]string{path}, args...), env)
}
