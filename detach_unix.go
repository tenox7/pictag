//go:build unix

package main

import (
	"os/exec"
	"syscall"
)

// detach puts cmd in its own process group. Then Ctrl-C and a hang-up of
// the terminal reach only pictag, which lets cmd finish.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}
