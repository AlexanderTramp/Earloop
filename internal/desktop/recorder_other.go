//go:build !darwin && !windows

package desktop

import (
	"context"
	"errors"
)

func startRecording(context.Context, string) (recorder, error) {
	return nil, errors.ErrUnsupported
}
