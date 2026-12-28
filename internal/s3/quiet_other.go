//go:build !windows

package s3

import "os/exec"

func quiet(*exec.Cmd) {}
