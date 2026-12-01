//go:build !darwin && !windows

package desktop

import "context"

func newSpeaker() func(context.Context, string) error { return nil }
