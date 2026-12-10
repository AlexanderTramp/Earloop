package desktop

import (
	"strings"
	"testing"

	"earloop/internal/progress"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

func TestSubtitleCorrectionEntryMovedToPlayback(t *testing.T) {
	a := studyApp(t)
	a.setMode(study.Watch)
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleMenuButton, "更多字幕操作"); !ok {
		t.Fatal("the subtitle panel must offer subtitle correction")
	}
	if err := tt.Click("更多字幕操作"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("纠正整集断句"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.subtitleFixOpen || !tt.HasText("纠正整集字幕断句") {
		t.Fatal("the correction modal did not open")
	}
	saveScreenshot(t, tt, "subtitle-fix-modal", [2]int{1340, 900})
	a.subtitleFixOpen = false
}

func TestSubtitleCorrectionSharesTheViewMenuRow(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a := studyApp(t)
		a.setMode(study.Watch)
		tt := ui.NewTester(a.view, size[0], size[1])
		tt.Frame()
		fix, ok := tt.AccessByRole(ui.RoleMenuButton, "更多字幕操作")
		if !ok {
			t.Fatalf("%v: the correction button is missing", size)
		}
		search, ok := tt.AccessByRole(ui.RoleTextField, "字幕搜索")
		if !ok {
			t.Fatalf("%v: the subtitle search is missing", size)
		}
		view, ok := tt.AccessByRole(ui.RoleMenuButton, "面板视图")
		if !ok {
			t.Fatalf("%v: the view menu is missing", size)
		}
		if fix.Bounds.Y+fix.Bounds.H/2 != view.Bounds.Y+view.Bounds.H/2 {
			t.Fatalf("%v: correction %+v is not in the row of the view menu %+v", size, fix.Bounds, view.Bounds)
		}
		if search.Bounds.Y < view.Bounds.Y+view.Bounds.H {
			t.Fatalf("%v: the search %+v is not under the view menu %+v", size, search.Bounds, view.Bounds)
		}
		if search.Bounds.W < 120 {
			t.Fatalf("%v: the search is squeezed to %v", size, search.Bounds.W)
		}
		saveScreenshot(t, tt, "subtitle-fix-tab-row", size)
	}
}

func TestManualBoundarySplitRewritesOneSentence(t *testing.T) {
	a := studyApp(t)
	a.setMode(study.Watch)
	a.player.Pause()
	item := a.item()
	seg := item.Episode.Segments[1]
	seg.Text = "Beijing. The water stretches calmly"
	seg.Start, seg.End = 10, 14
	seg.Translation = "北京。水面平静地铺展开来"
	item.Episode.Segments[1] = seg
	oldVersion := item.Episode.TranscriptVersion
	before := len(item.Episode.Segments)
	if after := boundarySplitPoints(seg.Text); len(after) < 2 || after[0] != "Beijing" {
		t.Fatalf("split points = %v", after)
	}
	if cut := boundaryCut(seg.Text, 1); strings.TrimSpace(seg.Text[:cut]) != "Beijing." {
		t.Fatalf("cut leaves %q", seg.Text[:cut])
	}
	a.openBoundaryFix(1)
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	saveScreenshot(t, tt, "boundary-fix-dialog", [2]int{1340, 900})
	a.applyBoundaryFix(1)
	if item.Episode.TranscriptVersion == oldVersion || len(item.Episode.Segments) != before+1 {
		t.Fatalf("transcript not rewritten: %+v", item.Episode)
	}
	segs := item.Episode.Segments
	if segs[1].Text != "Beijing." || segs[2].Text != "The water stretches calmly" {
		t.Fatalf("unexpected split: %q / %q", segs[1].Text, segs[2].Text)
	}
	if segs[1].End <= segs[1].Start || segs[1].End >= segs[2].End || segs[2].Start != segs[1].End {
		t.Fatalf("split times are not contiguous: %+v", segs[1:3])
	}
	if segs[1].Translation != "" || segs[2].Translation != "" {
		t.Fatal("a split sentence must not carry the whole translation")
	}
	a.undoSegmentation()
	if item.Episode.TranscriptVersion != oldVersion || len(item.Episode.Segments) != len(segs)-1 || item.Episode.Segments[1].Text != seg.Text {
		t.Fatalf("undo did not restore the sentence: %+v", item.Episode.Segments[1])
	}
}

func TestWholeEpisodeCorrectionMigratesAndUndoes(t *testing.T) {
	a := studyApp(t)
	a.setMode(study.Watch)
	item := a.item()
	segs := item.Episode.Segments
	oldVersion := item.Episode.TranscriptVersion
	a.player.Pause()

	item.Session.SegmentID = segs[2].ID
	a.loadDraft()
	a.answer = "draft two"
	a.saveDraft()
	item.Session.FillAttempts = map[string]*study.FillAttempt{segs[2].ID: {Prompt: segs[2].Text, Answers: [2]string{"x"}}}
	if err := a.store.Bookmark(item.Episode, segs[1].ID, true); err != nil {
		t.Fatal(err)
	}
	a.bookmarks = map[string]bool{segs[1].ID: true}
	record := progress.Record{Dictated: map[string]bool{segs[2].ID: true}}
	if err := a.store.SaveRecord(item.Episode.ID, record); err != nil {
		t.Fatal(err)
	}
	a.learn = learning{episodeID: item.Episode.ID, record: record}
	card := study.SentenceReview{ReviewKey: study.ReviewKey{EpisodeID: item.Episode.ID, Version: oldVersion, SegmentID: segs[2].ID}, Prompt: segs[2], Status: study.ReviewPending}
	if err := a.store.SaveReviews([]study.SentenceReview{card}, nil); err != nil {
		t.Fatal(err)
	}
	a.loadReviews()

	merged := []study.Segment{study.MergeSegmentRange(segs, 0, 1), segs[2], study.MergeSegmentRange(segs, 3, 4)}
	mapping := map[string]string{segs[0].ID: merged[0].ID, segs[1].ID: merged[0].ID, segs[2].ID: merged[1].ID, segs[3].ID: merged[2].ID, segs[4].ID: merged[2].ID}
	if !a.commitTranscriptRewrite(merged, mapping, "done") {
		t.Fatal(a.segmentation.message)
	}
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()

	if item.Episode.TranscriptVersion == oldVersion || len(item.Episode.Segments) != 3 {
		t.Fatalf("transcript was not rewritten: %+v", item.Episode)
	}
	merged = item.Episode.Segments
	if merged[0].ID != segs[0].ID || merged[0].End != segs[1].End || merged[2].Start != segs[3].Start {
		t.Fatalf("merged segments lost source identity or times: %+v", merged)
	}
	if item.Session.SegmentID != segs[2].ID || item.Session.Drafts[segs[2].ID] != "draft two" {
		t.Fatalf("session draft was not carried over: %+v", item.Session)
	}
	if _, ok := item.Session.FillAttempts[segs[2].ID]; !ok {
		t.Fatal("assisted attempt was lost")
	}
	if !a.bookmarks[segs[0].ID] {
		t.Fatal("bookmark was not moved to the merged sentence")
	}
	if !a.learn.record.Dictated[segs[2].ID] {
		t.Fatal("learning record was not carried over")
	}
	if len(a.review.cards) != 1 || a.review.cards[0].Version != item.Episode.TranscriptVersion {
		t.Fatalf("review card was not rebound: %+v", a.review.cards)
	}

	a.undoSegmentation()
	if item.Episode.TranscriptVersion != oldVersion || len(item.Episode.Segments) != len(segs) {
		t.Fatalf("undo did not restore the transcript: %+v", item.Episode)
	}
	if item.Session.Drafts[segs[2].ID] != "draft two" || !a.bookmarks[segs[1].ID] || !a.learn.record.Dictated[segs[2].ID] {
		t.Fatal("undo did not restore the session, bookmark and record")
	}
	if len(a.review.cards) == 1 && a.review.cards[0].Version != oldVersion {
		t.Fatalf("undo did not restore the review version: %+v", a.review.cards)
	}
}
