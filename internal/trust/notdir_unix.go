//go:build !windows

package trust

import "syscall"

var errNotDir error = syscall.ENOTDIR
