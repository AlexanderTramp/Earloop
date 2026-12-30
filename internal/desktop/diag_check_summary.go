package desktop

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptrace"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"earloop/internal/netx"
)

// diagSummaryGap separates a fixed label from its value.
const diagSummaryGap = "　"

// Quick network check limits and the fixed public sample resources.
const (
	diagCheckBudget    = 10 * time.Second
	diagCheckReadLimit = 32 * 1024
)

// diagCheckNotice is shown beside the quick check and before its network
// branch: the fixed public sites, the total time and the read cap.
const diagCheckNotice = "本机检查不联网；点「快速检测」后另访问三个固定公开下载样本（assets.alexgilfoyle.uk 的加速镜像、github.com 的组件文件、huggingface.co 的模型文件），总限时 10 秒、每站最多读取 32 KiB，不携带账号凭据，可随时取消。"

type diagCheckEndpoint struct {
	label string
	url   string
}

// diagCheckEndpoints are the only public addresses the network check visits:
// fixed files the app itself downloads for components.
var diagCheckEndpoints = []diagCheckEndpoint{
	{label: "加速镜像（R2）", url: "https://assets.alexgilfoyle.uk/models/whisper/ggml-small-q5_1.bin"},
	{label: "GitHub 组件文件", url: "https://github.com/k2-fsa/sherpa-onnx/releases/download/tts-models/kokoro-int8-multi-lang-v1_0.tar.bz2"},
	{label: "Hugging Face 模型文件", url: "https://huggingface.co/ggerganov/whisper.cpp/resolve/main/ggml-small-q5_1.bin"},
}

// diagCheckHTTPClient builds the client used by the network check. It reuses
// netx's fallback resolver strategy, follows at most two same-host HTTPS
// redirects, strips credentials and keeps no cookie jar.
var diagCheckHTTPClient = func() *http.Client {
	c := netx.NewClient()
	c.Jar = nil
	c.CheckRedirect = diagCheckRedirect
	return c
}

func diagCheckRedirectAllowedHost(initialHost, targetHost string) bool {
	initialHost = strings.ToLower(initialHost)
	targetHost = strings.ToLower(targetHost)
	if targetHost == initialHost {
		return true
	}
	switch initialHost {
	case "assets.alexgilfoyle.uk":
		return targetHost == "assets.alexgilfoyle.uk"
	case "github.com":
		switch targetHost {
		case "objects.githubusercontent.com", "release-assets.githubusercontent.com", "raw.githubusercontent.com":
			return true
		}
	case "huggingface.co":
		return strings.HasSuffix(targetHost, ".huggingface.co") || strings.HasSuffix(targetHost, ".hf.co")
	}
	return false
}

func diagCheckRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 2 {
		return http.ErrUseLastResponse
	}
	if req.URL.Scheme != "https" {
		return http.ErrUseLastResponse
	}
	if len(via) > 0 && !diagCheckRedirectAllowedHost(via[0].URL.Hostname(), req.URL.Hostname()) {
		return http.ErrUseLastResponse
	}
	req.Header.Del("Authorization")
	req.Header.Del("Cookie")
	req.Header.Del("Proxy-Authorization")
	return nil
}

// diagSummaryGroup is one task: its operation and subtask rows in time order.
type diagSummaryGroup struct {
	root       string
	ops        []diagOp
	kind       string
	source     string
	status     string
	stage      string
	recovered  bool
	failStage  string
	failCode   string
	failDep    string
	waitingDep string
}

func diagSummaryOp(op diagOp) diagOp {
	op = diagCleanOp(op)
	if op.Status == "" {
		op.Status = "unknown"
	}
	if op.Start.IsZero() && !op.At.IsZero() {
		op.Start = op.At
	}
	if op.At.IsZero() && !op.Start.IsZero() {
		op.At = op.Start
	}
	return op
}

func diagSummaryStart(op diagOp) time.Time {
	if !op.Start.IsZero() {
		return op.Start
	}
	return op.At
}

func diagSummaryAt(op diagOp) time.Time {
	if !op.At.IsZero() {
		return op.At
	}
	return op.Start
}

type diagSummaryEvent struct {
	at         time.Time
	order      int
	stage      string
	status     string
	code       string
	dependency string
}

