package library

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/egoist/mygo/plugins/sqlite"

	"earloop/internal/progress"
	"earloop/internal/study"
)

func TestReopenAndTranscriptReplacement(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.sqlite")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ep := study.Episode{ID: "episode", Title: "Test", TranscriptVersion: "version-1", Segments: []study.Segment{{ID: "sentence-1", Text: "fill me in", Start: 1, End: 3}}}
	if err = s.SaveEpisode(ep); err != nil {
		t.Fatal(err)
	}
	session := study.Session{SegmentID: "sentence-1", Position: 2, Mode: study.Dictation, Rate: .75, Drafts: map[string]string{"sentence-1": "fill in"}}
	if err = s.SaveSession(ep.ID, session); err != nil {
		t.Fatal(err)
	}
	if err = s.Bookmark(ep, "sentence-1", true); err != nil {
		t.Fatal(err)
	}
	if err = s.SaveReviews(nil, &Attempt{EpisodeID: ep.ID, Version: ep.TranscriptVersion, SegmentID: "sentence-1", Answer: "fill in", Grade: study.GradeDictation("fill me in", "fill in")}); err != nil {
		t.Fatal(err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	items, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Session.Position != 2 || items[0].Session.Mode != study.Dictation || items[0].Session.Drafts["sentence-1"] != "fill in" {
		t.Fatalf("lost state: %+v", items)
	}
	// Saving a translation must keep the same practice session.
	ep.Segments[0].Translation = "告诉我详情"
	if err = s.SaveEpisode(ep); err != nil {
		t.Fatal(err)
	}
	items, _ = s.List()
	if items[0].Session.Position != 2 {
		t.Fatal("translation reset session")
	}
	ep.TranscriptVersion = "version-2"
	ep.Segments[0].ID = "sentence-2"
	if err = s.SaveEpisode(ep); err != nil {
		t.Fatal(err)
	}
	items, _ = s.List()
	if items[0].Session.SegmentID != "" || len(items[0].Session.Drafts) > 0 {
		t.Fatal("old practice attached to new version")
	}
	marks, err := s.Bookmarks(ep)
	if err != nil || len(marks) != 0 {
		t.Fatalf("old bookmark attached to new transcript: %+v %v", marks, err)
	}
	rows, err := s.db.Query(t.Context(), `SELECT COUNT(*) FROM transcript_versions`)
	if err != nil {
		t.Fatal(err)
	}
	if rows.Values[0][0] != int64(2) {
		t.Fatalf("versions not archived: %+v", rows.Values)
	}
	rows, err = s.db.Query(t.Context(), `SELECT version,segment_id FROM attempts`)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows.Values) != 1 || rows.Values[0][0] != "version-1" || rows.Values[0][1] != "sentence-1" {
		t.Fatal("attempt lost its source identity")
	}
}

func TestShowsKeepImportStateAcrossRefresh(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "library.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	show := Show{ID: "show-1", FeedURL: "https://example.com/feed", Title: "Everyday English"}
	added, err := s.SaveShow(show, []ShowItem{{GUID: "a", Title: "A", AudioURL: "https://x/a.mp3", Published: 10}, {GUID: "b", Title: "B", AudioURL: "https://x/b.mp3", Published: 20}})
	if err != nil || added != 2 {
		t.Fatalf("added %d %v", added, err)
	}
	if err = s.MarkImported("show-1", "a", "episode-a"); err != nil {
		t.Fatal(err)
	}
	added, err = s.SaveShow(show, []ShowItem{{GUID: "a", Title: "A renamed", AudioURL: "https://x/a.mp3", Published: 10}, {GUID: "c", Title: "C", AudioURL: "https://x/c.mp3", Published: 30}})
	if err != nil || added != 1 {
		t.Fatalf("refresh must report one new episode: %d %v", added, err)
	}
	items, err := s.ShowItems("show-1")
	if err != nil || len(items) != 3 || items[0].GUID != "c" || items[2].GUID != "a" {
		t.Fatalf("items %+v %v", items, err)
	}
	if items[2].EpisodeID != "episode-a" || items[2].Title != "A renamed" {
		t.Fatalf("refresh lost import state or metadata: %+v", items[2])
	}
	shows, err := s.Shows()
	if err != nil || len(shows) != 1 || shows[0].Total != 3 || shows[0].Imported != 1 {
		t.Fatalf("shows %+v %v", shows, err)
	}
	if err = s.SetShowError("show-1", "超时"); err != nil {
		t.Fatal(err)
	}
	if shows, _ = s.Shows(); shows[0].Error != "超时" || shows[0].Title != "Everyday English" {
		t.Fatalf("error not recorded: %+v", shows[0])
	}
	if err = s.DeleteShow("show-1"); err != nil {
		t.Fatal(err)
	}
	if shows, _ = s.Shows(); len(shows) != 0 {
		t.Fatal("show not deleted")
	}
	if items, _ = s.ShowItems("show-1"); len(items) != 0 {
		t.Fatal("items not deleted")
	}
}

func TestReopenIsIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.sqlite")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = Open(path)
	if err != nil {
		t.Fatalf("reopening must be idempotent: %v", err)
	}
	s.Close()
}

