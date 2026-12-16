package desktop

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"earloop/internal/progress"
	"earloop/internal/study"
	"earloop/internal/tools"
	"earloop/internal/transcribe"
	"github.com/egoist/mygo/ui"
)

const retranscribedSRT = `1
00:00:00,000 --> 00:00:04,000
Fresh opening line.

2
00:00:04,000 --> 00:00:09,000
Fresh second line.

3
00:00:09,000 --> 00:00:14,000
Fresh third line.

4
00:00:14,000 --> 00:00:20,000
Fresh fourth line.

5
00:00:20,000 --> 00:00:27,000
Fresh closing line.
`

func retranscribeApp(t *testing.T) *app {
	t.Helper()
	a := studyApp(t)
	installFakeTools(t, a)
	a.prefs.Model = "base.en"
	a.jobPrefs = preferences{Transcribe: true, Model: "base.en"}
	a.setMode(study.Watch)
	a.player.Pause()
	item := a.item()
	segs := item.Episode.Segments
	for i := range segs {
		segs[i].Translation = fmt.Sprintf("旧译文 %d", i+1)
	}
	item.Episode.Segments = segs
	item.Episode.Source = "YouTube · 中文频道"
	item.Episode.SourceURL = "https://example.test/video"
	item.Episode.SubtitleSource = "自动转写（Whisper base）"
	item.Session.SegmentID = segs[1].ID
	item.Session.Position = 4
	item.Session.Drafts = map[string]string{segs[1].ID: "draft two"}
	item.Session.FillAttempts = map[string]*study.FillAttempt{segs[2].ID: {Prompt: segs[2].Text, Answers: [2]string{"x"}}}
	if err := a.store.SaveEpisode(item.Episode); err != nil {
		t.Fatal(err)
	}
	if err := a.store.SaveSession(item.Episode.ID, item.Session); err != nil {
		t.Fatal(err)
	}
	a.loadDraft()
	if err := a.store.Bookmark(item.Episode, segs[0].ID, true); err != nil {
		t.Fatal(err)
	}
	a.bookmarks = map[string]bool{segs[0].ID: true}
	record := progress.Record{Dictated: map[string]bool{segs[2].ID: true}}
	if err := a.store.SaveRecord(item.Episode.ID, record); err != nil {
		t.Fatal(err)
	}
	a.learn = learning{episodeID: item.Episode.ID, record: record}
	card := study.SentenceReview{
		ReviewKey: study.ReviewKey{EpisodeID: item.Episode.ID, Version: item.Episode.TranscriptVersion, SegmentID: segs[1].ID},
		Prompt:    segs[1], Status: study.ReviewPending,
	}
	if err := a.store.SaveReviews([]study.SentenceReview{card}, nil); err != nil {
		t.Fatal(err)
	}
	a.loadReviews()
	t.Setenv("ASR_SUBTITLES", retranscribedSRT)
	return a
}

func openRetranscribe(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if err := tt.Click("更多字幕操作"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("重新转写字幕"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
}

func TestRetranscribeDialogAppliesAndUndoesInBothSizes(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := retranscribeApp(t)
			item := a.item()
			oldEpisode, oldSession := item.Episode, item.Session
			oldSegs := append([]study.Segment(nil), item.Episode.Segments...)
			oldVersion := item.Episode.TranscriptVersion
			player := a.player
			tt := ui.NewTester(a.view, size[0], size[1])
			tt.Frame()
			openRetranscribe(t, tt)
			if !tt.HasText("重新转写字幕") || !tt.HasText("自动识别") || !tt.HasText("英语") || !tt.HasText("中文") {
				t.Fatalf("%v: retranscription dialog or language choices missing", size)
			}
			for _, label := range []string{"自动识别", "英语", "中文", "开始转写"} {
				r, ok := tt.Find(label)
				if !ok || r.X < 0 || r.Y < 0 || r.X+r.W > float32(size[0]) || r.Y+r.H > float32(size[1]) {
					t.Fatalf("%v: dialog control %q overflows the window: %+v", size, label, r)
				}
			}
			saveScreenshot(t, tt, "retranscribe-dialog", size)
			if a.retr.language != transcribe.Auto {
				t.Fatalf("%v: default language = %q", size, a.retr.language)
			}
			if err := tt.Click("英语"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if a.retr.language != "en" {
				t.Fatalf("%v: language choice was not taken: %q", size, a.retr.language)
			}
			if err := tt.Click("自动识别"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if a.retr.language != transcribe.Auto {
				t.Fatalf("%v: auto choice was not taken: %q", size, a.retr.language)
			}
			if err := tt.Click("开始转写"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if !tt.HasText("应用新字幕") || !tt.HasText("已生成 5 句") {
				t.Fatalf("%v: finished result is not offered for confirmation: %+v", size, a.retr.job)
			}
			for _, label := range []string{"应用新字幕", "放弃结果"} {
				r, ok := tt.Find(label)
				if !ok || r.X < 0 || r.Y < 0 || r.X+r.W > float32(size[0]) || r.Y+r.H > float32(size[1]) {
					t.Fatalf("%v: result control %q overflows the window: %+v", size, label, r)
				}
			}
			if got := a.item().Episode; got.TranscriptVersion != oldVersion || got.Segments[0].Text != oldSegs[0].Text || got.Segments[0].Translation != oldSegs[0].Translation {
				t.Fatalf("%v: the old transcript changed before confirmation: %+v", size, got)
			}
			saveScreenshot(t, tt, "retranscribe-ready", size)
			if err := tt.Click("应用新字幕"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if a.retr.open || tt.HasText("重新转写字幕") {
				t.Fatalf("%v: the dialog did not close after applying", size)
			}
			item = a.item()
			newSegs := item.Episode.Segments
			if item.Episode.TranscriptVersion == oldVersion || len(newSegs) != 5 || !strings.HasPrefix(newSegs[0].Text, "Fresh") {
				t.Fatalf("%v: transcript not replaced: %+v", size, item.Episode)
			}
			for i, seg := range newSegs {
				if seg.Translation != "" || len(seg.SourceCues) != 0 {
					t.Fatalf("%v: new sentence %d kept an old translation or subtitle cue: %+v", size, i, seg)
				}
			}
			if item.Episode.ID != oldEpisode.ID || item.Episode.Source != oldEpisode.Source || item.Episode.SourceURL != oldEpisode.SourceURL || a.player != player {
				t.Fatalf("%v: episode identity, subscription source or player changed", size)
			}
			if item.Session.SegmentID != newSegs[1].ID || item.Session.Drafts[newSegs[1].ID] != "draft two" {
				t.Fatalf("%v: session or draft was not mapped by time: %+v", size, item.Session)
			}
			if _, ok := item.Session.FillAttempts[newSegs[2].ID]; !ok {
				t.Fatalf("%v: assisted attempt was not mapped: %+v", size, item.Session.FillAttempts)
			}
			if !a.bookmarks[newSegs[0].ID] || !a.learn.record.Dictated[newSegs[2].ID] {
				t.Fatalf("%v: bookmark or learning record was not mapped", size)
			}
			if len(a.review.cards) != 1 || a.review.cards[0].Version != item.Episode.TranscriptVersion || a.review.cards[0].SegmentID != newSegs[1].ID {
				t.Fatalf("%v: review card was not rebased: %+v", size, a.review.cards)
			}
			// A late translation for the old version must not touch the new transcript.
			a.applyTranslationsAs(item.Episode.ID, oldVersion, []string{oldSegs[1].ID}, []string{"过期译文"}, false)
			if a.item().Episode.Segments[1].Translation != "" {
				t.Fatalf("%v: an old version's translation leaked into the new transcript", size)
			}
			if a.segmentation.undo == nil {
				t.Fatalf("%v: applying did not leave an undo", size)
			}
			if err := tt.Click("更多字幕操作"); err != nil {
				t.Fatal(err)
			}
			if err := tt.ChooseMenuItem("撤销上次纠正"); err != nil {
				t.Fatalf("%v: undo is not offered: %v", size, err)
			}
			tt.Frame()
			item = a.item()
			if item.Episode.TranscriptVersion != oldVersion || item.Episode.Segments[0].Text != oldSegs[0].Text || item.Episode.Segments[0].Translation != oldSegs[0].Translation {
				t.Fatalf("%v: undo did not restore the old transcript: %+v", size, item.Episode)
			}
			if item.Session.SegmentID != oldSession.SegmentID || item.Session.Drafts[oldSession.SegmentID] != "draft two" {
				t.Fatalf("%v: undo did not restore the session: %+v", size, item.Session)
			}
			if !a.bookmarks[oldSegs[0].ID] || !a.learn.record.Dictated[oldSegs[2].ID] {
				t.Fatalf("%v: undo did not restore bookmark and learning record", size)
			}
			if len(a.review.cards) != 1 || a.review.cards[0].Version != oldVersion || a.review.cards[0].SegmentID != oldSegs[1].ID {
				t.Fatalf("%v: undo did not restore the review card: %+v", size, a.review.cards)
			}
			if a.player != player {
				t.Fatalf("%v: undo changed the player", size)
			}
		})
	}
}

func TestChineseTitleEnglishAudioIsAutoDetectedNotForcedChinese(t *testing.T) {
	a := newImportTestApp(t, podcastServer(t))
	installFakeTools(t, a)
	log := t.TempDir() + "/crisp-args"
	t.Setenv("CRISP_ARGS_FILE", log)
	t.Setenv("ASR_SUBTITLES", "1\n00:00:00,000 --> 00:00:02,000\nEnglish from the audio.\n\n")
	path := writeMedia(t, "中文标题的英语节目.wav", testWAV())
	out, err := a.workPaths(context.Background(), func(string) {}, []string{path})
	if err != nil || len(out.episodes) != 1 {
		t.Fatalf("import = %+v, %v", out, err)
	}
	ep := out.episodes[0].episode
	if !strings.Contains(ep.SubtitleSource, "Whisper base）") {
		t.Fatalf("auto detection must use the multilingual model when the chosen one is English-only: %s", ep.SubtitleSource)
	}
	args, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(args), "-l auto") || strings.Contains(string(args), "-l zh") || strings.Contains(string(args), "--prompt") || strings.Contains(string(args), "普通话") {
		t.Fatalf("a Chinese title must not force Chinese or its prompt; crisp args: %q", args)
	}
	engine, model, err := a.speechEngine(withPrefs(context.Background(), a.jobPrefs), func(string) {}, "en")
	if err != nil {
		t.Fatal(err)
	}
	if engine.Language != "en" || engine.Prompt != "" || model != "base.en" {
		t.Fatalf("explicit English must not carry a Chinese prompt: engine=%+v model=%s", engine, model)
	}
	zhEngine, zhModel, err := a.speechEngine(withPrefs(context.Background(), a.jobPrefs), func(string) {}, "zh")
	if err != nil {
		t.Fatal(err)
	}
	if zhEngine.Language != "zh" || zhEngine.Prompt == "" || strings.Contains(zhEngine.Prompt, "Traditional") || zhModel != "base" {
		t.Fatalf("explicit Chinese uses its prompt and multilingual model: engine=%+v model=%s", zhEngine, zhModel)
	}
}

func TestRetranscribeFailureCanRetryAndChangesNothingUntilApplied(t *testing.T) {
	a := retranscribeApp(t)
	old := a.item().Episode
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	openRetranscribe(t, tt)
	t.Setenv("ASR_FAIL", "model missing")
	if err := tt.Click("开始转写"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("重试") || !strings.Contains(a.retr.job.status, "转写失败") {
		t.Fatalf("failure must be reported with retry: %+v", a.retr.job)
	}
	if got := a.item().Episode; got.TranscriptVersion != old.TranscriptVersion || got.Segments[0].Text != old.Segments[0].Text {
		t.Fatalf("a failed retranscription changed the transcript: %+v", got)
	}
	t.Setenv("ASR_FAIL", "")
	if err := tt.Click("重试"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("应用新字幕") {
		t.Fatalf("retry did not produce a preview: %+v", a.retr.job)
	}
	if got := a.item().Episode; got.TranscriptVersion != old.TranscriptVersion || got.Segments[0].Text != old.Segments[0].Text {
		t.Fatalf("a preview changed the transcript: %+v", got)
	}
}

func TestRetranscribeCancelDuplicateAndStaleGuards(t *testing.T) {
	a := retranscribeApp(t)
	basis, err := a.episodeSegmentationBasis()
	if err != nil {
		t.Fatal(err)
	}
	cancelled := false
	job := &retranscribeJob{
		cancel: func() { cancelled = true }, basis: basis, running: true, status: "正在转写 10%（整集）",
	}
	a.retr.job = job
	a.retr.open = true
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	if !tt.HasText("正在转写 10%（整集）") || !tt.HasText("取消转写") {
		t.Fatal("progress and cancel are not shown while a job runs")
	}
	a.startRetranscription()
	if a.retr.job != job {
		t.Fatal("a second start replaced the running job")
	}
	if err := tt.Click("取消转写"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !cancelled || !job.cancelling || job.status != "正在取消…" || !tt.HasText("正在取消…") {
		t.Fatalf("cancel did not reach the running job: %+v", job)
	}
	a.finishRetranscription(job, []study.Segment{{ID: "late", Start: 0, End: 1, Text: "Late"}}, nil, "", context.Canceled)
	if job.running || job.segments != nil || job.status != "已取消，当前字幕保持不变。" {
		t.Fatalf("cancel did not keep the old transcript: %+v", job)
	}
	if got := a.item().Episode.Segments[0].Text; got != "This is the synthetic opening context." {
		t.Fatalf("cancelled job changed the transcript: %q", got)
	}
	// A result for a transcript that has since changed is dropped instead of written back.
	stale := &retranscribeJob{basis: basis, running: true, status: "正在准备语音识别…"}
	a.retr.job = stale
	a.item().Episode.Segments[0].Text = "Changed while transcribing."
	a.finishRetranscription(stale, []study.Segment{{ID: "new", Start: 0, End: 1, Text: "Stale"}}, nil, "自动转写（Whisper base）", nil)
	if stale.running || stale.segments != nil || !strings.Contains(stale.status, "字幕已变化") {
		t.Fatalf("stale recognition result was accepted: %+v", stale)
	}
	if got := a.item().Episode.Segments[0].Text; got != "Changed while transcribing." {
		t.Fatalf("stale result overwrote the transcript: %q", got)
	}
}

func TestRetranscriptionMapsSegmentsByTimeOverlap(t *testing.T) {
	old := []study.Segment{
		{ID: "a", Start: 0, End: 4},
		{ID: "b", Start: 4, End: 10},
	}
	next := []study.Segment{
		{ID: "x", Start: 0, End: 5},
		{ID: "y", Start: 5, End: 8},
		{ID: "z", Start: 8, End: 12},
	}
	if got := mapSegmentsByTime(old, next); got["a"] != "x" || got["b"] != "y" {
		t.Fatalf("mapping = %+v", got)
	}
}

func TestAutoDetectionUsesMultilingualModelForConsent(t *testing.T) {
	a := &app{dataDir: t.TempDir(), prefs: preferences{Model: "small.en"}}
	model := asrModelFor(a.prefs.Model, transcribe.Auto)
	labels, size := a.missingLarge([]string{tools.CrispASR, "model:" + model})
	if model != "small" || len(labels) != 1 || labels[0] != "语音识别模型 small" || size < largeComponent {
		t.Fatalf("auto detection must ask for the multilingual model: model=%q labels=%v size=%d", model, labels, size)
	}
}

func TestRetranscriptionOnlyContinuesExplicitFullTranslation(t *testing.T) {
	for _, tc := range []struct {
		name      string
		intent    string
		wantCalls bool
	}{
		{"old translations without a full request", "", false},
		{"paused full request", intentPaused, false},
		{"full request", intentFull, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tr := &echoTranslator{}
			a := retranscribeApp(t)
			a.fakeTranslator = tr
			id := a.item().Episode.ID
			if tc.intent != "" {
				a.setTranslationIntent(id, tc.intent)
			}
			basis, err := a.episodeSegmentationBasis()
			if err != nil {
				t.Fatal(err)
			}
			next := []study.Segment{
				{ID: "new-1", Start: 0, End: 4, Text: "Fresh opening line."},
				{ID: "new-2", Start: 4, End: 9, Text: "Fresh second line."},
				{ID: "new-3", Start: 9, End: 14, Text: "Fresh third line."},
				{ID: "new-4", Start: 14, End: 20, Text: "Fresh fourth line."},
				{ID: "new-5", Start: 20, End: 27, Text: "Fresh closing line."},
			}
			a.retr.job = &retranscribeJob{
				basis: basis, segments: next, mapping: mapSegmentsByTime(basis.source, next),
				origin: "自动转写（Whisper base）", status: "ready",
			}
			a.applyRetranscription()
			if a.retr.job != nil {
				t.Fatalf("apply did not close the job: %+v", a.retr.job)
			}
			if got := tr.calls > 0; got != tc.wantCalls {
				t.Fatalf("translation requested = %v (%d calls), want %v", got, tr.calls, tc.wantCalls)
			}
			segs := a.item().Episode.Segments
			if tc.wantCalls {
				if segs[0].Translation == "" || untranslated(a.item().Episode) != 0 {
					t.Fatalf("the full request did not translate the new sentences: %+v", segs)
				}
			} else if segs[0].Translation != "" || len(a.tr.queue) != 0 || a.tr.running {
				t.Fatalf("old translations alone started a translation: %+v, queue=%v", segs, a.tr.queue)
			}
		})
	}
}

func TestSegmentationRewriteKeepsProgressiveRecognitionPending(t *testing.T) {
	a := studyApp(t)
	a.setMode(study.Watch)
	a.player.Pause()
	item := a.item()
	item.Episode.Pending = &study.Pending{Done: 2, Total: 5, Reached: true}
	merged := append([]study.Segment(nil), item.Episode.Segments...)
	if !a.commitTranscriptRewriteAs(merged, nil, "subtitle split", "") {
		t.Fatalf("commit failed: %s", a.segmentation.message)
	}
	pending := a.item().Episode.Pending
	if pending == nil || pending.Done != 2 || pending.Total != 5 || !pending.Reached {
		t.Fatalf("ordinary rewrite cleared pending recognition: %+v", pending)
	}
}

func TestRetranscribeCancelDiscardsLateSuccessAndReleasesContext(t *testing.T) {
	a := retranscribeApp(t)
	basis, err := a.episodeSegmentationBasis()
	if err != nil {
		t.Fatal(err)
	}
	released := false
	job := &retranscribeJob{
		cancel: func() { released = true }, basis: basis, running: true, status: "正在转写 30%（整集）",
	}
	a.retr.job = job
	a.retr.open = true
	a.cancelRetranscription()
	if !released || !job.cancelled || !job.cancelling {
		t.Fatalf("cancel did not mark or release the job: %+v", job)
	}
	a.finishRetranscription(job, []study.Segment{{ID: "late", Start: 0, End: 1, Text: "Late success"}}, nil, "自动转写（Whisper base）", nil)
	if job.running || job.cancelling || job.segments != nil || job.status != "已取消，当前字幕保持不变。" {
		t.Fatalf("a late successful result was accepted after cancel: %+v", job)
	}
	if releasedAgain := job.cancel == nil; !releasedAgain {
		t.Fatalf("finish did not release the job context: %+v", job)
	}
	// A progress update arriving after completion must not overwrite the result.
	a.retranscriptionProgress(job, "正在转写 80%（整集）")
	if job.status != "已取消，当前字幕保持不变。" {
		t.Fatalf("late progress overwrote the finished state: %q", job.status)
	}
	// While cancelling, progress must not overwrite the cancelling state either.
	pending := &retranscribeJob{basis: basis, running: true, cancelling: true, status: "正在取消…"}
	a.retr.job = pending
	a.retranscriptionProgress(pending, "正在转写 60%（整集）")
	if pending.status != "正在取消…" {
		t.Fatalf("progress overwrote the cancelling state: %q", pending.status)
	}
}

func TestRetranscribePausesPlaybackSoResultCanBeApplied(t *testing.T) {
	a := retranscribeApp(t)
	a.player.Play()
	if !a.player.Playing() {
		t.Fatal("fixture could not start playback")
	}
	oldVersion := a.item().Episode.TranscriptVersion
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	openRetranscribe(t, tt)
	if err := tt.Click("开始转写"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.player.Playing() {
		t.Fatal("starting a retranscription did not pause current playback")
	}
	if !tt.HasText("应用新字幕") {
		t.Fatalf("finished result is not offered: %+v", a.retr.job)
	}
	if err := tt.Click("应用新字幕"); err != nil {
		t.Fatalf("apply failed after pausing playback: %v", err)
	}
	tt.Frame()
	if a.retr.open || a.item().Episode.TranscriptVersion == oldVersion {
		t.Fatalf("the finished result could not be applied: open=%v job=%+v", a.retr.open, a.retr.job)
	}
}