// diagSummaryEvents merges each operation's confirmed Trail (or its current
// state for old rows without one), ordered by time and append order.
func diagSummaryEvents(ops []diagOp) []diagSummaryEvent {
	events := []diagSummaryEvent{}
	seq := 0
	for _, op := range ops {
		add := func(at time.Time, stage, status, code string) {
			events = append(events, diagSummaryEvent{
				at: at, order: seq, stage: stage, status: status, code: code, dependency: op.Dependency,
			})
			seq++
		}
		if len(op.Trail) == 0 {
			add(op.At, op.Stage, op.Status, op.Code)
			continue
		}
		for _, step := range op.Trail {
			at := step.At
			if at.IsZero() {
				at = op.At
			}
			add(at, step.Stage, step.Status, step.Code)
		}
		last := op.Trail[len(op.Trail)-1]
		if last.Stage != op.Stage || last.Status != op.Status || last.Code != op.Code {
			add(op.At, op.Stage, op.Status, op.Code)
		}
	}
	sort.SliceStable(events, func(i, j int) bool {
		if !events[i].at.Equal(events[j].at) {
			return events[i].at.Before(events[j].at)
		}
		return events[i].order < events[j].order
	})
	return events
}

func diagSummaryComponentDependency(dep string) bool {
	switch dep {
	case "识别模型", "朗读模型", "翻译模型", "媒体工具", "下载工具", "共享组件", "组件",
		"本地模型", "ffmpeg", "yt-dlp", "bun":
		return true
	}
	return false
}

func diagSummaryRange(first, last time.Time) string {
	if first.IsZero() && last.IsZero() {
		return ""
	}
	if first.IsZero() {
		first = last
	}
	if last.IsZero() {
		last = first
	}
	first, last = first.Local(), last.Local()
	if first.Equal(last) {
		return first.Format("15:04")
	}
	sameYear := first.Year() == last.Year()
	sameDay := sameYear && first.Month() == last.Month() && first.Day() == last.Day()
	switch {
	case sameDay:
		return first.Format("15:04") + "–" + last.Format("15:04")
	case sameYear:
		return first.Format("01-02 15:04") + "–" + last.Format("01-02 15:04")
	default:
		return first.Format("2006-01-02 15:04") + "–" + last.Format("2006-01-02 15:04")
	}
}

func diagSummaryConnectionStage(stage string) bool {
	return strings.Contains(stage, "连接") || strings.Contains(stage, "网络") ||
		strings.Contains(stage, "传输") || strings.Contains(stage, "下载失败")
}

func diagSummaryStageHint(stage string) string {
	switch stage {
	case "保存文件", "写入中", "写入失败", "无法写入", "权限不足", "空间不足":
		return "检查素材保存目录的写入权限"
	case "连接失败", "连接超时", "连接等待", "等待网络", "传输中断", "下载失败":
		return "换一来源类别或检查网络连接后重试一次下载"
	case "等待确认", "等待组件", "等待依赖", "等待下载", "等待安装", "等待文件", "等待模型":
		return "在后台任务中查看等待组件的确认、下载或安装状态"
	case "解析失败", "校验失败", "解压失败", "合并失败", "处理失败", "检查失败":
		return "在后台任务中查看失败步骤，保留已有文件后重试"
	case diagSubtitleCPUStage:
		return diagSubtitleEvidence[diagHookCodeSubCPU].Hint
	case "识别失败", "正在识别", "已识别", "已暂停", "待生成", "生成失败":
		return "在后台任务中查看识别模型与字幕生成进度"
	case "翻译失败", "正在翻译", "翻译中":
		return "在后台任务中查看翻译任务状态"
	case diagAIStageStreamBreak, diagAIStageEmpty:
		return "重试一次；若仍失败，打开「报错日志」查看 AI 流式响应元数据"
	case "无法播放", "失败":
		return "换一段本地素材试听，确认是否为单个文件的问题"
	}
	if strings.Contains(stage, "保存") || strings.Contains(stage, "写入") {
		return "检查素材保存目录的写入权限"
	}
	if strings.Contains(stage, "字幕") {
		return "在后台任务中查看字幕生成或下载状态"
	}
	if strings.Contains(stage, "翻译") {
		return "在后台任务中查看翻译任务状态"
	}
	if strings.Contains(stage, "朗读") || strings.Contains(stage, "合成") {
		return "在后台任务中查看朗读模型与音频生成状态"
	}
	if strings.Contains(stage, "播放") || strings.Contains(stage, "声音") {
		return "换一段本地素材试听，确认是否为单个文件的问题"
	}
	if strings.Contains(stage, "录音") || strings.Contains(stage, "评分") {
		return "在系统设置中确认麦克风授权后重试一次"
	}
	return "按原方式重试一次，或开启 60 秒记录后再操作"
}

func diagSummaryDepHint(dep string) string {
	switch {
	case diagSummaryComponentDependency(dep):
		return "在后台任务中查看「" + dep + "」的确认、下载或安装状态"
	case dep == "磁盘":
		return "检查素材保存目录的写入权限"
	case dep == "网络":
		return "检查网络连接后按原方式重试一次下载"
	default:
		return "查看后台任务中等待项的依赖状态"
	}
}

