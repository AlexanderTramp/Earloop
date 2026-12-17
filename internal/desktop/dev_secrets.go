package desktop

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/egoist/mygo"
)

// EARLOOP_DEV_FILE_KEYS=1 lets a development build keep provider keys in a
// local file instead of the system keychain. Production builds ignore it.
const devFileKeysEnv = "EARLOOP_DEV_FILE_KEYS"

const (
	devFileKeysDir  = "Earloop Dev"
	devFileKeysName = "secrets.json"
)

var (
	errDevSecretsUnsupported = errors.New("开发版密钥文件仅支持 macOS 和 POSIX 平台")
	errDevSecretsCorrupt     = errors.New("开发版密钥文件已损坏")
	errDevSecretsSymlink     = errors.New("开发版密钥文件路径不能是符号链接")
	errDevSecretsNotRegular  = errors.New("开发版密钥文件路径不是普通文件")
	errDevSecretsDirPerms    = errors.New("开发版密钥目录权限不是 0700")
	errDevSecretsFilePerms   = errors.New("开发版密钥文件权限不是 0600")
)

// devFileSecrets stores keys in <UserConfigDir>/Earloop Dev/secrets.json.
// It is separate from the learning data directory and never reads the system
// keychain.
type devFileSecrets struct {
	path string
	err  error
}

func newDevFileSecrets(configDir func() (string, error)) *devFileSecrets {
	return newDevFileSecretsForPlatform(runtime.GOOS, configDir)
}

func newDevFileSecretsForPlatform(goos string, configDir func() (string, error)) *devFileSecrets {
	if !devFileKeysSupported(goos) {
		return &devFileSecrets{err: errDevSecretsUnsupported}
	}
	base, err := configDir()
	if err != nil {
		return &devFileSecrets{err: fmt.Errorf("无法定位开发版密钥目录：%w", err)}
	}
	return &devFileSecrets{path: filepath.Join(base, devFileKeysDir, devFileKeysName)}
}

func devFileKeysSupported(goos string) bool {
	switch goos {
	case "darwin", "linux", "freebsd", "openbsd", "netbsd", "dragonfly", "solaris", "illumos", "aix":
		return true
	}
	return false
}

// keyAccounts lists the accounts present in the file without returning their
// values, so the UI can report which providers have a key from memory.
func (d *devFileSecrets) keyAccounts() (map[string]bool, error) {
	if d.err != nil {
		return nil, d.err
	}
	mu := devSecretsLock(d.path)
	mu.Lock()
	defer mu.Unlock()
	m, _, err := d.readLocked()
	if err != nil {
		return nil, err
	}
	accounts := make(map[string]bool, len(m))
	for name := range m {
		accounts[name] = true
	}
	return accounts, nil
}

// devSecretsNotice turns a key-file failure into a short message that never
// includes a stored value.
func devSecretsNotice(err error) string {
	switch {
	case errors.Is(err, errDevSecretsCorrupt):
		return "开发版密钥文件已损坏"
	case errors.Is(err, errDevSecretsDirPerms), errors.Is(err, errDevSecretsFilePerms):
		return "开发版密钥文件权限应为目录 0700、文件 0600"
	case errors.Is(err, errDevSecretsSymlink):
		return "开发版密钥文件路径不能是符号链接"
	case errors.Is(err, errDevSecretsNotRegular):
		return "开发版密钥文件路径不是普通文件"
	case errors.Is(err, errDevSecretsUnsupported):
		return "当前平台不支持开发版密钥文件"
	default:
		return "开发版密钥文件无法访问：" + err.Error()
	}
}

var devSecretsLocks sync.Map // path -> *sync.Mutex

func devSecretsLock(path string) *sync.Mutex {
	v, _ := devSecretsLocks.LoadOrStore(path, &sync.Mutex{})
	return v.(*sync.Mutex)
}

func (d *devFileSecrets) dir() string { return filepath.Dir(d.path) }

func (d *devFileSecrets) checkDir() error {
	info, err := os.Lstat(d.dir())
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("无法检查开发版密钥目录：%w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return errDevSecretsSymlink
	}
	if !info.IsDir() {
		return errDevSecretsNotRegular
	}
	if info.Mode().Perm() != 0700 {
		return errDevSecretsDirPerms
	}
	return nil
}

func (d *devFileSecrets) ensureDir() error {
	if err := d.checkDir(); err != nil {
		return err
	}
	if err := os.MkdirAll(d.dir(), 0700); err != nil {
		return fmt.Errorf("无法创建开发版密钥目录：%w", err)
	}
	return d.checkDir()
}

