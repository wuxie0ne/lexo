//go:build !windows

package speech

import "os/exec"

func configureSpeechProcess(*exec.Cmd) {}