func diagByID(ops []diagOp) map[string]diagOp {
	byID := make(map[string]diagOp, len(ops))
	for _, op := range ops {
		if _, ok := byID[op.ID]; !ok {
			byID[op.ID] = op
		}
	}
	return byID
}

func diagRootOf(byID map[string]diagOp, op diagOp) string {
	cur := op
	seen := map[string]bool{op.ID: true}
	for cur.Parent != "" {
		parent, ok := byID[cur.Parent]
		if !ok {
			return cur.Parent
		}
		if seen[parent.ID] {
			return op.ID
		}
		seen[parent.ID] = true
		cur = parent
	}
	return cur.ID
}

// diagSummary turns operations (newest first, as diagHistory returns them) into
// safe, short Chinese lines for the feedback card. It only uses diagCleanOp's
// whitelisted fields and never echoes paths, URLs, titles, subtitles or raw
// errors.
func diagSummary(ops []diagOp) []string {
	cleaned := make([]diagOp, 0, len(ops))
	for i, op := range ops {
		c := diagSummaryOp(op)
		if c.ID == "" {
			c.ID = fmt.Sprintf("op%d", i)
		}
		cleaned = append(cleaned, c)
	}
	if len(cleaned) == 0 {
		return []string{"未记录到相关操作"}
	}

	byID := diagByID(cleaned)
	groupsByRoot := map[string]*diagSummaryGroup{}
	order := []string{}
	for _, op := range cleaned {
		root := diagRootOf(byID, op)
		g := groupsByRoot[root]
		if g == nil {
			g = &diagSummaryGroup{root: root}
			groupsByRoot[root] = g
			order = append(order, root)
		}
		g.ops = append(g.ops, op)
	}
	groups := make([]*diagSummaryGroup, 0, len(groupsByRoot))
	for _, root := range order {
		g := groupsByRoot[root]
		// Compare steps by their last activity so a failure followed by a later
		// ok row (a successful mirror or retry) counts as recovered.
		sort.SliceStable(g.ops, func(i, j int) bool {
			ai, aj := diagSummaryAt(g.ops[i]), diagSummaryAt(g.ops[j])
			if !ai.Equal(aj) {
				return ai.Before(aj)
			}
			return diagSummaryStart(g.ops[i]).Before(diagSummaryStart(g.ops[j]))
		})
		head := g.ops[0]
		var rootOp *diagOp
		for i := range g.ops {
			if g.ops[i].ID == g.root {
				rootOp = &g.ops[i]
				head = g.ops[i]
				break
			}
		}
		g.kind, g.source = head.Kind, head.Source

		for _, op := range g.ops {
			if op.Status == "waiting" && op.Dependency != "" && g.waitingDep == "" {
				g.waitingDep = op.Dependency
			}
		}
		events := diagSummaryEvents(g.ops)
		var pendingFail *diagSummaryEvent
		recovered := false
		for i := range events {
			switch events[i].status {
			case "failed":
				if pendingFail == nil {
					pendingFail = &events[i]
				}
			case "ok":
				if pendingFail != nil {
					recovered = true
					pendingFail = nil
				}
			}
		}
		g.recovered = recovered
		last := g.ops[len(g.ops)-1]
		switch {
		case pendingFail != nil:
			g.status = "failed"
			g.stage = pendingFail.stage
			g.failStage = pendingFail.stage
			g.failCode = pendingFail.code
			g.failDep = pendingFail.dependency
		case rootOp != nil && rootOp.Status != "unknown":
			g.status = rootOp.Status
			g.stage = rootOp.Stage
		default:
			g.status = last.Status
			g.stage = last.Stage
		}
		if g.stage == "" {
			g.stage = last.Stage
		}
		if g.status == "waiting" && g.waitingDep == "" && head.Dependency != "" {
			g.waitingDep = head.Dependency
		}
		groups = append(groups, g)
	}
	sort.SliceStable(groups, func(i, j int) bool {
		ai, aj := diagSummaryAt(groups[i].ops[len(groups[i].ops)-1]), diagSummaryAt(groups[j].ops[len(groups[j].ops)-1])
		return ai.After(aj)
	})

	// Overall counts and dependency attribution, one task group per count.
	sourceSet := map[string]bool{}
	statusCount := map[string]int{}
	failedStageCount := map[string]int{}
	cpuFailed := 0
	depWaiting := map[string]int{}
	depFailed := map[string]int{}
	depAffected := map[string]map[string]bool{}
	completed, recovered, total := 0, 0, len(groups)
	var firstFailCode string
	allDownload := true
	firstStart := diagSummaryStart(cleaned[0])
	lastAt := diagSummaryAt(cleaned[0])
	for _, op := range cleaned {
		if st := diagSummaryStart(op); !st.IsZero() && (firstStart.IsZero() || st.Before(firstStart)) {
			firstStart = st
		}
		if at := diagSummaryAt(op); at.After(lastAt) {
			lastAt = at
		}
	}
	addAffected := func(dep, root string) {
		if dep == "" {
			return
		}
		if depAffected[dep] == nil {
			depAffected[dep] = map[string]bool{}
		}
		depAffected[dep][root] = true
	}
	for _, g := range groups {
		if g.kind != "download" {
			allDownload = false
		}
		sourceSet[g.source] = true
		statusCount[g.status]++
		if g.status == "ok" {
			completed++
		}
		if g.recovered {
			recovered++
		}
		switch g.status {
		case "failed":
			failedStageCount[g.stage]++
			if g.failCode == diagHookCodeSubCPU {
				cpuFailed++
			}
			if g.failCode != "" && firstFailCode == "" {
				firstFailCode = g.failCode
			}
			// A CPU compatibility error is a local recogniser limit, not a
			// failed component download.
			if g.failDep != "" && g.failCode != diagHookCodeSubCPU {
				depFailed[g.failDep]++
				addAffected(g.failDep, g.root)
			}
		case "waiting":
			if g.waitingDep != "" {
				depWaiting[g.waitingDep]++
				addAffected(g.waitingDep, g.root)
			}
		}
	}

	lines := []string{}
	rangeText := diagSummaryRange(firstStart, lastAt)
	header := ""
	if rangeText != "" {
		header = rangeText + diagSummaryGap
	}
	failed := statusCount["failed"]
	waiting := statusCount["waiting"]
	running := statusCount["running"]
	cancelled := statusCount["cancelled"]
	unknown := statusCount["unknown"]
	if allDownload {
		header += fmt.Sprintf("%d 次尝试 · %d 个来源类别 · %d 次完成", total, len(sourceSet), completed)
	} else {
		parts := []string{fmt.Sprintf("%d 次操作", total), fmt.Sprintf("完成 %d", completed)}
		if failed > 0 {
			parts = append(parts, fmt.Sprintf("失败 %d", failed))
		}
		if waiting > 0 {
			parts = append(parts, fmt.Sprintf("等待 %d", waiting))
		}
		if running > 0 {
			parts = append(parts, fmt.Sprintf("进行中 %d", running))
		}
		if cancelled > 0 {
			parts = append(parts, fmt.Sprintf("取消 %d", cancelled))
		}
		if unknown > 0 {
			parts = append(parts, fmt.Sprintf("未知 %d", unknown))
		}
		header += strings.Join(parts, " · ")
	}
	lines = append(lines, header)

	dominantStage, dominantCount := "", -1
	for st, n := range failedStageCount {
		if n > dominantCount || (n == dominantCount && (dominantStage == "" || st < dominantStage)) {
			dominantStage, dominantCount = st, n
		}
	}
	waitingLinePrinted := false
	if failed > 0 {
		if dominantCount == total {
			lines = append(lines, fmt.Sprintf("%d 次都停在%s", dominantCount, dominantStage))
		} else {
			lines = append(lines, fmt.Sprintf("%d 次停在%s", dominantCount, dominantStage))
		}
	} else if waiting > 0 {
		if len(depWaiting) > 0 {
			dep := diagSummaryTopDep(depWaiting)
			lines = append(lines, fmt.Sprintf("%d 项在等待「%s」", waiting, dep))
			waitingLinePrinted = true
		} else {
			lines = append(lines, fmt.Sprintf("%d 项在等待", waiting))
		}
	} else if running > 0 {
		lines = append(lines, fmt.Sprintf("%d 项仍在进行", running))
	} else if cancelled > 0 && completed == 0 {
		lines = append(lines, fmt.Sprintf("%d 项已取消", cancelled))
	}
	if recovered > 0 {
		lines = append(lines, "失败的步骤已恢复")
	}

	if allDownload {
		sourceChains := map[string]map[string]int{}
		sourceOrder := []string{}
		for _, g := range groups {
			if _, ok := sourceChains[g.source]; !ok {
				sourceChains[g.source] = map[string]int{}
				sourceOrder = append(sourceOrder, g.source)
			}
			stages := []string{}
			for _, op := range g.ops {
				if len(stages) == 0 || stages[len(stages)-1] != op.Stage {
					stages = append(stages, op.Stage)
				}
			}
			chain := strings.Join(stages, " → ")
			sourceChains[g.source][chain]++
		}
		sort.Strings(sourceOrder)
		for _, src := range sourceOrder {
			chains := sourceChains[src]
			names := make([]string, 0, len(chains))
			for chain := range chains {
				names = append(names, chain)
			}
			sort.Strings(names)
			for _, chain := range names {
				suffix := ""
				if chains[chain] > 1 {
					suffix = fmt.Sprintf(" ×%d", chains[chain])
				}
				lines = append(lines, src+diagSummaryGap+chain+suffix)
			}
		}
	}

	componentDeps := make([]string, 0, len(depFailed))
	affected := map[string]bool{}
	for dep := range depFailed {
		if !diagSummaryComponentDependency(dep) {
			continue
		}
		componentDeps = append(componentDeps, dep)
		for root := range depAffected[dep] {
			affected[root] = true
		}
	}
	if len(componentDeps) > 0 {
		count := len(affected)
		if count < 1 {
			count = 1
		}
		lines = append(lines, fmt.Sprintf("%d 个组件失败，影响 %d 项", len(componentDeps), count))
	}
	if !waitingLinePrinted && len(depWaiting) > 0 {
		dep := diagSummaryTopDep(depWaiting)
		lines = append(lines, fmt.Sprintf("%d 项在等待「%s」", depWaiting[dep], dep))
	}

	hint := ""
	topComponent := ""
	for _, dep := range componentDeps {
		if topComponent == "" || dep < topComponent {
			topComponent = dep
		}
	}
	switch {
	case failed > 0 && cpuFailed == failed:
		if ev, ok := diagEvidenceFor(diagHookCodeSubCPU); ok {
			hint = ev.Hint
		} else {
			hint = diagSummaryStageHint(diagSubtitleCPUStage)
		}
	case failed > 0 && topComponent != "":
		hint = diagSummaryDepHint(topComponent)
	case failed > 0 && diagSummaryConnectionStage(dominantStage):
		hint = "换一来源类别或按原方式重试一次下载，暂不能判断原因"
	case len(depFailed) > 0:
		hint = diagSummaryDepHint(diagSummaryTopDep(depFailed))
	case len(depWaiting) > 0:
		hint = diagSummaryDepHint(diagSummaryTopDep(depWaiting))
	case failed > 0:
		hint = diagSummaryStageHint(dominantStage)
	case recovered > 0:
		hint = "已恢复，若问题仍出现可按原方式再操作一次"
	case waiting > 0 || running > 0:
		hint = "在后台任务中查看当前进度"
	case cancelled > 0:
		hint = "按原方式重新操作一次"
	default:
		hint = "若问题仍出现，开启 60 秒记录后再操作一次"
	}
	lines = append(lines, "下一步"+diagSummaryGap+hint)
	if firstFailCode != "" {
		lines = append(lines, "分类码"+diagSummaryGap+firstFailCode)
	}
	return lines
}

