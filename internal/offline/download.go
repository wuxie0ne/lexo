package offline

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	maxDownload       = 160 << 20
	parallelThreshold = 8 << 20
	downloadIdle      = 45 * time.Second
)

var errIntegrity = errors.New("download integrity check failed")
var errRange = errors.New("server returned an incompatible byte range")

type transfer struct {
	url     string
	written atomic.Int64
	*meter
}

type meter struct {
	received, restored atomic.Int64
}

// One sampler per file. Only bytes received during this attempt count toward speed.
func (d *meter) monitor(progress func(int64, int64)) func() {
	if progress == nil {
		return func() {}
	}
	stop, done := make(chan struct{}), make(chan struct{})
	start := time.Now()
	go func() {
		defer close(done)
		ticker := time.NewTicker(750 * time.Millisecond)
		defer ticker.Stop()
		var prev int64
		for {
			finished := false
			select {
			case <-stop:
				finished = true
			case <-ticker.C:
			}
			now, n := time.Now(), d.received.Load()
			if !finished || n != prev {
				progress(d.restored.Load()+n, int64(float64(n-prev)/now.Sub(start).Seconds()))
			}
			if finished {
				return
			}
			start, prev = now, n
		}
	}()
	return func() { close(stop); <-done }
}

// Each connection has its own idle timer so a stalled segment cannot block fallback.
func (d *transfer) get(ctx context.Context, span string, handle func(*http.Response, *time.Timer) error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, d.url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept-Encoding", "identity")
	if span != "" {
		req.Header.Set("Range", "bytes="+span)
	}
	timer := time.AfterFunc(downloadIdle, cancel)
	defer timer.Stop()
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if span != "" && (resp.StatusCode == 416 || resp.StatusCode == 400 || resp.StatusCode == 501) {
		return errRange
	}
	if resp.StatusCode != 200 && resp.StatusCode != 206 {
		return fmt.Errorf("download: %s", resp.Status)
	}
	return handle(resp, timer)
}

func (d *transfer) save(resp *http.Response, timer *time.Timer, path string, appendPart bool, limit int64) (err error) {
	if resp.ContentLength > limit {
		return errors.New("download exceeds expected size")
	}
	flags := os.O_CREATE | os.O_WRONLY
	if appendPart {
		flags |= os.O_APPEND
	} else {
		flags |= os.O_TRUNC
	}
	f, err := os.OpenFile(path, flags, 0600)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
	}()
	buf := make([]byte, 64<<10)
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			timer.Reset(downloadIdle)
			limit -= int64(n)
			if limit < 0 {
				return errors.New("download exceeds expected size")
			}
			if _, err = f.Write(buf[:n]); err != nil {
				return err
			}
			d.received.Add(int64(n))
			d.written.Add(int64(n))
		}
		if readErr == io.EOF {
			if appendPart && limit != 0 {
				return io.ErrUnexpectedEOF
			}
			return nil
		}
		if readErr != nil {
			return readErr
		}
	}
}

func (d *transfer) segment(ctx context.Context, path string, start, end, total int64) error {
	span := fmt.Sprintf("%d-%d", start, end)
	return d.get(ctx, span, func(resp *http.Response, timer *time.Timer) error {
		if resp.StatusCode != 206 || resp.Header.Get("Content-Range") != fmt.Sprintf("bytes %s/%d", span, total) {
			return errRange
		}
		return d.save(resp, timer, path, true, end-start+1)
	})
}

func (d *transfer) ranges(ctx context.Context, dir, out string, total int64, urls []string) (err error) {
	count := int64(1)
	if total >= parallelThreshold {
		count = 4
	}
	parts := make([]string, count)
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var wg sync.WaitGroup
	pool := newPool(urls)
	for i := range count {
		start, end := total*i/count, total*(i+1)/count-1
		path := filepath.Join(dir, fmt.Sprintf("%d-%d", start, end))
		parts[i] = path
		wg.Go(func() {
			if err := pool.download(ctx, d.meter, int(i), path, start, end, total); err != nil {
				cancel(err)
			}
		})
	}
	wg.Wait()
	if err := context.Cause(ctx); err != nil {
		return err
	}

	f, err := os.OpenFile(out, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
	}()
	for _, p := range parts {
		part, err := os.Open(p)
		if err != nil {
			return err
		}
		_, err = io.Copy(f, part)
		part.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func fetch(ctx context.Context, path string, r resource, progress func(int64, int64), extra ...string) error {
	if valid(path, r.Hash) {
		return nil
	}
	// Mirrors can share partial data only for the same pinned digest.
	dir := fmt.Sprintf("%s.part-%.8x", path, sha256.Sum256([]byte(r.Hash)))
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	out := filepath.Join(dir, "complete")
	defer os.Remove(out)
	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	d := &transfer{url: r.URL, meter: &meter{}}
	stop := d.monitor(progress)
	var total int64
	var err error
	urls := append([]string{r.URL}, extra...)
	if len(urls) > 1 && r.Size >= parallelThreshold && r.Size <= maxDownload {
		total = r.Size
	} else {
		err = d.get(ctx, "0-0", func(resp *http.Response, timer *time.Timer) error {
			if resp.StatusCode == 200 {
				return d.save(resp, timer, out, false, maxDownload)
			}
			size, ok := strings.CutPrefix(resp.Header.Get("Content-Range"), "bytes 0-0/")
			n, err := strconv.ParseInt(size, 10, 64)
			if !ok || err != nil || n <= 0 || n > maxDownload {
				return errRange
			}
			total = n
			return nil
		})
	}
	if err == nil && total > 0 {
		err = d.ranges(ctx, dir, out, total, urls)
	}
	stop()
	if len(urls) == 1 && errors.Is(err, errRange) && ctx.Err() == nil {
		// Some proxies accept the probe but ignore subsequent Range headers.
		d = &transfer{url: r.URL, meter: &meter{}}
		stop = d.monitor(progress)
		err = d.get(ctx, "", func(resp *http.Response, timer *time.Timer) error {
			if resp.StatusCode != 200 {
				return errRange
			}
			return d.save(resp, timer, out, false, maxDownload)
		})
		stop()
	}
	if err != nil {
		return err
	}
	if !valid(out, r.Hash) {
		os.RemoveAll(dir)
		return errIntegrity
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.Rename(out, path); err != nil {
		return err
	}
	os.RemoveAll(dir)
	return nil
}
