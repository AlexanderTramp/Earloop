package desktop

import (
	"os"
	"path/filepath"

	"earloop/internal/library"
)

const (
	dataDirName   = "Earloop"
	legacyDirName = "MyGoEnglishLearning" // what the app was called before Earloop
)

// DefaultDataDir is where learning records and settings live under base (the
// user's config directory). A folder left by the app's earlier name is renamed
// on first use, so nothing is lost; if it cannot be renamed it is used as is.
func DefaultDataDir(base string) string {
	current, legacy := filepath.Join(base, dataDirName), filepath.Join(base, legacyDirName)
	if _, err := os.Stat(current); err == nil {
		return current
	}
	if _, err := os.Stat(legacy); err != nil {
		return current
	}
	if err := os.Rename(legacy, current); err != nil {
		return legacy
	}
	return current
}

// RebaseLegacyMedia fixes the media paths of episodes that were downloaded
// while the data folder had its old name. It does nothing while the old
// folder still exists, because the paths are right then.
func RebaseLegacyMedia(store *library.Store, dataDir string) error {
	sep := string(filepath.Separator)
	from := filepath.Join(filepath.Dir(dataDir), legacyDirName, "media")
	if _, err := os.Stat(from); err == nil {
		return nil
	}
	return store.RebaseMedia(from+sep, filepath.Join(dataDir, "media")+sep)
}
