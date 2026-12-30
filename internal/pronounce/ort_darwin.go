//go:build darwin

package pronounce

import (
	"unsafe"

	"github.com/ebitengine/purego"
)

type ortLib struct {
	handle uintptr
}

func openORTLibrary(path string) (*ortLib, error) {
	handle, err := purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return nil, err
	}
	return &ortLib{handle: handle}, nil
}

func (l *ortLib) symbol(name string) (uintptr, error) {
	return purego.Dlsym(l.handle, name)
}

func (l *ortLib) close() error {
	if l == nil || l.handle == 0 {
		return nil
	}
	err := purego.Dlclose(l.handle)
	l.handle = 0
	return err
}

func callFn(fn uintptr, args ...uintptr) uintptr {
	r1, _, _ := purego.SyscallN(fn, args...)
	return r1
}

// modelPathArg returns a NUL-terminated UTF-8 path pointer for macOS ORTCHAR_T.
func modelPathArg(path string) (uintptr, any, error) {
	b := append([]byte(path), 0)
	return uintptr(unsafe.Pointer(&b[0])), b, nil
}
