package desktop

import (
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestDiagSpeechSymptomsFilterAndExcludePlayerSnapshot(t *testing.T) {
	a, now := diagUIApp(t)
	local := a.diagStart("play", "本地播放")
	a.diagStep(local, "已请求播放", "waiting", "", "", "")
	*now = now.Add(time.Second)
	speech := a.diagStart("play", "单词朗读")
	a.diagStep(speech, "已请求播放", "waiting", "", "", "")
	*now = now.Add(time.Second)
	legacy := a.diagStart("other", "文档朗读")
	a.diagStep(legacy, "合成中", "running", "", "", "")

	tt := newTester(a, 1120, 760)
	tt.Frame()
	if err := tt.Click("打开问题诊断"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("听单词/朗读"); err != nil {
		t.Fatalf("the speech symptom is missing: %v", tt.Texts())
	}
	tt.Frame()
	if !a.diagKindSelected("speech") {
		t.Fatal("听单词/朗读 was not selected")
	}
	for _, want := range []string{"单词朗读", "文档朗读"} {
		if !tt.HasText(want) {
			t.Fatalf("speech filter misses %q: %v", want, tt.Texts())
		}
	}
	if tt.HasText("本地播放") {
		t.Fatalf("speech filter mixed in ordinary media playback: %v", tt.Texts())
	}
	if tt.HasText("播放器：") || tt.HasText("当前状态") {
		t.Fatalf("speech panel mixed in the player snapshot: %v", tt.Texts())
	}
	if got := a.diagCardTitle(); got != "朗读诊断" {
		t.Fatalf("pure speech title = %q, want 朗读诊断", got)
	}
	a.diag.uiKinds["sound"] = true
	if got := a.diagCardTitle(); got != "朗读诊断" {
		t.Fatalf("speech + sound title = %q, want 朗读诊断", got)
	}
	delete(a.diag.uiKinds, "sound")

	// The speech card keeps its own operation and never borrows the media
	// player's snapshot as a fact.
	a.diag.uiSelected = speech
	a.diag.uiUnsure = false
	a.diag.uiFacts = []string{"播放器：已就绪", "字幕：已生成"}
	a.diagGenerateCard()
	card := a.diag.uiCardData
	if !card.selected || card.selectedOp.ID != speech {
		t.Fatalf("card did not keep the chosen speech operation: %+v", card)
	}
	if len(card.facts) != 0 {
		t.Fatalf("speech card mixed in the player snapshot: %v", card.facts)
	}

	tt.Frame()
	if tt.HasText("播放器：") || tt.HasText("当前状态") {
		t.Fatalf("speech card shows unrelated player facts: %v", tt.Texts())
	}
	if err := tt.Click("复制摘要"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if copied := tt.Clipboard(); strings.Contains(copied, "播放器：") {
		t.Fatalf("speech summary mixed in player facts:\n%s", copied)
	}
}

func TestDiagEvidenceCardAndCopyPresentConcreteOperation(t *testing.T) {
	ev, ok := diagDownloadEvidence["DL-RENAME-EACCES"]
	if !ok {
		t.Fatal("DL-RENAME-EACCES is missing from the download evidence table")
	}
	a, now := diagUIApp(t)
	id := a.diagStart("download", "播客音频")
	a.diagStep(id, "收到数据", "ok", "", "", "")
	*now = now.Add(time.Second)
	a.diagStep(id, ev.Stage, "failed", "DL-RENAME-EACCES", "磁盘", "")
	a.openDiagnosis("download", id)

	tt := newTester(a, 1120, 760)
	tt.Frame()
	if err := tt.Click("生成反馈卡"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"操作结果", ev.Stage, "技术摘要", ev.Technical, "下一步", ev.Hint, "DL-RENAME-EACCES"} {
		if !tt.HasText(want) && !strings.Contains(strings.Join(tt.Texts(), "\n"), want) {
			t.Fatalf("card misses %q: %v", want, tt.Texts())
		}
	}
	if err := tt.Click("复制摘要"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	copied := tt.Clipboard()
	for _, want := range []string{"操作结果  " + ev.Stage, "技术摘要  " + ev.Technical, "下一步  " + ev.Hint, "DL-RENAME-EACCES"} {
		if !strings.Contains(copied, want) {
			t.Fatalf("copied summary misses %q:\n%s", want, copied)
		}
	}
}

func TestDiagEvidenceRecoveredUnknownCancelledAndUnselected(t *testing.T) {
	ev, ok := diagDownloadEvidence["DL-RENAME-EACCES"]
	if !ok {
		t.Fatal("DL-RENAME-EACCES is missing from the download evidence table")
	}
	a, now := diagUIApp(t)

	// A failure followed by a confirmed success is recovered: the technical
	// evidence stays, but the next step does not claim it is still failing.
	recovered := a.diagStart("download", "播客音频")
	a.diagStep(recovered, "收到数据", "ok", "", "", "")
	*now = now.Add(time.Second)
	a.diagStep(recovered, ev.Stage, "failed", "DL-RENAME-EACCES", "磁盘", "")
	*now = now.Add(time.Second)
	a.diagStep(recovered, "已完成", "ok", "", "", "")
	a.openDiagnosis("download", recovered)
	a.diagGenerateCard()
	card := a.diag.uiCardData
	if !card.recovered {
		t.Fatal("recovered operation was not marked recovered")
	}
	if card.hint != "" && strings.Contains(card.hint, ev.Hint) {
		t.Fatalf("recovered card kept the failure next step: %q", card.hint)
	}
	if !strings.Contains(card.hint, "已恢复") || !strings.Contains(card.trail, "已恢复") {
		t.Fatalf("recovered card misses the recovery state: hint=%q trail=%q", card.hint, card.trail)
	}
	if !card.hasEvidence || card.evidence.Technical != ev.Technical {
		t.Fatalf("recovered card lost its technical evidence: %+v", card.evidence)
	}

	// A cancelled operation is labelled cancelled and does not get a failure
	// diagnosis.
	cancelled := a.diagStart("download", "课程音频")
	*now = now.Add(time.Second)
	a.diagStep(cancelled, "已取消", "cancelled", "", "", "")
	a.openDiagnosis("download", cancelled)
	a.diagGenerateCard()
	card = a.diag.uiCardData
	if !card.cancelled || card.hint == "" || !strings.Contains(card.hint, "已取消") {
		t.Fatalf("cancelled card state: cancelled=%v hint=%q", card.cancelled, card.hint)
	}
	if strings.Contains(card.hint, ev.Hint) {
		t.Fatalf("cancelled card borrowed a failure hint: %q", card.hint)
	}

	// A preset code without a table entry stays unknown; it is never turned
	// into a guessed technical cause.
	const unknownCode = "PLAY-OPEN"
	if _, ok := diagEvidenceFor(unknownCode); ok {
		t.Fatalf("%s gained evidence; pick an explicit code without a table entry", unknownCode)
	}
	unknown := a.diagStart("play", "本地播放")
	*now = now.Add(time.Second)
	a.diagStep(unknown, "无法播放", "failed", unknownCode, "播放器", "")
	a.openDiagnosis("play", unknown)
	a.diagGenerateCard()
	card = a.diag.uiCardData
	if !card.unknownTech || card.hasEvidence {
		t.Fatalf("unknown code was treated as evidence: %+v code=%q", card.evidence, card.code)
	}
	if diagCardOperationLine(card) != "未确认" || diagCardTechnicalLine(card) != "未分类" {
		t.Fatalf("unknown code wording: op=%q tech=%q", diagCardOperationLine(card), diagCardTechnicalLine(card))
	}
	if strings.Contains(card.hint, unknownCode) {
		t.Fatalf("unknown technical code leaked into the next step: %q", card.hint)
	}

	// With no candidate selected the card keeps the candidate range and does
	// not pick the newest operation as the cause.
	a.openDiagnosis("download", "")
	a.diag.uiSelected = ""
	a.diag.uiUnsure = false
	a.diagGenerateCard()
	card = a.diag.uiCardData
	if card.selected || card.hasEvidence || card.code != "" {
		t.Fatalf("unselected card picked an operation as cause: selected=%v evidence=%+v code=%q", card.selected, card.evidence, card.code)
	}
	if card.candidates < 2 {
		t.Fatalf("unselected card lost the candidate range: %d", card.candidates)
	}
	if !strings.Contains(diagCardSelectionLine(card), "未选择具体操作") ||
		!strings.Contains(diagCardSelectionLine(card), "候选") {
		t.Fatalf("unselected card wording: %q", diagCardSelectionLine(card))
	}
	copied := diagCardText(card)
	if strings.Contains(copied, "技术摘要") || strings.Contains(copied, "操作结果") || strings.Contains(copied, "最后正常步骤") {
		t.Fatalf("unselected summary claimed a concrete cause:\n%s", copied)
	}
	if !strings.Contains(copied, "未选择具体操作") {
		t.Fatalf("unselected summary lost the candidate range:\n%s", copied)
	}
}

func TestDiagEvidenceCardScreenshots(t *testing.T) {
	downloadEv, ok := diagDownloadEvidence["DL-RENAME-EACCES"]
	if !ok {
		t.Fatal("DL-RENAME-EACCES is missing from the download evidence table")
	}
	speechKey := diagSpeechCodeNoProgress
	speechEv, ok := diagSpeechEvidence[speechKey]
	if !ok {
		t.Fatalf("%s is missing from the speech evidence table", speechKey)
	}
	archLine := diagPlatformName() + " · " + runtime.GOARCH

	for _, size := range homeSizes {
		for _, dark := range []bool{false, true} {
			theme := "light"
			if dark {
				theme = "dark"
			}

			// Real download evidence: a temporary file was created, data was
			// received and the temporary file closed, then renaming it failed.
			dl, now := diagUIApp(t)
			dlID := dl.diagStart("download", "播客音频")
			dl.diagStep(dlID, diagHookStageDirReady, "running", "", "", "")
			*now = now.Add(time.Second)
			dl.diagStep(dlID, diagHookStageFileCreate, "running", "", "", "")
			*now = now.Add(time.Second)
			dl.diagStep(dlID, diagHookStageReceived, "running", "", "", "")
			*now = now.Add(time.Second)
			dl.diagStep(dlID, diagHookStageFileClose, "running", "", "", "")
			*now = now.Add(time.Second)
			dl.diagStep(dlID, downloadEv.Stage, "failed", "DL-RENAME-EACCES", "磁盘", "")
			dl.openDiagnosis("download", dlID)
			dl.diagGenerateCard()
			td := newTester(dl, size[0], size[1])
			td.SetDark(dark)
			for range 3 {
				td.Frame()
				td.Advance(100 * time.Millisecond)
			}
			td.Frame()
			for _, want := range []string{"下载诊断", "操作结果", downloadEv.Stage, "技术摘要", downloadEv.Technical, "下一步", downloadEv.Hint, "DL-RENAME-EACCES", diagHookStageFileCreate, archLine} {
				if !td.HasText(want) && !strings.Contains(strings.Join(td.Texts(), "\n"), want) {
					t.Fatalf("%v %s: download card misses %q: %v", size, theme, want, td.Texts())
				}
			}
			dlRect, ok := td.Find("复制摘要")
			if !ok {
				t.Fatalf("%v %s: download card copy button missing: %v", size, theme, td.Texts())
			}
			if dlRect.Y < 0 || dlRect.Y+dlRect.H > float32(size[1]) || dlRect.X < 0 || dlRect.X+dlRect.W > float32(size[0]) {
				t.Fatalf("%v %s: download card does not fit one screen: %+v", size, theme, dlRect)
			}
			saveScreenshot(t, td, "diag-evidence-download-"+theme, size)

			// Real speech evidence: synthesis finished, playback was requested,
			// then eight seconds passed without confirmed progress. Both 听单词/朗读
			// and 没有声音 are selected; the media player snapshot must not appear.
			sp, now := diagUIApp(t)
			spID := sp.diagStart("play", "单词朗读")
			*now = now.Add(time.Second)
			sp.diagStep(spID, "合成中", "running", "", "", "")
			*now = now.Add(time.Second)
			sp.diagStep(spID, "已合成", "ok", "", "", "")
			sp.diagStep(spID, diagHookStageRequested, "waiting", "", "", "")
			*now = now.Add(8 * time.Second)
			sp.diagStep(spID, speechEv.Stage, "waiting", speechKey, "", "")
			sp.openDiagnosis("speech", spID)
			sp.diag.uiKinds["sound"] = true
			sp.diag.uiFacts = []string{"播放器：已就绪"}
			sp.diagGenerateCard()
			if got := sp.diag.uiCardData.title; got != "朗读诊断" {
				t.Fatalf("%v %s: speech card title = %q", size, theme, got)
			}
			if !strings.Contains(sp.diag.uiCardData.trail, "已合成") ||
				!strings.Contains(sp.diag.uiCardData.trail, diagHookStageRequested) ||
				!strings.Contains(sp.diag.uiCardData.trail, "8 秒") {
				t.Fatalf("%v %s: speech trail is not the real 8-second sequence: %q", size, theme, sp.diag.uiCardData.trail)
			}
			ts := newTester(sp, size[0], size[1])
			ts.SetDark(dark)
			for range 3 {
				ts.Frame()
				ts.Advance(100 * time.Millisecond)
			}
			ts.Frame()
			for _, want := range []string{"朗读诊断", "操作结果", speechEv.Stage, "技术摘要", speechEv.Technical, "下一步", speechEv.Hint, speechKey, archLine} {
				if !ts.HasText(want) && !strings.Contains(strings.Join(ts.Texts(), "\n"), want) {
					t.Fatalf("%v %s: speech card misses %q: %v", size, theme, want, ts.Texts())
				}
			}
			if ts.HasText("播放器：") || ts.HasText("当前状态") {
				t.Fatalf("%v %s: speech card mixed in the player snapshot: %v", size, theme, ts.Texts())
			}
			rect, ok := ts.Find("复制摘要")
			if !ok {
				t.Fatalf("%v %s: speech card copy button missing: %v", size, theme, ts.Texts())
			}
			if rect.Y < 0 || rect.Y+rect.H > float32(size[1]) || rect.X < 0 || rect.X+rect.W > float32(size[0]) {
				t.Fatalf("%v %s: speech card does not fit one screen: %+v", size, theme, rect)
			}
			saveScreenshot(t, ts, "diag-evidence-speech-"+theme, size)
		}
	}
}

func TestDiagResolvedWaitingAndCancelAreNotCurrentFailure(t *testing.T) {
	ev, ok := diagSpeechEvidence[diagSpeechCodeNoProgress]
	if !ok {
		t.Fatalf("%s is missing from the speech evidence table", diagSpeechCodeNoProgress)
	}
	a, now := diagUIApp(t)
	id := a.diagStart("play", "单词朗读")
	*now = now.Add(time.Second)
	a.diagStep(id, "合成中", "running", "", "", "")
	*now = now.Add(time.Second)
	a.diagStep(id, "已合成", "ok", "", "", "")
	a.diagStep(id, diagHookStageRequested, "waiting", "", "", "")
	*now = now.Add(8 * time.Second)
	a.diagStep(id, ev.Stage, "waiting", diagSpeechCodeNoProgress, "", "")
	*now = now.Add(time.Second)
	a.diagStep(id, diagHookStagePlaying, "ok", "", "", "")

	a.openDiagnosis("speech", id)
	a.diagGenerateCard()
	card := a.diag.uiCardData
	if card.code != "" || card.hasEvidence || card.unknownTech {
		t.Fatalf("resolved unconfirmed wait is still current evidence: code=%q evidence=%+v unknown=%v", card.code, card.evidence, card.unknownTech)
	}
	if card.abnormal != "没有未恢复的异常步骤" || !strings.Contains(card.normal, diagHookStagePlaying) {
		t.Fatalf("resolved wait stayed current abnormal: normal=%q abnormal=%q", card.normal, card.abnormal)
	}
	if !strings.Contains(card.trail, ev.Stage) || !strings.Contains(card.trail, diagSpeechCodeNoProgress) ||
		!strings.Contains(card.trail, diagHookStagePlaying) {
		t.Fatalf("detail trail lost the resolved wait or later progress: %q", card.trail)
	}
	if strings.Contains(card.hint, "8 秒内未确认播放进度") {
		t.Fatalf("resolved wait kept the unconfirmed next step: %q", card.hint)
	}
	if diagCardOperationLine(card) != "" || diagCardTechnicalLine(card) != "" {
		t.Fatalf("resolved wait still renders evidence rows: op=%q tech=%q", diagCardOperationLine(card), diagCardTechnicalLine(card))
	}
	copied := diagCardText(card)
	if strings.Contains(copied, "技术摘要") || strings.Contains(copied, "操作结果") {
		t.Fatalf("resolved wait summary still claims current technical evidence:\n%s", copied)
	}

	// A cancelled step followed by confirmed progress is also resolved, not a
	// current error or a reason to backtrack a historical code.
	cancelID := a.diagStart("play", "例句朗读")
	*now = now.Add(time.Second)
	a.diagStep(cancelID, "播放已停止", "cancelled", diagSpeechCodeStopped, "", "")
	*now = now.Add(time.Second)
	a.diagStep(cancelID, diagHookStagePlaying, "ok", "", "", "")
	a.openDiagnosis("speech", cancelID)
	a.diagGenerateCard()
	card = a.diag.uiCardData
	if card.code != "" || card.hasEvidence || card.unknownTech {
		t.Fatalf("resolved cancelled step is still current evidence: code=%q evidence=%+v unknown=%v", card.code, card.evidence, card.unknownTech)
	}
	if card.abnormal != "没有未恢复的异常步骤" {
		t.Fatalf("resolved cancelled step stayed current abnormal: %q", card.abnormal)
	}
	if !strings.Contains(card.trail, "播放已停止") || !strings.Contains(card.trail, diagSpeechCodeStopped) {
		t.Fatalf("detail trail lost the cancelled step: %q", card.trail)
	}
}
