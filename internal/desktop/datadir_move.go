package desktop

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"earloop/internal/library"
)

// locationFile names the file that says where the data folder is. It stays in
// the default folder, whatever the data folder is, so that it is always found.
const locationFile = "location.json"

// dataLocation is the learner's choice of data folder.
type dataLocation struct {
	// Dir is the chosen data folder; empty means the default one.
	Dir string `json:"dir,omitempty"`
	// MoveFrom is the folder whose content moves to Dir at the next start,
	// before anything opens the data.
	MoveFrom string `json:"moveFrom,omitempty"`
	// Failure says why the last move did not happen, until it is shown.
	Failure string `json:"failure,omitempty"`
}

func locationPath(base string) string { return filepath.Join(base, dataDirName, locationFile) }

func readLocation(base string) dataLocation {
	var loc dataLocation
	if data, err := os.ReadFile(locationPath(base)); err == nil {
		_ = json.Unmarshal(data, &loc)
	}
	return loc
}

func writeLocation(base string, loc dataLocation) error {
	if err := os.MkdirAll(filepath.Dir(locationPath(base)), 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(loc)
	if err != nil {
		return err
	}
	return os.WriteFile(locationPath(base), data, 0o600)
}

// ResolveDataDir is the data folder the app uses: the one the learner chose,
// else the default one under base (the user's config directory).
func ResolveDataDir(base string) string {
	if dir := readLocation(base).Dir; dir != "" {
		return dir
	}
	return DefaultDataDir(base)
}

// TakeMoveFailure returns why the last move of the data folder failed, once.
func TakeMoveFailure(base string) string {
	loc := readLocation(base)
	if loc.Failure == "" {
		return ""
	}
	failure := loc.Failure
	loc.Failure = ""
	_ = writeLocation(base, loc)
	return failure
}

// CheckNewDataDir says why dir cannot become the data folder in place of
// current, or returns nil. It must be a folder of its own that is empty, or
// does not exist yet, and neither folder may be inside the other.
func CheckNewDataDir(current, dir string) error {
	if !filepath.IsAbs(dir) {
		return errors.New("请选择一个完整路径的文件夹")
	}
	dir = filepath.Clean(dir)
	switch {
	case dir == filepath.Clean(current):
		return errors.New("这已经是当前的数据目录")
	case within(current, dir) || within(dir, current):
		return errors.New("新的数据目录不能放在当前数据目录里面，也不能包含它")
	}
	entries, err := os.ReadDir(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		err = os.MkdirAll(dir, 0o700)
	case err == nil:
		for _, e := range entries {
			if e.Name() != locationFile && e.Name() != ".DS_Store" {
				return errors.New("所选文件夹不是空的，请选择或新建一个空文件夹")
			}
		}
	}
	if err != nil {
		return err
	}
	probe, err := os.CreateTemp(dir, ".earloop-write-*")
	if err != nil {
		return errors.New("所选文件夹不能写入：" + err.Error())
	}
	probe.Close()
	return os.Remove(probe.Name())
}

// within reports whether path is inside dir.
func within(path, dir string) bool {
	rel, err := filepath.Rel(filepath.Clean(dir), filepath.Clean(path))
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// ScheduleMove records that the data folder current moves to dir at the next
// start. Nothing is moved now, because the library is open.
func ScheduleMove(base, current, dir string) error {
	if err := CheckNewDataDir(current, dir); err != nil {
		return err
	}
	return writeLocation(base, dataLocation{Dir: filepath.Clean(dir), MoveFrom: current})
}

// CancelMove drops a move that was scheduled and has not happened.
func CancelMove(base, current string) error {
	loc := readLocation(base)
	loc.MoveFrom, loc.Dir = "", ""
	if current != DefaultDataDir(base) {
		loc.Dir = current
	}
	return writeLocation(base, loc)
}

// PendingMove returns the folder the data is going to, or "".
func PendingMove(base string) string {
	if loc := readLocation(base); loc.MoveFrom != "" {
		return loc.Dir
	}
	return ""
}

// ApplyPendingMove carries out a scheduled move, before the library is opened:
// every entry of the old folder goes to the new one, and the media paths in the
// library are pointed at it. It is a rename where both are on one disk and a
// copy followed by a delete otherwise. When it fails, what was moved goes
// back, the old folder stays the data folder, and TakeMoveFailure says why.
func ApplyPendingMove(base string) error {
	loc := readLocation(base)
	if loc.MoveFrom == "" {
		return nil
	}
	from, to := loc.MoveFrom, loc.Dir
	if to == "" || filepath.Clean(from) == filepath.Clean(to) {
		loc.MoveFrom = ""
		return writeLocation(base, loc)
	}
	if err := moveData(base, from, to); err != nil {
		loc.Dir, loc.MoveFrom = "", ""
		if from != DefaultDataDir(base) {
			loc.Dir = from
		}
		loc.Failure = "数据目录没有迁移，仍在原位置：" + err.Error()
		if werr := writeLocation(base, loc); werr != nil {
			return werr
		}
		return err
	}
	loc.MoveFrom = ""
	return writeLocation(base, loc)
}

// moveData moves the entries of from to to, and fixes the library's media
// paths. A failure puts the moved entries back.
func moveData(base, from, to string) error {
	entries, err := os.ReadDir(from)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(to, 0o700); err != nil {
		return err
	}
	var moved []string
	for _, e := range entries {
		if e.Name() == locationFile && filepath.Clean(from) == filepath.Join(base, dataDirName) {
			continue // it stays where it is always looked for
		}
		if err := moveEntry(filepath.Join(from, e.Name()), filepath.Join(to, e.Name())); err != nil {
			for _, name := range moved {
				_ = moveEntry(filepath.Join(to, name), filepath.Join(from, name))
			}
			return err
		}
		moved = append(moved, e.Name())
	}
	return rebaseMoved(from, to)
}

// rebaseMoved points the media paths of the library in to at its new place.
func rebaseMoved(from, to string) error {
	path := filepath.Join(to, "library.sqlite")
	if _, err := os.Stat(path); err != nil {
		return nil
	}
	store, err := library.Open(path)
	if err != nil {
		return err
	}
	defer store.Close()
	sep := string(filepath.Separator)
	return store.RebaseMedia(filepath.Join(from, "media")+sep, filepath.Join(to, "media")+sep)
}

// moveEntry renames src to dst, or copies it and deletes it when they are on
// different disks. It never replaces something that is at dst.
func moveEntry(src, dst string) error {
	if _, err := os.Lstat(dst); err == nil {
		return fmt.Errorf("%s 已经存在，不覆盖", dst)
	}
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	if err := copyTree(src, dst); err != nil {
		_ = os.RemoveAll(dst)
		return err
	}
	return os.RemoveAll(src)
}

func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		info, err := d.Info()
		if err != nil {
			return err
		}
		switch {
		case d.IsDir():
			return os.MkdirAll(target, 0o700)
		case info.Mode().IsRegular():
			return copyFile(path, target, info.Mode().Perm())
		default:
			return fmt.Errorf("不能迁移 %s：不是普通文件", path)
		}
	})
}

func copyFile(src, dst string, mode fs.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
