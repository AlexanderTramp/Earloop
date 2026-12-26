package tools

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

const (
	modelConnections   = 4
	modelStallTimeout  = 30 * time.Second
	modelPartMaxTries  = 3
)

var (
	errRangeUnsupported = errors.New("下载源不支持分片，改为单连接下载")
	errInvalidRange     = errors.New("下载源返回了无效的分片范围")
	errSourceTimeout    = errors.New("下载源响应超时")
	modelRetryDelay     = func(attempt int) time.Duration {
		return time.Duration(attempt) * 750 * time.Millisecond
	}
)

type modelSource struct {
	url    string
	size   int64
	ranges bool
	speed  float64
	err    error
}

func reportDownload(progress Progress, label string, done, total int64) {
	if progress != nil {
		progress(label, done, total)
	}
}

// Probe bounded samples concurrently; slow mirrors never hold up the chooser.
func (m *Manager) modelSources(ctx context.Context, urls []string) []modelSource {
	sources := make([]modelSource, len(urls))
	var wg sync.WaitGroup
	for i, raw := range urls {
		wg.Go(func() {
			sources[i] = m.probeModel(ctx, raw, 3*time.Second)
		})
	}
	wg.Wait()
	sort.SliceStable(sources, func(i, j int) bool {
		if (sources[i].err == nil) != (sources[j].err == nil) {
			return sources[i].err == nil
		}
		return sources[i].speed > sources[j].speed
	})
	return sources
}

func (m *Manager) probeModel(ctx context.Context, raw string, timeout time.Duration) modelSource {
	s := modelSource{url: raw}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	started := time.Now()
	resp, err := m.modelRequest(reqCtx, raw, "bytes=0-262143")
	if err == nil {
		defer resp.Body.Close()
		s.size = resp.ContentLength
		if resp.StatusCode == http.StatusPartialContent {
			var start, end int64
			_, err = fmt.Sscanf(resp.Header.Get("Content-Range"), "bytes %d-%d/%d", &start, &end, &s.size)
			s.ranges = err == nil && s.size > 0 && start == 0 && end == min(int64(262143), s.size-1)
			if !s.ranges {
				err = errInvalidRange
			}
		} else if resp.StatusCode != http.StatusOK {
			err = fmt.Errorf("下载源返回 HTTP %d", resp.StatusCode)
		}
		if err == nil {
			n, readErr := io.Copy(io.Discard, io.LimitReader(resp.Body, 256<<10))
			s.speed = float64(n) / time.Since(started).Seconds()
			if n == 0 {
				err = readErr
			}
		}
	}
	if err != nil && ctx.Err() == nil && errors.Is(reqCtx.Err(), context.DeadlineExceeded) {
		err = errSourceTimeout
	}
	s.err = err
	return s
}

func (m *Manager) modelRequest(ctx context.Context, raw, byteRange string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Earloop/0.1")
	req.Header.Set("Accept-Encoding", "identity")
	if byteRange != "" {
		req.Header.Set("Range", byteRange)
	}
	return m.HTTP.Do(req)
}

