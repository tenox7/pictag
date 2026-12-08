package main

import (
	"os/exec"
	"syscall"
)

// detach puts cmd in its own process group. Then Ctrl-C reaches only
// pictag, which lets cmd finish.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
}
