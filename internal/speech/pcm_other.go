//go:build !windows && !darwin

package speech

import (
	"context"
	"errors"
	"io"
)

func playPCM(context.Context, io.Reader) error { return errors.New("unsupported platform") }