// Cache parts by pinned checksum and size, allowing resumes across launches
// and mirrors. Only a completely verified file is passed to the installer.
func (m *Manager) fetchModel(ctx context.Context, a Asset, want string, dst *os.File, progress Progress) error {
	reportDownload(progress, "正在测速下载源…", -1, 0)
	var lastErr error
	for _, source := range m.modelSources(ctx, a.URLs) {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if source.err != nil {
			// Retry a slow connection with the normal download deadline so
			// a slow handshake does not disable parallel transfers/resume.
			source = m.probeModel(ctx, source.url, 20*time.Second)
			if source.err != nil {
				lastErr = source.err
				continue
			}
		}
		cache := filepath.Join(m.Dir, "downloads", fmt.Sprintf("%s-%d", want, source.size))
		paths, err := m.modelParts(ctx, source, cache, progress)
		if errors.Is(err, errRangeUnsupported) {
			source.ranges = false
			paths, err = m.modelParts(ctx, source, cache, progress)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err == nil {
			reportDownload(progress, "正在校验模型文件…", -1, 0)
			if _, err = dst.Seek(0, io.SeekStart); err == nil {
				err = dst.Truncate(0)
			}
			hash := sha256.New()
			for _, path := range paths {
				if ctx.Err() != nil {
					err = ctx.Err()
				}
				if err != nil {
					break
				}
				var file *os.File
				if file, err = os.Open(path); err == nil {
					_, err = io.Copy(io.MultiWriter(dst, hash), file)
					file.Close()
				}
			}
			if err == nil && hex.EncodeToString(hash.Sum(nil)) != want {
				err = errors.New("校验失败：模型文件的 SHA-256 与预期不符")
				os.RemoveAll(cache)
			}
			if err == nil {
				err = ctx.Err()
			}
			if err == nil {
				os.RemoveAll(cache)
				return nil
			}
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = errors.New("没有可用的模型下载源")
	}
	return lastErr
}

func (m *Manager) modelParts(ctx context.Context, source modelSource, cache string, progress Progress) ([]string, error) {
	if err := os.MkdirAll(cache, 0o700); err != nil {
		return nil, err
	}
	count := 1
	if source.ranges && source.size >= 1<<20 {
		count = modelConnections
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	paths, offsets := make([]string, count), make([]int64, count)
	var done int64
	for i := range count {
		paths[i] = filepath.Join(cache, fmt.Sprintf("%d-%d.part", count, i))
		if info, err := os.Stat(paths[i]); source.ranges && err == nil {
			offsets[i] = info.Size()
			if offsets[i] > source.size*int64(i+1)/int64(count)-source.size*int64(i)/int64(count) {
				offsets[i] = 0
			}
		}
		done += offsets[i]
	}
	host, _ := url.Parse(source.url)
	label := "下载源：" + host.Host
	reportDownload(progress, label, done, source.size)
	var mu sync.Mutex
	advance := func(n int64) {
		mu.Lock()
		defer mu.Unlock()
		done += n
		reportDownload(progress, label, done, source.size)
	}
	var wg sync.WaitGroup
	var firstErr error
	for i := range count {
		wg.Go(func() {
			start, end := source.size*int64(i)/int64(count), source.size*int64(i+1)/int64(count)-1
			err := m.modelPart(ctx, source, paths[i], start, end, offsets[i], advance)
			if err != nil {
				mu.Lock()
				if firstErr == nil {
					firstErr = err
					cancel()
				}
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	return paths, firstErr
}

func (m *Manager) modelPart(ctx context.Context, source modelSource, path string, start, end, offset int64, advance func(int64)) error {
	if source.ranges && offset == end-start+1 {
		return nil
	}
	var lastErr error
	for attempt := 1; attempt <= modelPartMaxTries; attempt++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if attempt > 1 {
			timer := time.NewTimer(modelRetryDelay(attempt - 1))
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
		}
		nextOffset, err := m.modelPartOnce(ctx, source, path, start, end, offset, advance)
		if err == nil {
			return nil
		}
		if ctx.Err() != nil || !shouldRetryModelPart(err) {
			return err
		}
		if source.ranges {
			offset = nextOffset
		}
		lastErr = err
	}
	return lastErr
}

type fatalModelStatusError struct{ code int }

func (e fatalModelStatusError) Error() string {
	return fmt.Sprintf("下载源返回 HTTP %d", e.code)
}

func shouldRetryModelPart(err error) bool {
	if errors.Is(err, errRangeUnsupported) || errors.Is(err, errInvalidRange) {
		return false
	}
	var status fatalModelStatusError
	if errors.As(err, &status) {
		return status.code == http.StatusTooManyRequests || status.code >= 500
	}
	return true
}

func (m *Manager) modelPartOnce(ctx context.Context, source modelSource, path string, start, end, offset int64, advance func(int64)) (int64, error) {
	if source.ranges && offset == end-start+1 {
		return offset, nil
	}
	parent := ctx
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	timer := time.AfterFunc(modelStallTimeout, cancel)
	defer timer.Stop()
	byteRange := ""
	if source.ranges {
		byteRange = fmt.Sprintf("bytes=%d-%d", start+offset, end)
	}
	resp, err := m.modelRequest(ctx, source.url, byteRange)
	if err != nil {
		if parent.Err() == nil && ctx.Err() != nil {
			return offset, errSourceTimeout
		}
		return offset, err
	}
	defer resp.Body.Close()
	if source.ranges {
		if resp.StatusCode == http.StatusOK {
			return offset, errRangeUnsupported
		}
		var gotStart, gotEnd, total int64
		if _, err := fmt.Sscanf(resp.Header.Get("Content-Range"), "bytes %d-%d/%d", &gotStart, &gotEnd, &total); err != nil || resp.StatusCode != http.StatusPartialContent || gotStart != start+offset || gotEnd != end || total != source.size {
			if resp.StatusCode != http.StatusPartialContent && resp.StatusCode != http.StatusOK {
				return offset, fatalModelStatusError{code: resp.StatusCode}
			}
			return offset, errInvalidRange
		}
	} else if resp.StatusCode != http.StatusOK {
		return offset, fatalModelStatusError{code: resp.StatusCode}
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return offset, err
	}
	defer file.Close()
	if !source.ranges {
		offset = 0
	}
	if err = file.Truncate(offset); err != nil {
		return offset, err
	}
	if _, err = file.Seek(offset, io.SeekStart); err != nil {
		return offset, err
	}
	reader := io.Reader(resp.Body)
	if source.size > 0 {
		reader = io.LimitReader(reader, end-start+1-offset)
	}
	buf := make([]byte, 64<<10)
	for {
		if parent.Err() != nil {
			return offset, parent.Err()
		}
		n, readErr := reader.Read(buf)
		if n > 0 {
			timer.Reset(modelStallTimeout)
			written, err := file.Write(buf[:n])
			advance(int64(written))
			offset += int64(written)
			if err != nil {
				return offset, err
			}
		}
		if readErr == io.EOF {
			if source.size > 0 && offset != end-start+1 {
				return offset, io.ErrUnexpectedEOF
			}
			return offset, file.Close()
		}
		if readErr != nil {
			if parent.Err() == nil && ctx.Err() != nil {
				return offset, errSourceTimeout
			}
			return offset, readErr
		}
	}
}
