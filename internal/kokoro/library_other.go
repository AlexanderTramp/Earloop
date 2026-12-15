//go:build !darwin && !windows

package kokoro

import "errors"

var errUnsupportedPlatform = errors.New("当前平台不支持动态加载 Kokoro 库")

type library struct{}

func openLibrary(string) (*library, error) {
	return nil, errUnsupportedPlatform
}

func (l *library) symbol(string) (uintptr, error) {
	return 0, errUnsupportedPlatform
}

func (l *library) close() error {
	return nil
}

func registerFunc(any, uintptr) error {
	return errUnsupportedPlatform
}