func diagSummaryTopDep(counts map[string]int) string {
	best, n := "", -1
	for dep, c := range counts {
		if c > n || (c == n && (best == "" || dep < best)) {
			best, n = dep, c
		}
	}
	return best
}

// diagCheckPaths checks only local, immutable facts: the data and material
// folders can be written with a fresh temporary file that is cleaned up, plus
// the waiting dependencies already recorded in the captured operations. It
// never reads media, contacts the network or changes settings.
func diagCheckPaths(ctx context.Context, dataDir string, ops []diagOp) []string {
	if ctx != nil && ctx.Err() != nil {
		return []string{"本机检查" + diagSummaryGap + "已取消"}
	}
	lines := []string{}
	if dataDir != "" {
		lines = append(lines, "本机检查"+diagSummaryGap+"数据目录"+diagCheckDir(ctx, dataDir))
		lines = append(lines, "本机检查"+diagSummaryGap+"素材目录"+diagCheckDir(ctx, filepath.Join(dataDir, "media")))
	} else {
		lines = append(lines, "本机检查"+diagSummaryGap+"数据目录未知")
	}
	if ctx != nil && ctx.Err() != nil {
		return []string{"本机检查" + diagSummaryGap + "已取消"}
	}
	cleaned := make([]diagOp, 0, len(ops))
	for i, op := range ops {
		c := diagCleanOp(op)
		if c.ID == "" {
			c.ID = fmt.Sprintf("op%d", i)
		}
		cleaned = append(cleaned, c)
	}
	byID := diagByID(cleaned)
	taskDep := map[string]string{}
	for _, op := range cleaned {
		if op.Status == "waiting" && op.Dependency != "" {
			root := diagRootOf(byID, op)
			if taskDep[root] == "" {
				taskDep[root] = op.Dependency
			}
		}
	}
	waits := map[string]int{}
	for _, dep := range taskDep {
		waits[dep]++
	}
	if len(waits) > 0 {
		deps := make([]string, 0, len(waits))
		for dep := range waits {
			deps = append(deps, dep)
		}
		sort.Slice(deps, func(i, j int) bool {
			if waits[deps[i]] != waits[deps[j]] {
				return waits[deps[i]] > waits[deps[j]]
			}
			return deps[i] < deps[j]
		})
		for _, dep := range deps {
			lines = append(lines, fmt.Sprintf("本机检查%s%d 项在等待「%s」", diagSummaryGap, waits[dep], dep))
		}
	}
	return lines
}

