package desktop

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"earloop/internal/source"
)

const (
	youtubePauseKey   = "youtube-download-pause-until"
	youtubeRequestGap = 5 * time.Second
	youtubePause      = time.Hour
)

type youtubeRequests struct {
	init              sync.Once
	active            chan struct{}
	next, pausedUntil time.Time
}

func (a *app) youtubeRequestState() *youtubeRequests {
	requests := &a.youtubeRequests
	requests.init.Do(func() {
		requests.active = make(chan struct{}, 1)
		if a.store != nil {
			saved, _ := a.store.Get(youtubePauseKey)
			requests.pausedUntil, _ = time.Parse(time.RFC3339Nano, saved)
		}
	})
	return requests
}

func (a *app) beginYouTubeRequest(ctx context.Context, report func(string)) (func(error) error, error) {
	requests := a.youtubeRequestState()
	select {
	case requests.active <- struct{}{}:
	default:
		report("等待上一项 YouTube 请求…")
		select {
		case requests.active <- struct{}{}:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	release := func() { <-requests.active }
	if err := ctx.Err(); err != nil {
		release()
		return nil, err
	}
	if now := time.Now(); now.Before(requests.pausedUntil) {
		err := youtubePausedError(requests.pausedUntil)
		release()
		return nil, err
	}
	if wait := time.Until(requests.next); wait > 0 {
		report("等待 YouTube 请求间隔…")
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-ctx.Done():
			release()
			return nil, ctx.Err()
		}
	}
	return func(err error) error {
		defer release()
		finishedAt := time.Now()
		requests.next = finishedAt.Add(youtubeRequestGap)
		if errors.Is(err, source.ErrYouTubeRateLimited) {
			requests.pausedUntil = finishedAt.Add(youtubePause)
			if a.store != nil {
				if saveErr := a.store.Set(youtubePauseKey, requests.pausedUntil.Format(time.RFC3339Nano)); saveErr != nil {
					recordError(a.dataDir, "YouTube 暂停时间未保存："+saveErr.Error())
				}
			}
			return fmt.Errorf("%v。%w", youtubePausedError(requests.pausedUntil), err)
		}
		return err
	}, nil
}

// youtubePaused reports whether Earloop's local YouTube rate-limit pause is
// currently active.
func (a *app) youtubePaused() bool {
	return time.Now().Before(a.youtubeRequestState().pausedUntil)
}

// allowYouTubeRetry clears only Earloop's local pause. The next request still
// waits for the normal request gap, and another YouTube limit starts a new pause.
func (a *app) allowYouTubeRetry() {
	var clearErr error
	a.background(func() {
		requests := a.youtubeRequestState()
		requests.active <- struct{}{}
		defer func() { <-requests.active }()
		if a.store != nil {
			clearErr = a.store.Set(youtubePauseKey, "")
			if clearErr != nil {
				return
			}
		}
		requests.pausedUntil = time.Time{}
	}, func() {
		if clearErr != nil {
			a.reportError("无法解除 YouTube 请求暂停：" + clearErr.Error())
			return
		}
		a.notice = "已允许重新请求 YouTube，请再点击要下载的视频。"
	})
}

func youtubePausedError(until time.Time) error {
	return fmt.Errorf("YouTube 请求已暂停，请于 %s 后再试", until.Local().Format("01-02 15:04:05"))
}
