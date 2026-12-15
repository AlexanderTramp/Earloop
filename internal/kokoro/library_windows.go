//go:build windows

package kokoro

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/windows"
)

type library struct {
	handle windows.Handle
	deps   []windows.Handle
}

func openLibrary(path string) (*library, error) {
	var deps []windows.Handle
	dir := filepath.Dir(path)
	// Preload the runtime DLLs from the c-api library's directory so the
	// win-x64-shared-MT-Release-lib layout works even without PATH changes.
	for _, name := range []string{"onnxruntime.dll", "onnxruntime_providers_shared.dll"} {
		dep := filepath.Join(dir, name)
		if _, err := os.Stat(dep); err != nil {
			continue
		}
		handle, err := windows.LoadLibraryEx(dep, 0, windows.LOAD_WITH_ALTERED_SEARCH_PATH)
		if err == nil {
			deps = append(deps, handle)
		}
	}
	handle, err := windows.LoadLibraryEx(path, 0, windows.LOAD_WITH_ALTERED_SEARCH_PATH)
	if err != nil {
		for _, dep := range deps {
			_ = windows.FreeLibrary(dep)
		}
		return nil, err
	}
	return &library{handle: handle, deps: deps}, nil
}

func (l *library) symbol(name string) (uintptr, error) {
	proc, err := windows.GetProcAddress(l.handle, name)
	if err != nil {
		return 0, err
	}
	if proc == 0 {
		return 0, fmt.Errorf("找不到符号 %s", name)
	}
	return proc, nil
}

func (l *library) close() error {
	if l == nil {
		return nil
	}
	var err error
	if l.handle != 0 {
		err = windows.FreeLibrary(l.handle)
		l.handle = 0
	}
	for _, dep := range l.deps {
		if dep != 0 {
			_ = windows.FreeLibrary(dep)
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