// diagCheckDir reports a safe Chinese fact about writing in dir. It works in
// its own private subdirectory and only removes the paths it created.
func diagCheckDir(ctx context.Context, dir string) string {
	if ctx != nil && ctx.Err() != nil {
		return "未检测"
	}
	info, err := os.Stat(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "不存在"
		}
		if errors.Is(err, fs.ErrPermission) {
			return "无法访问（权限不足）"
		}
		return "无法访问"
	}
	if !info.IsDir() {
		return "不是目录"
	}
	workDir, err := os.MkdirTemp(dir, ".earloop-diag-*")
	if err != nil {
		return diagCheckWriteError(err)
	}
	f, err := os.CreateTemp(workDir, "check-*")
	if err != nil {
		_ = os.Remove(workDir)
		return diagCheckWriteError(err)
	}
	name := f.Name()
	cleanup := func() {
		_ = f.Close()
		_ = os.Remove(name)
		_ = os.Remove(workDir)
	}
	if _, err := f.Write([]byte("ok")); err != nil {
		cleanup()
		return diagCheckWriteError(err)
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(name)
		_ = os.Remove(workDir)
		return diagCheckWriteError(err)
	}
	if ctx != nil && ctx.Err() != nil {
		_ = os.Remove(name)
		_ = os.Remove(workDir)
		return "未检测"
	}
	dest := name + ".renamed"
	if err := os.Rename(name, dest); err != nil {
		_ = os.Remove(name)
		_ = os.Remove(workDir)
		return diagCheckWriteError(err)
	}
	if err := os.Remove(dest); err != nil {
		_ = os.Remove(workDir)
		return diagCheckWriteError(err)
	}
	_ = os.Remove(workDir)
	return "可写入"
}

