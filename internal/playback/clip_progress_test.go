package playback

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/audio"
)

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestWaitPlaybackNotifiesOnceAfterProgress(t *testing.T) {
	var notified, polls atomic.Int32
	ctx, cancel := context.WithCancel(context.Background())
	ctx = WithAudioProgress(ctx, func() { notified.Add(1) })
	done := make(chan struct{})
	position := func() time.Duration {
		if polls.Add(1) == 1 {
			return 0
		}
		return time.Millisecond
	}
	errs := make(chan error, 1)
	go func() { errs <- waitPlayback(ctx, done, position, time.Millisecond) }()
	waitFor(t, "progress notification", func() bool { return notified.Load() == 1 })
	atNotify := polls.Load()
	time.Sleep(20 * time.Millisecond)
	if got := notified.Load(); got != 1 {
		t.Fatalf("notified %d times, want once", got)
	}
	if got := polls.Load(); got != atNotify {
		t.Fatalf("sampled position %d more times after the notification", got-atNotify)
	}
	cancel()
	select {
	case err := <-errs:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("wait returned %v, want context.Canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("wait did not return after cancel")
	}
}

func TestWaitPlaybackNoProgressNeverNotifies(t *testing.T) {
	var notified, polls atomic.Int32
	ctx, cancel := context.WithCancel(context.Background())
	ctx = WithAudioProgress(ctx, func() { notified.Add(1) })
	done := make(chan struct{})
	position := func() time.Duration {
		polls.Add(1)
		return 0
	}
	errs := make(chan error, 1)
	go func() { errs <- waitPlayback(ctx, done, position, time.Millisecond) }()
	waitFor(t, "position polling", func() bool { return polls.Load() >= 3 })
	if got := notified.Load(); got != 0 {
		t.Fatalf("notified %d times without progress", got)
	}
	cancel()
	select {
	case err := <-errs:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("wait returned %v, want context.Canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("wait did not return after cancel")
	}
	if got := notified.Load(); got != 0 {
		t.Fatalf("notified %d times after cancel without progress", got)
	}
}

func TestWaitPlaybackCancelSkipsSampling(t *testing.T) {
	var notified, polls atomic.Int32
	ctx, cancel := context.WithCancel(context.Background())
	ctx = WithAudioProgress(ctx, func() { notified.Add(1) })
	cancel()
	err := waitPlayback(ctx, make(chan struct{}), func() time.Duration {
		polls.Add(1)
		return time.Second
	}, time.Millisecond)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("wait returned %v, want context.Canceled", err)
	}
	if notified.Load() != 0 || polls.Load() != 0 {
		t.Fatalf("notified=%d polls=%d, want no work after cancel", notified.Load(), polls.Load())
	}
}

func TestWaitPlaybackEndReturnsAudioErr(t *testing.T) {
	var notified, polls atomic.Int32
	ctx := WithAudioProgress(context.Background(), func() { notified.Add(1) })
	done := make(chan struct{})
	close(done)
	err := waitPlayback(ctx, done, func() time.Duration {
		polls.Add(1)
		return time.Second
	}, time.Hour)
	if !errors.Is(err, audio.Err()) {
		t.Fatalf("wait returned %v, want audio error", err)
	}
	if notified.Load() != 0 || polls.Load() != 0 {
		t.Fatalf("notified=%d polls=%d, want none after end", notified.Load(), polls.Load())
	}
}

func TestWaitPlaybackEndAfterProgressStopsCleanly(t *testing.T) {
	var notified atomic.Int32
	ctx := WithAudioProgress(context.Background(), func() { notified.Add(1) })
	done := make(chan struct{})
	errs := make(chan error, 1)
	go func() {
		errs <- waitPlayback(ctx, done, func() time.Duration { return time.Second }, time.Millisecond)
	}()
	waitFor(t, "progress notification", func() bool { return notified.Load() == 1 })
	close(done)
	select {
	case err := <-errs:
		if !errors.Is(err, audio.Err()) {
			t.Fatalf("wait returned %v, want audio error", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("wait did not return after end")
	}
	if got := notified.Load(); got != 1 {
		t.Fatalf("notified %d times, want once", got)
	}
}

func TestWaitPlaybackUnboundDoesNotSample(t *testing.T) {
	var polls atomic.Int32
	done := make(chan struct{})
	close(done)
	err := waitPlayback(context.Background(), done, func() time.Duration {
		polls.Add(1)
		return time.Second
	}, time.Millisecond)
	if !errors.Is(err, audio.Err()) {
		t.Fatalf("wait returned %v, want audio error", err)
	}
	if got := polls.Load(); got != 0 {
		t.Fatalf("sampled position %d times without a bound notifier", got)
	}
	if got := audioProgressNotify(context.Background()); got != nil {
		t.Fatal("background context has a progress notifier")
	}
}

func TestWithAudioProgressKeepsParentCancellation(t *testing.T) {
	parent, cancel := context.WithCancel(context.Background())
	child := WithAudioProgress(parent, func() {})
	if got := audioProgressNotify(parent); got != nil {
		t.Fatal("binding leaked into the parent context")
	}
	cancel()
	select {
	case <-child.Done():
	case <-time.After(time.Second):
		t.Fatal("bound context does not follow parent cancellation")
	}
	if !errors.Is(child.Err(), context.Canceled) {
		t.Fatalf("bound context err = %v", child.Err())
	}
	if other := WithAudioProgress(parent, nil); other != parent {
		t.Fatal("a nil notifier changed the context")
	}
}
