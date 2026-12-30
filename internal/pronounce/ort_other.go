//go:build !windows && !darwin

package pronounce

import "errors"

var errORTUnsupported = errors.New("当前平台不支持动态加载 ONNX Runtime")

type ortLib struct{}

func openORTLibrary(string) (*ortLib, error) { return nil, errORTUnsupported }
func (l *ortLib) symbol(string) (uintptr, error) {
	return 0, errORTUnsupported
}
func (l *ortLib) close() error                  { return nil }
func callFn(uintptr, ...uintptr) uintptr        { return 0 }
func modelPathArg(string) (uintptr, any, error) { return 0, nil, errORTUnsupported }
