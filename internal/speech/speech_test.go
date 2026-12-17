package speech

import (
	"context"
	"testing"
	"time"
)

func TestSwitchAndStop(t *testing.T) {
	var p Player
	began := make(chan bool, 1)
	done := make(chan error, 1)
	go func() {
		done <- p.run(true, func(ctx context.Context) error { began <- true; <-ctx.Done(); return ctx.Err() })
	}()
	<-began
	if err := p.run(false, func(context.Context) error { return nil }); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("previous speech still running")
	}
	calls := 0
	err := p.run(true, func(context.Context) error {
		calls++
		if calls == 2 {
			p.Stop()
		}
		return nil
	})
	if err != nil || calls != 2 {
		t.Fatal(calls, err)
	}
}

func TestCloseWaitsForPlaybackAndRejectsNewRequests(t *testing.T) {
	var p Player
	started := make(chan struct{})
	stopped := make(chan struct{})
	go p.run(true, func(ctx context.Context) error {
		close(started)
		<-ctx.Done()
		close(stopped)
		return ctx.Err()
	})
	<-started
	p.Close()
	select {
	case <-stopped:
	default:
		t.Fatal("Close returned before playback finished")
	}
	if err := p.run(false, func(context.Context) error { t.Fatal("started playback after shutdown"); return nil }); err != context.Canceled {
		t.Fatal(err)
	}
}