func diagCheckWriteError(err error) string {
	switch {
	case errors.Is(err, fs.ErrPermission):
		return "无法写入（权限不足）"
	case errors.Is(err, fs.ErrExist):
		return "无法写入（文件已存在）"
	default:
		return "无法写入"
	}
}

// diagCheckSelected is the quick check the UI runs only after the learner
// explicitly clicks 快速检测: local read-only folder checks followed by the
// cancellable network branch against the two fixed public samples. dataDir
// and ops are captured by the caller so no app state is read in the worker.
func diagCheckSelected(ctx context.Context, dataDir string, ops []diagOp) []string {
	if ctx == nil {
		ctx = context.Background()
	}
	lines := diagCheckPaths(ctx, dataDir, ops)
	if ctx.Err() != nil {
		return lines
	}
	return append(lines, diagCheckNetwork(ctx)...)
}

type diagCheckSiteState int

const (
	diagCheckSiteOK diagCheckSiteState = iota
	diagCheckSiteFailed
	diagCheckSiteIncomplete
	diagCheckSiteCancelled
)

type diagCheckSiteResult struct {
	label       string
	state       diagCheckSiteState
	reason      string
	status      int
	contentType string
	bytes       int
	firstByte   time.Duration
	elapsed     time.Duration
	networkLike bool
}

func diagCheckCtxReason(budget, parent context.Context) string {
	if parent != nil && errors.Is(parent.Err(), context.Canceled) {
		return "已取消"
	}
	if budget.Err() != nil {
		return "超时（未测完）"
	}
	if parent != nil && errors.Is(parent.Err(), context.Canceled) {
		return "已取消"
	}
	return "未测完"
}

