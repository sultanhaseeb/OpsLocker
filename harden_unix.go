//go:build unix

package main

import "syscall"

// harden stops the system from writing memory, and so any secrets in it, to a
// core dump file when the app crashes.
func harden() { _ = syscall.Setrlimit(syscall.RLIMIT_CORE, &syscall.Rlimit{}) }
