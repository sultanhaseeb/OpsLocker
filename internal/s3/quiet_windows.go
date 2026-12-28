package s3

import (
	"os/exec"
	"syscall"
)

// quiet keeps a console window from flashing up.
func quiet(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }
