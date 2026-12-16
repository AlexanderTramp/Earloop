package desktop

import (
	"context"

	"earloop/internal/source"
)

// diagDownloadEvidence explains the preset download classification codes.
// Values are derived from the code when a card is built and never come from
// raw errors, paths, URLs or titles.
var diagDownloadEvidence = map[string]diagEvidence{
	"DL-MKDIR-EACCES":   {Stage: "无法创建素材目录", Technical: "source.download · mkdir · EACCES", Hint: "检查素材保存目录的写入权限后重试"},
	"DL-MKDIR-ENOSPC":   {Stage: "素材磁盘空间不足", Technical: "source.download · mkdir · ENOSPC", Hint: "清理素材磁盘空间后重试"},
	"DL-MKDIR-EROFS":    {Stage: "素材磁盘为只读", Technical: "source.download · mkdir · EROFS", Hint: "把素材保存位置换到可写磁盘后重试"},
	"DL-MKDIR-OTHER":    {Stage: "创建素材目录失败", Technical: "source.download · mkdir · OTHER", Hint: "确认素材保存目录可用后重试"},
	"DL-CREATE-EACCES":  {Stage: "无法创建临时文件", Technical: "source.download · create · EACCES", Hint: "检查素材保存目录的写入权限后重试"},
	"DL-CREATE-ENOSPC":  {Stage: "素材磁盘空间不足", Technical: "source.download · create · ENOSPC", Hint: "清理素材磁盘空间后重试"},
	"DL-CREATE-EROFS":   {Stage: "素材磁盘为只读", Technical: "source.download · create · EROFS", Hint: "把素材保存位置换到可写磁盘后重试"},
	"DL-CREATE-OTHER":   {Stage: "创建临时文件失败", Technical: "source.download · create · OTHER", Hint: "关闭占用素材目录的程序后重试"},
	"DL-READ-EACCES":    {Stage: "读取下载数据失败", Technical: "source.download · read · EACCES", Hint: "检查已下载片段和素材目录的读取权限后重试"},
	"DL-READ-ENOSPC":    {Stage: "读取下载数据失败", Technical: "source.download · read · ENOSPC", Hint: "清理素材磁盘空间后重试"},
	"DL-READ-EROFS":     {Stage: "读取下载数据失败", Technical: "source.download · read · EROFS", Hint: "把素材保存位置换到可写磁盘后重试"},
	"DL-READ-OTHER":     {Stage: "读取下载数据失败", Technical: "source.download · read · OTHER", Hint: "重新下载这一集；续下失败时从头下载"},
	"DL-WRITE-EACCES":   {Stage: "无法写入素材文件", Technical: "source.download · write · EACCES", Hint: "检查素材保存目录的写入权限后重试"},
	"DL-WRITE-ENOSPC":   {Stage: "素材磁盘空间不足", Technical: "source.download · write · ENOSPC", Hint: "清理素材磁盘空间后重试"},
	"DL-WRITE-EROFS":    {Stage: "素材磁盘为只读", Technical: "source.download · write · EROFS", Hint: "把素材保存位置换到可写磁盘后重试"},
	"DL-WRITE-OTHER":    {Stage: "写入素材文件失败", Technical: "source.download · write · OTHER", Hint: "关闭占用素材文件的程序后重试"},
	"DL-CLOSE-EACCES":   {Stage: "保存文件时关闭失败", Technical: "source.download · close · EACCES", Hint: "检查素材保存目录的写入权限后重试"},
	"DL-CLOSE-ENOSPC":   {Stage: "素材磁盘空间不足", Technical: "source.download · close · ENOSPC", Hint: "清理素材磁盘空间后重试"},
	"DL-CLOSE-EROFS":    {Stage: "素材磁盘为只读", Technical: "source.download · close · EROFS", Hint: "把素材保存位置换到可写磁盘后重试"},
	"DL-CLOSE-OTHER":    {Stage: "保存文件时关闭失败", Technical: "source.download · close · OTHER", Hint: "重试下载；仍失败时检查素材保存目录"},
	"DL-RENAME-EACCES":  {Stage: "改名保存失败", Technical: "source.download · rename · EACCES", Hint: "检查素材保存目录的写入权限后重试"},
	"DL-RENAME-ENOSPC":  {Stage: "素材磁盘空间不足", Technical: "source.download · rename · ENOSPC", Hint: "清理素材磁盘空间后重试"},
	"DL-RENAME-EROFS":   {Stage: "素材磁盘为只读", Technical: "source.download · rename · EROFS", Hint: "把素材保存位置换到可写磁盘后重试"},
	"DL-RENAME-OTHER":   {Stage: "改名保存失败", Technical: "source.download · rename · OTHER", Hint: "关闭可能占用目标文件的程序后重试"},
	"DL-STAT-EACCES":    {Stage: "无法检查临时文件", Technical: "source.download · stat · EACCES", Hint: "检查素材保存目录的读取权限后重试"},
	"DL-STAT-ENOSPC":    {Stage: "素材磁盘空间不足", Technical: "source.download · stat · ENOSPC", Hint: "清理素材磁盘空间后重试"},
	"DL-STAT-EROFS":     {Stage: "素材磁盘为只读", Technical: "source.download · stat · EROFS", Hint: "把素材保存位置换到可写磁盘后重试"},
	"DL-STAT-OTHER":     {Stage: "检查临时文件失败", Technical: "source.download · stat · OTHER", Hint: "重试下载；仍失败时检查素材保存目录"},
	"DL-RECEIVE-EACCES": {Stage: "接收下载数据中断", Technical: "source.download · receive · EACCES", Hint: "按原方式重试一次；仍中断时保留新的分类码"},
	"DL-RECEIVE-ENOSPC": {Stage: "接收下载数据中断", Technical: "source.download · receive · ENOSPC", Hint: "按原方式重试一次；仍中断时保留新的分类码"},
	"DL-RECEIVE-EROFS":  {Stage: "接收下载数据中断", Technical: "source.download · receive · EROFS", Hint: "按原方式重试一次；仍中断时保留新的分类码"},
	"DL-RECEIVE-OTHER":  {Stage: "接收下载数据中断", Technical: "source.download · receive · OTHER", Hint: "按原方式重试一次；仍中断时保留新的分类码"},
	"DL-WRITE":          {Stage: "写入失败", Technical: "source.download · write · disk", Hint: "检查素材保存目录的写入权限后重试"},
	"DL-DISK":           {Stage: "写入失败", Technical: "source.download · disk", Hint: "检查素材保存目录的写入权限或可用空间后重试"},
	"DL-NET":            {Stage: "连接失败", Technical: "source.download · network", Hint: "检查网络后按原方式重试"},
	"DL-AUTH":           {Stage: "需要登录或链接失效", Technical: "source.download · access · auth", Hint: "检查登录状态或链接有效期后重试"},
	"DL-PARSE":          {Stage: "解析失败", Technical: "source.download · parse", Hint: "确认链接或字幕格式后重试"},
	"DL-COMP":           {Stage: "等待组件", Technical: "source.download · component", Hint: "在后台任务中查看共享组件的下载或安装状态"},
	"DL-FAIL":           {Stage: "失败", Technical: "source.download · other", Hint: "按原方式重试一次，并保留新的分类码"},
}

