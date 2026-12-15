package tools

import (
	"archive/tar"
	"compress/bzip2"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// safeTarBz2Join refuses paths that would leave dir in a bzip2 tarball,
// including absolute paths, traversal segments and Windows separators.
func safeTarBz2Join(dir, name string) (string, error) {
	name = strings.ReplaceAll(name, "\\", "/")
	if name == "" || strings.ContainsRune(name, 0) || strings.HasPrefix(name, "/") || len(name) >= 2 && name[1] == ':' {
		return "", fmt.Errorf("压缩包包含不安全的路径：%s", name)
	}
	for _, part := range strings.Split(name, "/") {
		if part == ".." {
			return "", fmt.Errorf("压缩包包含不安全的路径：%s", name)
		}
	}
	if filepath.IsAbs(filepath.FromSlash(name)) || filepath.VolumeName(filepath.FromSlash(name)) != "" {
		return "", fmt.Errorf("压缩包包含不安全的路径：%s", name)
	}
	p := filepath.Join(dir, filepath.FromSlash(name))
	rel, err := filepath.Rel(dir, p)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("压缩包包含不安全的路径：%s", name)
	}
	return p, nil
}

// verifyRequired checks the optional resources declared beside an asset entry.
func verifyRequired(dir string, a Asset) bool {
	for _, required := range a.Required {
		p, err := safeTarBz2Join(dir, required)
		if err != nil {
			return false
		}
		info, err := os.Stat(p)
		if err != nil {
			return false
		}
		if info.IsDir() {
			entries, err := os.ReadDir(p)
			if err != nil || len(entries) == 0 {
				return false
			}
			continue
		}
		if !info.Mode().IsRegular() || info.Size() <= 0 {
			return false
		}
	}
	return true
}

// verifyAssetDir reports whether an asset staging directory holds its entry
// file and every required resource beside it.
func verifyAssetDir(dir string, a Asset) bool {
	entry, err := safeTarBz2Join(dir, a.Entry)
	if err != nil {
		return false
	}
	info, err := os.Stat(entry)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 {
		return false
	}
	return verifyRequired(dir, a)
}

// replaceDir swaps a fully staged directory into place, keeping the previous
// copy until the new one is in place. Only TarBz2 installs use it.
func replaceDir(staging, target string) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return err
	}
	backup := target + ".old"
	if err := os.RemoveAll(backup); err != nil {
		return err
	}
	hadTarget := false
	if _, err := os.Lstat(target); err == nil {
		hadTarget = true
		if err := os.Rename(target, backup); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Rename(staging, target); err != nil {
		if hadTarget {
			_ = os.Rename(backup, target)
		}
		return err
	}
	return os.RemoveAll(backup)
}

func extractTarBz2Context(ctx context.Context, archive, dir string, progress Progress) error {
	if ctx == nil {
		ctx = context.Background()
	}
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	reader := &archiveProgressReader{r: f, total: info.Size(), progress: progress, label: "正在解压模型…"}
	bz := bzip2.NewReader(reader)
	return extractTarBz2Stream(ctx, bz, dir)
}

type archiveProgressReader struct {
	r        io.Reader
	done     int64
	total    int64
	progress Progress
	label    string
}

func (r *archiveProgressReader) Read(p []byte) (int, error) {
	n, err := r.r.Read(p)
	if n > 0 {
		r.done += int64(n)
		reportDownload(r.progress, r.label, r.done, r.total)
	}
	return n, err
}

const (
	maxTarExtractBytes = int64(2) << 30
	maxTarEntries      = 200000
)

func extractTarBz2Stream(ctx context.Context, r io.Reader, dir string) error {
	tr := tar.NewReader(r)
	var total int64
	entries := 0
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		entries++
		if entries > maxTarEntries {
			return errors.New("压缩包包含过多文件")
		}
		dst, err := safeTarBz2Join(dir, h.Name)
		if err != nil {
			return err
		}
		switch h.Typeflag {
		case tar.TypeDir:
			err = os.MkdirAll(dst, 0o700)
		case tar.TypeReg, tar.TypeRegA:
			if h.Size < 0 || h.Size > maxTarExtractBytes-total {
				return errors.New("压缩包解压后过大")
			}
			total += h.Size
			if err = os.MkdirAll(filepath.Dir(dst), 0o700); err == nil {
				err = writeTarFile(ctx, dst, tr, h.Size)
			}
			if err == nil {
				err = os.Chmod(dst, os.FileMode(h.Mode)&0o777|0o600)
			}
		default:
			return fmt.Errorf("压缩包包含不支持的条目类型：%s", h.Name)
		}
		if err != nil {
			return err
		}
	}
}

func writeTarFile(ctx context.Context, path string, r io.Reader, size int64) error {
	out, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	buf := make([]byte, 64<<10)
	var written int64
	for written < size {
		if err := ctx.Err(); err != nil {
			out.Close()
			return err
		}
		want := int64(len(buf))
		if left := size - written; left < want {
			want = left
		}
		n, readErr := r.Read(buf[:want])
		if n > 0 {
			if _, writeErr := out.Write(buf[:n]); writeErr != nil {
				out.Close()
				return writeErr
			}
			written += int64(n)
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			out.Close()
			return readErr
		}
	}
	closeErr := out.Close()
	if written != size {
		return io.ErrUnexpectedEOF
	}
	return closeErr
}