func TestStarsAreEarnedOnceAndSurviveDeletingTheEpisode(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "library.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	fresh, err := s.AwardStar("e1", study.Watch, "2026-11-26")
	if err != nil || !fresh {
		t.Fatalf("first star: %v %v", fresh, err)
	}
	if fresh, _ = s.AwardStar("e1", study.Watch, "2026-11-27"); fresh {
		t.Fatal("the same star twice")
	}
	if _, err = s.AwardStar("e1", study.Shadow, "2026-11-27"); err != nil {
		t.Fatal(err)
	}
	var rec progress.Record
	rec.AddWatched(0, 5)
	rec.MarkSentence(study.Shadow, "a")
	if err = s.SaveRecord("e1", rec); err != nil {
		t.Fatal(err)
	}
	got, err := s.Record("e1")
	if err != nil || len(got.Watched) != 1 || !got.Shadowed["a"] {
		t.Fatalf("record = %+v, %v", got, err)
	}
	if err = s.DeleteEpisode("e1"); err != nil {
		t.Fatal(err)
	}
	if got, _ = s.Record("e1"); len(got.Watched) != 0 {
		t.Fatal("progress goes with the episode")
	}
	stars, err := s.Stars()
	if err != nil || len(stars) != 2 || stars[0].Day != "2026-11-26" {
		t.Fatalf("stars = %+v, %v", stars, err)
	}
}

func TestPracticeUnitAttemptSourceMappingRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "practice-source.sqlite")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	source := []study.Segment{{ID: "raw-a", Start: 1, End: 2, Text: "We were looking"}, {ID: "raw-b", Start: 2.1, End: 4, Text: "for the original recording."}}
	unit := study.PracticeUnits(source)[0]
	want := Attempt{EpisodeID: "episode", Version: "asr-v1", SegmentID: unit.Segment.ID, Answer: unit.Segment.Text,
		Grade: study.GradeDictation(unit.Segment.Text, unit.Segment.Text), SourceIDs: []string{"raw-a", "raw-b"}}
	if err := s.SaveReviews(nil, &want); err != nil {
		s.Close()
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	rows, err := s.db.Query(t.Context(), `SELECT document FROM attempts`)
	if err != nil || len(rows.Values) != 1 {
		t.Fatalf("saved attempts: %+v %v", rows, err)
	}
	var got Attempt
	if err := json.Unmarshal([]byte(rows.Values[0][0].(string)), &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("derived attempt lost original source IDs: %+v", got)
	}
}

// A re-read of a subscription stops at the newest episodes it already lists,
// so the store names them newest first.
func TestRecentGUIDsNameTheNewestEpisodes(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "library.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	show := Show{ID: "show-1", FeedURL: "https://example.com/feed", Title: "Everyday English"}
	items := []ShowItem{}
	for i, guid := range []string{"old", "older", "newest", "middle"} {
		items = append(items, ShowItem{GUID: guid, Title: guid, AudioURL: "https://x/" + guid + ".mp3", Published: int64(i)})
	}
	if _, err = s.SaveShow(show, items); err != nil {
		t.Fatal(err)
	}
	guids, err := s.RecentGUIDs("show-1", 2)
	if err != nil {
		t.Fatal(err)
	}
	if !guids["newest"] || !guids["middle"] || len(guids) != 2 {
		t.Fatalf("recent guids %v", guids)
	}
	if guids, err = s.RecentGUIDs("show-1", 10); err != nil || len(guids) != 4 {
		t.Fatalf("all guids %v %v", guids, err)
	}
	if guids, err = s.RecentGUIDs("another-show", 10); err != nil || len(guids) != 0 {
		t.Fatalf("guids of an unknown show %v %v", guids, err)
	}
}

