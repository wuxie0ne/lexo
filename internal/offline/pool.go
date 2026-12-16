package offline

import (
	"context"
	"os"
	"sync"
	"time"
)

// A pool lives for one file. Each worker owns its part until completion,
// including across source switches. Only the initial file length is restored.
type sourcePool struct {
	mu    sync.Mutex
	urls  []string
	rates []float64
}

func newPool(urls []string) *sourcePool {
	return &sourcePool{urls: urls, rates: make([]float64, len(urls))}
}

func (p *sourcePool) best(tried []bool) (int, float64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	best, rate := -1, -1.0
	for i, v := range p.rates {
		if !tried[i] && v > rate {
			best, rate = i, v
		}
	}
	return best, rate
}

func (p *sourcePool) record(i int, rate float64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.rates[i] = rate
}

func (p *sourcePool) download(ctx context.Context, m *meter, index int, path string, start, end, total int64) error {
	if info, err := os.Stat(path); err == nil {
		if info.Size() > end-start+1 {
			if err := os.Remove(path); err != nil {
				return err
			}
		} else {
			start += info.Size()
			m.restored.Add(info.Size())
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	if start > end {
		return nil
	}
	tried := make([]bool, len(p.urls))
	source := index % len(p.urls)
	for {
		tried[source] = true
		d := &transfer{url: p.urls[source], meter: m}
		err := p.attempt(ctx, d, source, tried, path, start, end, total)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err == nil {
			return nil
		}
		start += d.written.Load()
		source, _ = p.best(tried)
		if source < 0 || start > end {
			return err
		}
	}
}

func (p *sourcePool) attempt(ctx context.Context, d *transfer, source int, tried []bool, path string, start, end, total int64) error {
	if next, _ := p.best(tried); next < 0 {
		return d.segment(ctx, path, start, end, total)
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	began := time.Now()
	result := make(chan error, 1)
	go func() { result <- d.segment(ctx, path, start, end, total) }()
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	for {
		select {
		case err := <-result:
			rate := float64(d.written.Load()) / time.Since(began).Seconds()
			if err != nil {
				rate = -1
			}
			p.record(source, rate)
			return err
		case <-tick.C:
			n := d.written.Load()
			elapsed := time.Since(began)
			rate := float64(n) / elapsed.Seconds()
			p.record(source, rate)
			_, fastest := p.best(tried)
			// Allow for connection setup and avoid switching near the end of a part.
			if (n == 0 && elapsed >= 10*time.Second) || (elapsed >= 6*time.Second && fastest > 3*rate && float64(end-start+1-n) > 5*rate) {
				cancel()
				return <-result
			}
		}
	}
}
