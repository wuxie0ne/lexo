//go:build !windows

package offline

import "os/exec"

func hide(*exec.Cmd) {}