func TestBilibiliCollectionOrderAndSharedVideo(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "library.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	a := ShowItem{GUID: "A", AudioURL: "https://www.bilibili.com/video/BV1GJ411x7h7?p=1", Published: 1}
	b := ShowItem{GUID: "B", AudioURL: "b", Published: 2}
	c := ShowItem{GUID: "C", AudioURL: "c", Published: 3}
	show := Show{ID: "list", FeedURL: "https://space.bilibili.com/42/lists/1?type=season"}
	if _, err := s.SaveShow(show, []ShowItem{b, a}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveEpisode(study.Episode{ID: "local", SourceURL: a.AudioURL, TranscriptVersion: "v1"}); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkVideoImported(a.AudioURL, "local"); err != nil {
		t.Fatal(err)
	}
	if n, err := s.SaveShow(show, []ShowItem{a, c}); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	got, err := s.ShowItems(show.ID)
	if err != nil || len(got) != 2 || got[0].EpisodeID != "local" || got[1].GUID != "C" {
		t.Fatal(got, err)
	}
}

func TestNewerLearningRecordIsBackedUpAndAppOpens(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "library.sqlite")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ep := study.Episode{ID: "newer-episode", Title: "Newer", TranscriptVersion: "v1"}
	if err = s.SaveEpisode(ep); err != nil {
		t.Fatal(err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := sqlite.Open(t.Context(), path, sqlite.OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Execute(t.Context(), `PRAGMA user_version=999`); err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	backup := s.NewerBackup()
	if backup != path+".v999.bak" {
		t.Fatalf("backup = %q", backup)
	}
	items, err := s.List()
	if err != nil || len(items) != 0 {
		t.Fatalf("fresh store items = %+v, %v", items, err)
	}
	saved, err := sqlite.Open(t.Context(), backup, sqlite.OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer saved.Close()
	rows, err := saved.Query(t.Context(), `SELECT COUNT(*) FROM transcript_versions`)
	if err != nil || rows.Values[0][0] != int64(1) {
		t.Fatalf("backup rows = %+v, %v", rows, err)
	}
	// The backup keeps its newer marker; opening the new store again is normal.
	if s.Close() != nil {
		t.Fatal("close")
	}
	again, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if again.NewerBackup() != "" {
		t.Fatalf("second open backed up again: %q", again.NewerBackup())
	}
}

func TestBilibiliSpaceKeepsUploadOrderWhenMetadataMissing(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "library.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	show := Show{ID: "space", FeedURL: "https://space.bilibili.com/42/video", BiliOrdered: true}
	items := []ShowItem{
		{GUID: "a", Title: "BVaaaaaaaaaa", AudioURL: "https://www.bilibili.com/video/BVaaaaaaaaaa", Position: 1},
		{GUID: "b", Title: "Second", AudioURL: "https://www.bilibili.com/video/BVbbbbbbbbbb", Published: 200, Position: 2},
		{GUID: "c", Title: "BVcccccccccc", AudioURL: "https://www.bilibili.com/video/BVcccccccccc", Position: 3},
	}
	if _, err := s.SaveShow(show, items); err != nil {
		t.Fatal(err)
	}
	// A later detail fill has no position; it must not wipe the saved one.
	if _, err := s.SaveShow(show, []ShowItem{{GUID: "c", Title: "第三", Published: 100}}); err != nil {
		t.Fatal(err)
	}
	got, err := s.ShowItems(show.ID)
	if err != nil || len(got) != 3 || got[0].GUID != "a" || got[1].GUID != "b" || got[2].GUID != "c" || got[2].Position != 3 || got[2].Title != "第三" {
		t.Fatalf("items %+v %v", got, err)
	}
}

func TestDeleteEpisodeRemovesItsRecordsAndFreesTheSubscriptionItem(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "library.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	keep := study.Episode{ID: "keep", Title: "Keep", TranscriptVersion: "v", Segments: []study.Segment{{ID: "a", Text: "Hi."}}}
	gone := study.Episode{ID: "gone", Title: "Gone", TranscriptVersion: "v", Segments: []study.Segment{{ID: "b", Text: "Bye."}}}
	for _, ep := range []study.Episode{keep, gone} {
		if err = s.SaveEpisode(ep); err != nil {
			t.Fatal(err)
		}
		if err = s.Bookmark(ep, ep.Segments[0].ID, true); err != nil {
			t.Fatal(err)
		}
		if err = s.SaveGrammarNote(ep, ep.Segments[0].ID, `[{"text":"x"}]`); err != nil {
			t.Fatal(err)
		}
	}
	show := Show{ID: "show", Title: "Show"}
	if _, err = s.SaveShow(show, []ShowItem{{GUID: "g1", Title: "One", AudioURL: "http://x/1.mp3"}}); err != nil {
		t.Fatal(err)
	}
	if err = s.MarkImported("show", "g1", "gone"); err != nil {
		t.Fatal(err)
	}

	if err = s.DeleteEpisode("gone"); err != nil {
		t.Fatal(err)
	}
	items, _ := s.List()
	if len(items) != 1 || items[0].Episode.ID != "keep" {
		t.Fatalf("items = %+v", items)
	}
	if marks, _ := s.Bookmarks(gone); len(marks) != 0 {
		t.Fatalf("bookmarks of a deleted episode stay: %v", marks)
	}
	if marks, _ := s.Bookmarks(keep); len(marks) != 1 {
		t.Fatal("other episodes keep their bookmarks")
	}
	if notes, _ := s.GrammarNotes(gone); len(notes) != 0 {
		t.Fatalf("grammar notes of a deleted episode stay: %v", notes)
	}
	if notes, _ := s.GrammarNotes(keep); len(notes) != 1 {
		t.Fatal("other episodes keep their grammar notes")
	}
	shows, _ := s.ShowItems("show")
	if shows[0].EpisodeID != "" {
		t.Fatal("the subscription item can be imported again")
	}
}
