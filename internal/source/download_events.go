package source

import "context"

// DownloadPhase names one confirmed stage of the local save path. Events hold
// only a fixed phase and an optional typed error, never paths, URLs or names.
type DownloadPhase string

const (
	DownloadPhaseCache     DownloadPhase = "cache"
	DownloadPhaseDirectory DownloadPhase = "directory"
	DownloadPhaseFile      DownloadPhase = "file"
	DownloadPhaseReceive   DownloadPhase = "receive"
	DownloadPhaseClose     DownloadPhase = "close"
	DownloadPhaseSaved     DownloadPhase = "saved"
)

// DownloadEvent reports one download stage. Err is only non-nil when that
// stage failed.
type DownloadEvent struct {
	Phase DownloadPhase
	Err   error
}

type downloadEventKey struct{}

// WithDownloadEvents attaches an optional observer to ctx. A nil callback
// leaves the context unchanged.
func WithDownloadEvents(ctx context.Context, fn func(DownloadEvent)) context.Context {
	if ctx == nil || fn == nil {
		return ctx
	}
	return context.WithValue(ctx, downloadEventKey{}, fn)
}

func emitDownloadEvent(ctx context.Context, phase DownloadPhase, err error) {
	if ctx == nil {
		return
	}
	fn, _ := ctx.Value(downloadEventKey{}).(func(DownloadEvent))
	if fn != nil {
		fn(DownloadEvent{Phase: phase, Err: err})
	}
}
