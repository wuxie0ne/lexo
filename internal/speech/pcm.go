//go:build windows || darwin

package speech

import (
	"bytes"
	"context"
	"io"
	"runtime"
	"sync"
	"time"

	"github.com/ebitengine/oto/v3"
)

var audio = sync.OnceValues(func() (*oto.Context, error) {
	opts := oto.NewContextOptions{SampleRate: 24000, ChannelCount: 1, Format: oto.FormatSignedInt16LE}
	if runtime.GOOS == "darwin" {
		// Oto divides this queue into four blocks. Its default 3072-frame
		// block at 24 kHz would drain more than our 100 ms streaming buffer.
		opts.BufferSize = 80 * time.Millisecond
	}
	c, ready, err := oto.NewContext(&opts)
	if err != nil {
		return nil, err
	}
	<-ready
	return c, nil
})

func playPCM(ctx context.Context, r io.Reader) error {
	c, err := audio()
	if err != nil {
		return err
	}
	p := c.NewPlayer(r)
	defer p.Close()
	// Keep Oto's 500 ms prefetch for fully synthesized audio on macOS.
	if _, buffered := r.(*bytes.Reader); runtime.GOOS != "darwin" || !buffered {
		p.SetBufferSize(4800)
	}
	p.Play()
	ticker := time.NewTicker(15 * time.Millisecond)
	defer ticker.Stop()
	for p.IsPlaying() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
	return p.Err()
}