func diagCheckNetwork(ctx context.Context) []string {
	if ctx == nil {
		ctx = context.Background()
	}
	budgetCtx, cancel := context.WithTimeout(ctx, diagCheckBudget)
	defer cancel()
	client := diagCheckHTTPClient()
	results := make([]diagCheckSiteResult, 0, len(diagCheckEndpoints))
	for _, ep := range diagCheckEndpoints {
		if parentErr := ctx.Err(); parentErr != nil {
			state := diagCheckSiteIncomplete
			if errors.Is(parentErr, context.Canceled) {
				state = diagCheckSiteCancelled
			}
			results = append(results, diagCheckSiteResult{
				label: ep.label, state: state, reason: diagCheckCtxReason(budgetCtx, ctx),
			})
			continue
		}
		if budgetCtx.Err() != nil {
			results = append(results, diagCheckSiteResult{
				label: ep.label, state: diagCheckSiteIncomplete, reason: diagCheckCtxReason(budgetCtx, ctx),
			})
			continue
		}
		results = append(results, diagCheckSite(budgetCtx, client, ep))
	}

	lines := make([]string, 0, len(results)+1)
	okCount, failCount, incompleteCount, cancelledCount, networkFail := 0, 0, 0, 0, 0
	for _, r := range results {
		label := "网络检查" + diagSummaryGap + r.label + diagSummaryGap
		switch r.state {
		case diagCheckSiteOK:
			okCount++
			lines = append(lines, fmt.Sprintf("%sHTTP %d · %s · 读取 %s · 首字节 %d ms · 总耗时 %d ms",
				label, r.status, r.contentType, diagCheckBytes(r.bytes), r.firstByte.Milliseconds(), r.elapsed.Milliseconds()))
		case diagCheckSiteFailed:
			failCount++
			if r.networkLike {
				networkFail++
			}
			lines = append(lines, fmt.Sprintf("%s%s · 总耗时 %d ms", label, r.reason, r.elapsed.Milliseconds()))
		case diagCheckSiteIncomplete:
			incompleteCount++
			lines = append(lines, fmt.Sprintf("%s%s · 总耗时 %d ms", label, r.reason, r.elapsed.Milliseconds()))
		case diagCheckSiteCancelled:
			cancelledCount++
			lines = append(lines, label+"已取消")
		}
	}
	switch {
	case cancelledCount > 0:
		lines = append(lines, "网络检查"+diagSummaryGap+"已取消，结果未测完")
	case incompleteCount > 0:
		lines = append(lines, "网络检查"+diagSummaryGap+"未测完，尚不能判断网络")
	case okCount == len(results) && len(results) > 0:
		lines = append(lines, fmt.Sprintf("网络检查%s%d 个固定公开样本均可读到数据，仅说明当前可读取", diagSummaryGap, len(results)))
	case okCount > 0 && failCount > 0:
		lines = append(lines, fmt.Sprintf("网络检查%s%d 个公开样本未完成，不足以判断本机网络", diagSummaryGap, failCount))
	case failCount == len(results) && len(results) > 0:
		if networkFail == failCount {
			lines = append(lines, fmt.Sprintf("网络检查%s%d 个固定公开样本均未完成，原因待确认", diagSummaryGap, failCount))
		} else {
			lines = append(lines, fmt.Sprintf("网络检查%s%d 个固定公开样本均未通过，原因待确认", diagSummaryGap, failCount))
		}
	}
	return lines
}

func diagCheckBytes(n int) string {
	if n >= diagCheckReadLimit {
		return "32 KiB（已限读）"
	}
	if n >= 1024 {
		return fmt.Sprintf("%.1f KiB", float64(n)/1024)
	}
	return fmt.Sprintf("%d B", n)
}