// readLocked returns the map and whether the file exists. A missing file is an
// empty store; a damaged or unsafe file is an error and is left untouched.
func (d *devFileSecrets) readLocked() (map[string][]byte, bool, error) {
	if err := d.checkDir(); err != nil {
		return nil, false, err
	}
	info, err := os.Lstat(d.path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string][]byte{}, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("无法检查开发版密钥文件：%w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, false, errDevSecretsSymlink
	}
	if !info.Mode().IsRegular() {
		return nil, false, errDevSecretsNotRegular
	}
	if info.Mode().Perm() != 0600 {
		return nil, false, errDevSecretsFilePerms
	}
	f, err := openSecretNoFollow(d.path)
	if err != nil {
		return nil, false, fmt.Errorf("无法打开开发版密钥文件：%w", err)
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil {
		return nil, false, fmt.Errorf("无法检查开发版密钥文件：%w", err)
	}
	if !opened.Mode().IsRegular() {
		return nil, false, errDevSecretsNotRegular
	}
	if opened.Mode().Perm() != 0600 {
		return nil, false, errDevSecretsFilePerms
	}
	if !os.SameFile(info, opened) {
		return nil, false, errDevSecretsSymlink
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, false, fmt.Errorf("无法读取开发版密钥文件：%w", err)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, true, errDevSecretsCorrupt
	}
	var m map[string][]byte
	if err := json.Unmarshal(data, &m); err != nil || m == nil {
		return nil, true, errDevSecretsCorrupt
	}
	return m, true, nil
}

func (d *devFileSecrets) writeLocked(m map[string][]byte) error {
	if err := d.ensureDir(); err != nil {
		return err
	}
	if info, err := os.Lstat(d.path); err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return errDevSecretsSymlink
		}
		if !info.Mode().IsRegular() {
			return errDevSecretsNotRegular
		}
		if info.Mode().Perm() != 0600 {
			return errDevSecretsFilePerms
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("无法检查开发版密钥文件：%w", err)
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return fmt.Errorf("无法编码开发版密钥文件：%w", err)
	}
	data = append(data, '\n')
	tmp, err := os.CreateTemp(d.dir(), ".secrets-*.tmp")
	if err != nil {
		return fmt.Errorf("无法创建开发版密钥临时文件：%w", err)
	}
	name := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(name)
		}
	}()
	if err := tmp.Chmod(0600); err != nil {
		_ = tmp.Close()
		return errDevSecretsFilePerms
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("无法写入开发版密钥临时文件：%w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("无法同步开发版密钥临时文件：%w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("无法关闭开发版密钥临时文件：%w", err)
	}
	if err := os.Rename(name, d.path); err != nil {
		return fmt.Errorf("无法替换开发版密钥文件：%w", err)
	}
	cleanup = false
	return nil
}

// Get returns the key stored under name, or mygo.ErrSecretNotFound.
func (d *devFileSecrets) Get(name string) ([]byte, error) {
	if d.err != nil {
		return nil, d.err
	}
	mu := devSecretsLock(d.path)
	mu.Lock()
	defer mu.Unlock()
	m, _, err := d.readLocked()
	if err != nil {
		return nil, err
	}
	value, ok := m[name]
	if !ok {
		return nil, mygo.ErrSecretNotFound
	}
	return append([]byte(nil), value...), nil
}

// Set reads, updates and atomically replaces the file under a lock. A damaged
// file is never overwritten.
func (d *devFileSecrets) Set(name string, value []byte) error {
	if d.err != nil {
		return d.err
	}
	mu := devSecretsLock(d.path)
	mu.Lock()
	defer mu.Unlock()
	m, _, err := d.readLocked()
	if err != nil {
		return err
	}
	m[name] = append([]byte(nil), value...)
	return d.writeLocked(m)
}

// Delete removes one key without touching the others.
func (d *devFileSecrets) Delete(name string) error {
	if d.err != nil {
		return d.err
	}
	mu := devSecretsLock(d.path)
	mu.Lock()
	defer mu.Unlock()
	m, exists, err := d.readLocked()
	if err != nil {
		return err
	}
	if !exists {
		return nil
	}
	if _, ok := m[name]; !ok {
		return nil
	}
	delete(m, name)
	return d.writeLocked(m)
}

var _ secretStore = (*devFileSecrets)(nil)
