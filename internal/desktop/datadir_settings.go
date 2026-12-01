package desktop

import (
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// dataDirSetting is the data folder in the settings: where it is, and a way
// to move it. The move happens when the app starts next.
func (a *app) dataDirSetting(c *ui.Context) {
	hint := "学习记录、下载的音视频和自动安装的工具都在这里。"
	if a.configBase == "" {
		hint += "这次是用命令行参数指定的目录，不能在这里更改。"
	}
	settingBlock(c, "数据目录", hint, func() {
		timecode(c, a.dataDir)
		if a.configBase == "" {
			return
		}
		if target := PendingMove(a.configBase); target != "" {
			a.pendingMoveRow(c, target)
			return
		}
		ui.Row(c).Gap(space2).AlignItems(ui.Center).Children(func() {
			if button(c, "change-data-dir", "更改位置…", "folder", secondaryButton).Height(28).Clicked() {
				a.chooseDataDir()
			}
			if a.dataDir != DefaultDataDir(a.configBase) {
				if button(c, "reset-data-dir", "恢复默认位置", "", secondaryButton).Height(28).Clicked() {
					a.scheduleDataDir(DefaultDataDir(a.configBase))
				}
			}
		})
	})
}

// pendingMoveRow says where the data goes at the next start, and offers the
// way out: quit now, or leave it where it is.
func (a *app) pendingMoveRow(c *ui.Context, target string) {
	note(c, "重新打开应用时，数据会迁移到：")
	timecode(c, target)
	ui.Row(c).Gap(space2).AlignItems(ui.Center).Children(func() {
		if button(c, "quit-for-move", "退出应用", "", primaryButton).Height(28).Clicked() {
			if err := a.save(); err != nil {
				a.reportError(err.Error())
				return
			}
			mygo.App.Quit()
		}
		if button(c, "cancel-data-dir", "取消更改", "", secondaryButton).Height(28).Clicked() {
			if err := CancelMove(a.configBase, a.dataDir); err != nil {
				a.reportError(err.Error())
			}
		}
	})
}

// chooseDataDir asks for a folder, then schedules the move to it.
func (a *app) chooseDataDir() {
	var paths []string
	var err error
	a.background(func() {
		paths, err = mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Title: "选择新的数据目录", Message: "选一个空文件夹，或新建一个；重新打开应用时，现有数据会迁移到那里",
			Directory: true, CreateDirectories: true, DefaultPath: filepath.Dir(a.dataDir)})
	}, func() {
		switch {
		case err != nil:
			a.reportError(err.Error())
		case len(paths) > 0:
			a.scheduleDataDir(paths[0])
		}
	})
}

// scheduleDataDir records the move of the data to dir, or says why it cannot.
func (a *app) scheduleDataDir(dir string) {
	if err := ScheduleMove(a.configBase, a.dataDir, dir); err != nil {
		a.reportError(err.Error())
		return
	}
	a.notice = "已设定新的数据目录，重新打开应用后开始迁移。"
}
