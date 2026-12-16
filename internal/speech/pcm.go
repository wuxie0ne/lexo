//go:build windows || darwin

package speech

import (
	"context"
	"github.com/ebitengine/oto/v3"
	"io"
	"sync"
	"time"
)

var audio = sync.OnceValues(func() (*oto.Context, error) {
	c, ready, err := oto.NewContext(&oto.NewContextOptions{SampleRate: 24000, ChannelCount: 1, Format: oto.FormatSignedInt16LE})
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
	p.SetBufferSize(4800)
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
