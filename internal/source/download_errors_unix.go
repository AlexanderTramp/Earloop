//go:build !windows

package source

import (
	"errors"
	"syscall"
)

func isDownloadQuota(err error) bool {
	return errors.Is(err, syscall.EDQUOT)
}
