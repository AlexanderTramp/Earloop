//go:build windows

package pronounce

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

type ortLib struct {
	handle windows.Handle
	deps   []windows.Handle
}

func openORTLibrary(path string) (*ortLib, error) {
	var deps []windows.Handle
	dir := filepath.Dir(path)
	if shared := filepath.Join(dir, "onnxruntime_providers_shared.dll"); shared != path {
		if _, err := os.Stat(shared); err == nil {
			if h, err := windows.LoadLibraryEx(shared, 0, windows.LOAD_WITH_ALTERED_SEARCH_PATH); err == nil {
				deps = append(deps, h)
			}
		}
	}
	handle, err := windows.LoadLibraryEx(path, 0, windows.LOAD_WITH_ALTERED_SEARCH_PATH)
	if err != nil {
		for _, d := range deps {
			_ = windows.FreeLibrary(d)
		}
		return nil, err
	}
	return &ortLib{handle: handle, deps: deps}, nil
}

func (l *ortLib) symbol(name string) (uintptr, error) {
	proc, err := windows.GetProcAddress(l.handle, name)
	if err != nil {
		return 0, err
	}
	if proc == 0 {
		return 0, fmt.Errorf("找不到 ONNX Runtime 符号 %s", name)
	}
	return proc, nil
}

func (l *ortLib) close() error {
	if l == nil {
		return nil
	}
	var err error
	if l.handle != 0 {
		err = windows.FreeLibrary(l.handle)
		l.handle = 0
	}
	for _, d := range l.deps {
		if d != 0 {
			_ = windows.FreeLibrary(d)
		}
	}
	l.deps = nil
	return err
}

func callFn(fn uintptr, args ...uintptr) uintptr {
	r1, _, _ := syscall.SyscallN(fn, args...)
	return r1
}

// modelPathArg returns a NUL-terminated UTF-16 path pointer for ONNX Runtime's
// Windows ORTCHAR_T (wchar_t) CreateSession parameter.
func modelPathArg(path string) (uintptr, any, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, nil, err
	}
	return uintptr(unsafe.Pointer(p)), p, nil
}