// diagDownloadContext attaches the operation's download observer to ctx, so
// successful file stages and received data are recorded without raw errors.
func (a *app) diagDownloadContext(ctx context.Context, id string) context.Context {
	ctx = diagHookWithOp(ctx, id)
	if id == "" {
		return ctx
	}
	return source.WithDownloadEvents(ctx, func(ev source.DownloadEvent) {
		a.diagDownloadEvent(id, ev)
	})
}

// diagDownloadEvent records only confirmed successful stages. A failure is
// recorded once by the terminal finish hook with its stable classification
// code, so a later event cannot overwrite the technical result.
func (a *app) diagDownloadEvent(id string, ev source.DownloadEvent) {
	if id == "" || ev.Err != nil {
		return
	}
	switch ev.Phase {
	case source.DownloadPhaseDirectory:
		a.diagHookStep(id, diagHookStageDirReady, "running", "", "", "")
	case source.DownloadPhaseFile:
		a.diagHookStep(id, diagHookStageFileCreate, "running", "", "", "")
	case source.DownloadPhaseReceive:
		a.diagHookStep(id, diagHookStageReceived, "running", "", "", "")
	case source.DownloadPhaseClose:
		a.diagHookStep(id, diagHookStageFileClose, "running", "", "", "")
	case source.DownloadPhaseSaved:
		a.diagHookStep(id, diagHookStageSaveDone, "running", "", "", "")
	case source.DownloadPhaseCache:
		a.diagHookStep(id, diagHookStageCacheHit, "running", "", "", "")
	}
}
