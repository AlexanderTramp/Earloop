package desktop

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// coverPrefix addresses a cover image copied into the app's data directory.
const coverPrefix = "cover:"

// maxCoverBytes limits a chosen cover image, and reading one back.
const maxCoverBytes = 20 << 20

// coverAddress is the picture address of a stored cover file name.
func coverAddress(file string) string {
	if file == "" {
		return ""
	}
	return coverPrefix + file
}

// materialCoverAddress is the chosen cover of a material, or empty.
func (a *app) materialCoverAddress(id string) string {
	return coverAddress(a.covers[id])
}

// coverPath is where a stored cover file lives under the data directory.
func (a *app) coverPath(file string) string {
	return filepath.Join(a.dataDir, "covers", file)
}

// readCoverFile reads one stored cover image by its safe file name.
func (a *app) readCoverFile(name string) ([]byte, error) {
	if name == "" || name == "." || name == ".." || filepath.Base(name) != name || strings.HasPrefix(name, ".") {
		return nil, errors.New("封面文件无效")
	}
	path := a.coverPath(name)
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.IsDir() || info.Size() <= 0 || info.Size() > maxCoverBytes {
		return nil, errors.New("封面文件无效")
	}
	return os.ReadFile(path)
}

// storeCoverFile validates a chosen image and keeps it, content addressed, in
// the covers folder. It does file I/O and decoding, so run it off the UI
// thread.
func (a *app) storeCoverFile(source string) (string, error) {
	if a.dataDir == "" {
		return "", errors.New("没有可用的数据目录")
	}
	info, err := os.Stat(source)
	if err != nil {
		return "", err
	}
	if info.IsDir() || info.Size() <= 0 {
		return "", errors.New("不是图片文件")
	}
	if info.Size() > maxCoverBytes {
		return "", fmt.Errorf("图片超过 %d MB", maxCoverBytes>>20)
	}
	data, err := os.ReadFile(source)
	if err != nil {
		return "", err
	}
	if _, err := ui.DecodeBitmapScaled(data, 256); err != nil {
		return "", errors.New("不支持这张图片")
	}
	ext := strings.ToLower(filepath.Ext(source))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp":
	default:
		ext = ".img"
	}
	sum := sha256.Sum256(data)
	file := hex.EncodeToString(sum[:12]) + ext
	dir := filepath.Join(a.dataDir, "covers")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, file)
	if existing, err := os.Stat(path); err == nil && existing.Size() == int64(len(data)) {
		return file, nil
	}
	tmp, err := os.CreateTemp(dir, ".cover-*.tmp")
	if err != nil {
		return "", err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	if err := os.Rename(name, path); err != nil {
		return "", err
	}
	return file, nil
}

// pickImageFile asks for an image file. Tests replace coverPicker.
func (a *app) pickImageFile(title string) (string, error) {
	if a.coverPicker != nil {
		return a.coverPicker(title)
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Title: title,
		Filters: []mygo.FileFilter{{Name: "图片", Extensions: []string{"png", "jpg", "jpeg", "gif", "webp"}}}})
	if err != nil {
		return "", err
	}
	if len(paths) == 0 {
		return "", errNoSelection
	}
	return paths[0], nil
}

// chooseImportCover chooses the cover applied to the local files being added
// next. The image is copied and validated off the UI thread.
func (a *app) chooseImportCover() {
	var source, file string
	var err error
	a.background(func() {
		source, err = a.pickImageFile("选择封面图片")
		if err == nil {
			file, err = a.storeCoverFile(source)
		}
	}, func() {
		if err != nil {
			if !errors.Is(err, errNoSelection) {
				a.reportError("封面图片无法使用：" + err.Error())
			}
			return
		}
		a.importCover, a.importCoverFile = source, file
	})
}

// clearImportCover forgets the cover chosen for the next local files.
func (a *app) clearImportCover() {
	a.importCover, a.importCoverFile = "", ""
}

// importCoverControl is the control of the import cover row: choose, or the
// chosen thumbnail with change and remove.
func (a *app) importCoverControl(c *ui.Context, prefix, name string) {
	if a.importCoverFile == "" {
		button(c, prefix+"-choose", "选择", "image", secondaryButton).Height(heightLarge).
			Label("选择" + name).OnClick(a.chooseImportCover)
		return
	}
	ui.Row(c.Key(prefix + "-selected")).Gap(space2).AlignItems(ui.Center).Children(func() {
		a.thumb(c, coverAddress(a.importCoverFile), "image", 40, 40)
		button(c, prefix+"-change", "更换", "", secondaryButton).Height(heightLarge).
			Label("更换" + name).OnClick(a.chooseImportCover)
		button(c, prefix+"-clear", "移除", "", secondaryButton).Height(heightLarge).
			Label("移除" + name).OnClick(a.clearImportCover)
	})
}

// importCoverHint is the file name shown beside the import cover row.
func (a *app) importCoverHint() string {
	if a.importCover == "" {
		return ""
	}
	return filepath.Base(a.importCover)
}

// chooseMaterialCover lets the learner set or replace the cover of an existing
// local material from its library card.
func (a *app) chooseMaterialCover(id, title string) {
	var file string
	var err error
	a.background(func() {
		var source string
		source, err = a.pickImageFile("选择《" + title + "》的封面")
		if err == nil {
			file, err = a.storeCoverFile(source)
		}
	}, func() {
		if err != nil {
			if !errors.Is(err, errNoSelection) {
				a.reportError("封面图片无法使用：" + err.Error())
			}
			return
		}
		if err := a.store.SetMaterialCover(id, file); err != nil {
			a.reportError("封面未保存：" + err.Error())
			return
		}
		if err := a.reloadMaterials(); err != nil {
			a.reportError("封面未保存：" + err.Error())
		}
	})
}