func diagCheckSite(ctx context.Context, client *http.Client, ep diagCheckEndpoint) diagCheckSiteResult {
	start := time.Now()
	res := diagCheckSiteResult{label: ep.label}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ep.url, nil)
	if err != nil {
		res.state = diagCheckSiteFailed
		res.reason = "请求无法创建"
		res.elapsed = time.Since(start)
		return res
	}
	req.Header.Set("Range", "bytes=0-32767")
	req.Header.Set("Accept", "*/*")
	req.Header.Set("User-Agent", "Earloop-Diagnosis")
	req.Header.Del("Authorization")
	req.Header.Del("Cookie")

	var dnsStarted, dnsDone, connectStarted, gotConn, tlsStarted, tlsDone atomic.Bool
	var firstByteUnix atomic.Int64
	trace := &httptrace.ClientTrace{
		DNSStart: func(httptrace.DNSStartInfo) { dnsStarted.Store(true) },
		DNSDone:  func(httptrace.DNSDoneInfo) { dnsDone.Store(true) },
		ConnectStart: func(string, string) {
			connectStarted.Store(true)
		},
		GotConn:           func(httptrace.GotConnInfo) { gotConn.Store(true) },
		TLSHandshakeStart: func() { tlsStarted.Store(true) },
		TLSHandshakeDone: func(tls.ConnectionState, error) {
			tlsDone.Store(true)
		},
		GotFirstResponseByte: func() { firstByteUnix.Store(time.Now().UnixNano()) },
	}
	req = req.WithContext(httptrace.WithClientTrace(req.Context(), trace))

	resp, err := client.Do(req)
	if err != nil {
		res.elapsed = time.Since(start)
		switch {
		case errors.Is(ctx.Err(), context.Canceled):
			res.state = diagCheckSiteCancelled
			res.reason = "已取消"
		case errors.Is(ctx.Err(), context.DeadlineExceeded):
			res.state = diagCheckSiteIncomplete
			res.reason = "超时（未测完）"
		case dnsStarted.Load() && !dnsDone.Load():
			res.state = diagCheckSiteFailed
			res.reason = "解析失败"
			res.networkLike = true
		case connectStarted.Load() && !gotConn.Load():
			res.state = diagCheckSiteFailed
			if tlsStarted.Load() && !tlsDone.Load() {
				res.reason = "TLS 失败"
			} else {
				res.reason = "连接失败"
			}
			res.networkLike = true
		default:
			res.state = diagCheckSiteFailed
			res.reason = "连接失败"
			res.networkLike = true
		}
		return res
	}
	defer resp.Body.Close()
	if nano := firstByteUnix.Load(); nano > 0 {
		res.firstByte = time.Duration(nano - start.UnixNano())
	}
	res.status = resp.StatusCode
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		res.elapsed = time.Since(start)
		res.state = diagCheckSiteFailed
		switch {
		case resp.StatusCode >= 300 && resp.StatusCode < 400:
			res.reason = fmt.Sprintf("重定向受限（HTTP %d）", resp.StatusCode)
		case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
			res.reason = fmt.Sprintf("需要登录或拒绝访问（HTTP %d）", resp.StatusCode)
		case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
			res.reason = fmt.Sprintf("地址不可用（HTTP %d）", resp.StatusCode)
		case resp.StatusCode == http.StatusTooManyRequests:
			res.reason = fmt.Sprintf("请求受限（HTTP %d）", resp.StatusCode)
		case resp.StatusCode >= 500:
			res.reason = fmt.Sprintf("服务端错误（HTTP %d）", resp.StatusCode)
		default:
			res.reason = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		return res
	}
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, diagCheckReadLimit))
	res.bytes = len(body)
	res.elapsed = time.Since(start)
	if readErr != nil {
		switch {
		case errors.Is(ctx.Err(), context.Canceled):
			res.state = diagCheckSiteCancelled
			res.reason = "已取消"
		case errors.Is(ctx.Err(), context.DeadlineExceeded):
			res.state = diagCheckSiteIncomplete
			res.reason = "读取超时（未测完）"
		default:
			res.state = diagCheckSiteFailed
			res.reason = "读取失败"
			res.networkLike = true
		}
		return res
	}
	if len(body) == 0 {
		res.state = diagCheckSiteFailed
		res.reason = "未返回内容"
		return res
	}
	kind, ok := diagCheckContentKind(resp.Header.Get("Content-Type"), body)
	res.contentType = kind
	if !ok {
		res.state = diagCheckSiteFailed
		if kind == "网页" {
			res.reason = "返回网页而非媒体"
		} else {
			res.reason = "非预期内容类型（" + kind + "）"
		}
		return res
	}
	res.state = diagCheckSiteOK
	return res
}

func diagCheckLooksHTML(body []byte) bool {
	limit := len(body)
	if limit > 512 {
		limit = 512
	}
	head := strings.ToLower(strings.TrimSpace(string(body[:limit])))
	head = strings.TrimPrefix(head, "\ufeff")
	for _, prefix := range []string{"<!doctype html", "<html", "<head", "<body", "<form", "<title"} {
		if strings.HasPrefix(head, prefix) {
			return true
		}
	}
	return strings.Contains(head, "<html") || strings.Contains(head, "<form")
}

func diagCheckContentKind(header string, body []byte) (string, bool) {
	if diagCheckLooksHTML(body) {
		return "网页", false
	}
	ct := strings.ToLower(strings.TrimSpace(strings.Split(header, ";")[0]))
	switch {
	case ct == "text/html" || ct == "application/xhtml+xml":
		return "网页", false
	case strings.HasPrefix(ct, "audio/"):
		return "音频", true
	case strings.HasPrefix(ct, "video/"):
		return "视频", true
	case ct == "application/octet-stream" || ct == "binary/octet-stream" ||
		ct == "application/ogg" || ct == "application/mp4" || ct == "application/x-matroska":
		return "二进制数据", true
	case ct == "text/plain":
		return "纯文本", true
	case ct == "":
		return "未标注类型", false
	default:
		return "其他类型", false
	}
}
