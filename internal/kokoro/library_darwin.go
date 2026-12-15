//go:build darwin

package kokoro

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/ebitengine/purego"
)

type library struct {
	handle uintptr
	deps   []uintptr
}

func openLibrary(path string) (*library, error) {
	var deps []uintptr
	// libsherpa-onnx-c-api.dylib links @rpath/libonnxruntime.dylib. Loading the
	// sibling first with RTLD_GLOBAL resolves the dependency even if its rpath
	// was rewritten or the library was relocated beside the runtime file.
	dep := filepath.Join(filepath.Dir(path), "libonnxruntime.dylib")
	if dep != path {
		if _, err := os.Stat(dep); err == nil {
			if handle, err := purego.Dlopen(dep, purego.RTLD_NOW|purego.RTLD_GLOBAL); err == nil {
				deps = append(deps, handle)
			}
		}
	}
	handle, err := purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		for _, depHandle := range deps {
			_ = purego.Dlclose(depHandle)
		}
		return nil, err
	}
	return &library{handle: handle, deps: deps}, nil
}

func (l *library) symbol(name string) (uintptr, error) {
	return purego.Dlsym(l.handle, name)
}

func (l *library) close() error {
	if l == nil {
		return nil
	}
	var err error
	if l.handle != 0 {
		err = purego.Dlclose(l.handle)
		l.handle = 0
	}
	for _, dep := range l.deps {
		if dep != 0 {
			_ = purego.Dlclose(dep)
		}
	}
	l.deps = nil
	return err
}

func registerFunc(fptr any, cfn uintptr) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("purego: %v", r)
		}
	}()
	purego.RegisterFunc(fptr, cfn)
	return nil
}
