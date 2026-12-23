package dict

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"io"
	"os"
	"sync"
)

var extMu sync.Mutex

// LoadExtensionFile reads the optional ECDICT extended pack (gzip JSON) and
// makes it available to Lookup whenever the core dictionary has no entry.
// Loading a new pack replaces the previous one; an empty or malformed file
// leaves the current state alone.
func LoadExtensionFile(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	zr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return err
	}
	body, err := io.ReadAll(zr)
	closeErr := zr.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	var parsed struct {
		V     int                `json:"v"`
		Words map[string]rawWord `json:"entries"`
		Forms map[string]string  `json:"inflections"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return err
	}
	if parsed.V != 1 || len(parsed.Words) == 0 {
		return errors.New("扩展词库格式无效")
	}
	d, err := Load()
	if err != nil {
		return err
	}
	extMu.Lock()
	defer extMu.Unlock()
	d.ext.Store(&extension{words: parsed.Words, forms: parsed.Forms})
	return nil
}

// ExtensionReady reports whether the extended pack is loaded.
func ExtensionReady() bool {
	d := shared.Load()
	return d != nil && d.ext.Load() != nil
}

// UnloadExtension drops the extended pack, returning lookups to the core
// dictionary. The loaded pack can be readded with LoadExtensionFile.
func UnloadExtension() {
	if d := shared.Load(); d != nil {
		d.ext.Store(nil)
	}
}
