package source

import (
	"errors"
	"io/fs"
	"strings"
	"syscall"
)

// DownloadOp names the filesystem step of a local media download that failed.
// It is deliberately a small closed set so diagnostic codes stay preset.
type DownloadOp string

const (
	DownloadOpMkdir   DownloadOp = "mkdir"
	DownloadOpCreate  DownloadOp = "create"
	DownloadOpRead    DownloadOp = "read"
	DownloadOpReceive DownloadOp = "receive"
	DownloadOpWrite   DownloadOp = "write"
	DownloadOpClose   DownloadOp = "close"
	DownloadOpRename  DownloadOp = "rename"
	DownloadOpStat    DownloadOp = "stat"
)

// DownloadErrKind is the real OS failure class when the system reported one.
type DownloadErrKind string

const (
	DownloadErrPermission DownloadErrKind = "EACCES"
	DownloadErrSpace      DownloadErrKind = "ENOSPC"
	DownloadErrReadOnly   DownloadErrKind = "EROFS"
	DownloadErrOther      DownloadErrKind = "OTHER"
)

// DownloadError keeps the original error text and unwrap chain, while naming
// the exact filesystem step and its real cause. Only the preset Op and Kind
// leave through Code, so diagnostics never include a path or raw message.
type DownloadError struct {
	Op   DownloadOp
	Kind DownloadErrKind
	Err  error
}

func (e *DownloadError) Error() string {
	if e == nil || e.Err == nil {
		return ""
	}
	return e.Err.Error()
}

func (e *DownloadError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// Code returns the stable classification code, such as DL-RENAME-EACCES.
func (e *DownloadError) Code() string {
	if e == nil {
		return ""
	}
	op := strings.ToUpper(string(e.Op))
	kind := string(e.Kind)
	if kind == "" {
		kind = string(DownloadErrOther)
	}
	return "DL-" + op + "-" + kind
}

func downloadErr(op DownloadOp, err error) error {
	if err == nil {
		return nil
	}
	var existing *DownloadError
	if errors.As(err, &existing) {
		return err
	}
	return &DownloadError{Op: op, Kind: downloadErrKind(err), Err: err}
}

func downloadErrKind(err error) DownloadErrKind {
	switch {
	case errors.Is(err, fs.ErrPermission):
		return DownloadErrPermission
	case errors.Is(err, syscall.ENOSPC), isDownloadQuota(err):
		return DownloadErrSpace
	case errors.Is(err, syscall.EROFS):
		return DownloadErrReadOnly
	}
	return DownloadErrOther
}

// DownloadErrorCode returns the stable code of a typed download failure, or ""
// when err is not one.
func DownloadErrorCode(err error) string {
	var de *DownloadError
	if errors.As(err, &de) {
		return de.Code()
	}
	return ""
}
