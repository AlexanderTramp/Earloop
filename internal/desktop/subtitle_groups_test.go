package desktop

import (
	"context"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"earloop/internal/library"
	"earloop/internal/progress"
	"earloop/internal/source"
	"earloop/internal/study"
)

// Synthetic text and timing exercise import contracts, not speech recognition quality.
const groupedImportSRT = "1\n00:00:00,000 --> 00:00:00,300\nWe need to\n\n2\n00:00:00,350 --> 00:00:00,700\nfinish this sentence.\n\n3\n00:00:00,750 --> 00:00:00,950\nAnother sentence stays separate.\n\n"

func localGroupedImport(t *testing.T, a *app, media []byte, subtitles string) outcome {
	t.Helper()
	dir := t.TempDir()
	paths := []string{filepath.Join(dir, "lesson.wav"), filepath.Join(dir, "lesson.srt")}
	for i, data := range [][]byte{media, []byte(subtitles)} {
		if err := os.WriteFile(paths[i], data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	out, err := a.workPaths(context.Background(), func(string) {}, paths)
	if err != nil || len(out.episodes) != 1 || len(out.problems) != 0 {
		t.Fatalf("local import = %+v, %v", out, err)
	}
	return out
}

func assertImportedGroups(t *testing.T, ep study.Episode, data string) {
	t.Helper()
	raw, version, err := study.ParseSubtitles([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	if len(ep.Segments) != 2 || ep.Segments[0].Text != "We need to finish this sentence." || ep.Segments[1].Text != "Another sentence stays separate." {
		t.Fatalf("imported segments = %+v", ep.Segments)
	}
	first := ep.Segments[0]
	if first.Start != 0 || first.End != 0.7 || first.ID == raw[0].ID || ep.Segments[1].ID != raw[2].ID || len(ep.Segments[1].SourceCues) != 0 {
		t.Fatalf("group identity/timing = %+v", ep.Segments)
	}
	wantCues := []study.SubtitleCue{
		{ID: raw[0].ID, Start: raw[0].Start, End: raw[0].End, Text: raw[0].Text, Translation: raw[0].Translation, Speaker: raw[0].Speaker},
		{ID: raw[1].ID, Start: raw[1].Start, End: raw[1].End, Text: raw[1].Text, Translation: raw[1].Translation, Speaker: raw[1].Speaker},
	}
	if !reflect.DeepEqual(first.SourceCues, wantCues) {
		t.Fatalf("source cues = %+v, want %+v", first.SourceCues, wantCues)
	}
	if want := study.Digest([]byte("subtitle-groups-v1|" + version)); ep.TranscriptVersion != want {
		t.Fatalf("grouped transcript version = %q, want %q", ep.TranscriptVersion, want)
	}
}

func TestImportedSubtitleGroupsAcrossAcquisitionRoutes(t *testing.T) {
	for _, route := range []string{"local-pair", "official-video", "embedded-video", "podcast-transcript"} {
		t.Run(route, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, ".srt") {
					w.Write([]byte(groupedImportSRT))
					return
				}
				w.Header().Set("Content-Type", "audio/wav")
				w.Write(testWAV())
			}))
			defer srv.Close()
			a := newImportTestApp(t, srv)
			installFakeTools(t, a)
			var out outcome
			var err error
			wantOrigin := subtitleOfficial
			switch route {
			case "local-pair":
				out = localGroupedImport(t, a, testWAV(), groupedImportSRT)
				wantOrigin = subtitleLocalFile
			case "official-video":
				t.Setenv("OFFICIAL_SUBTITLES", groupedImportSRT)
				out, err = a.workShowItem(context.Background(), func(string) {}, library.Show{ID: "video", Title: "Video lessons"}, library.ShowItem{GUID: "video-1", AudioURL: "https://www.youtube.com/watch?v=abcDEF12345"})
			case "embedded-video":
				t.Setenv("EMBEDDED_SUBTITLES", groupedImportSRT)
				t.Setenv("LISTING", "  Stream #0:2[0x3](eng): Subtitle: mov_text (tx3g / 0x67337874)")
				out, err = a.workPaths(context.Background(), func(string) {}, []string{writeMedia(t, "clip.mp4", []byte("synthetic video"))})
				wantOrigin = subtitleEmbedded
			case "podcast-transcript":
				out, err = a.workShowItem(context.Background(), func(string) {}, library.Show{ID: "podcast", Title: "Podcast lessons", FeedURL: srv.URL + "/feed"}, library.ShowItem{GUID: "podcast-1", AudioURL: srv.URL + "/lesson.wav", TranscriptURL: srv.URL + "/lesson.srt"})
			}
			if err != nil || len(out.episodes) != 1 {
				t.Fatalf("%s import = %+v, %v", route, out, err)
			}
			ep := out.episodes[0].episode
			if ep.SubtitleSource != wantOrigin || ep.Pending != nil {
				t.Fatalf("import metadata = %+v", ep)
			}
			assertImportedGroups(t, ep, groupedImportSRT)
		})
	}
}

// recognizedSentencesSRT is groupedImportSRT as speech recognition writes it:
// cut into sentences from the time each word was said at, so the first block
// that ended mid-sentence is joined with the rest of its sentence.
const recognizedSentencesSRT = "1\n00:00:00,000 --> 00:00:00,700\nWe need to finish this sentence.\n\n2\n00:00:00,750 --> 00:00:00,950\nAnother sentence stays separate.\n\n"

func TestRecognizedSubtitleIsCutIntoSentences(t *testing.T) {
	for _, pending := range []bool{false, true} {
		name := "completed-short-first-block"
		if pending {
			name = "pending-first-block"
		}
		t.Run(name, func(t *testing.T) {
			a := newImportTestApp(t, podcastServer(t))
			installFakeTools(t, a)
			t.Setenv("ASR_SUBTITLES", groupedImportSRT)
			if pending {
				t.Setenv("WAV_SECONDS", "90")
				t.Setenv("LISTING", "  Duration: 00:03:00.00, start: 0.000000, bitrate: 64 kb/s")
			}
			out, err := a.workPaths(context.Background(), func(string) {}, []string{writeMedia(t, "recognized.wav", testWAV())})
			if err != nil || len(out.episodes) != 1 {
				t.Fatalf("recognition import = %+v, %v", out, err)
			}
			ep := out.episodes[0].episode
			want, version, err := study.ParseSubtitles([]byte(recognizedSentencesSRT))
			if err != nil {
				t.Fatal(err)
			}
			if pending {
				version = study.RecognizedVersion(ep.ID)
				want, err = study.ParseChunk([]byte(recognizedSentencesSRT), version, 0)
				if err != nil {
					t.Fatal(err)
				}
			}
			gotNoWords := make([]study.Segment, len(ep.Segments))
			for i, seg := range ep.Segments {
				seg.Words = nil
				gotNoWords[i] = seg
			}
			if (ep.Pending != nil) != pending || ep.TranscriptVersion != version || !reflect.DeepEqual(gotNoWords, want) {
				t.Fatalf("ASR must cut sentences and keep the version: %+v, want %+v, version %q", ep, want, version)
			}
		})
	}
}

func subtitleGroupStoreApp(t *testing.T) (*app, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "library.sqlite")
	s, err := library.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	a := &app{store: s, current: -1, bookmarks: map[string]bool{}, dataDir: t.TempDir()}
	t.Cleanup(func() { a.close(); a.store.Close() })
	return a, path
}

func reopenSubtitleGroupStore(t *testing.T, a *app, path string) {
	t.Helper()
	if a.player != nil {
		a.player.Close()
		a.player = nil
	}
	if err := a.store.Close(); err != nil {
		t.Fatal(err)
	}
	var err error
	if a.store, err = library.Open(path); err != nil {
		t.Fatal(err)
	}
	a.current = -1
	if a.items, err = a.store.List(); err != nil {
		t.Fatal(err)
	}
}

func TestImportedSubtitleGroupsRoundTripAndStudyUI(t *testing.T) {
	a, path := subtitleGroupStoreApp(t)
	out := localGroupedImport(t, a, longTestWAV(10), groupedImportSRT)
	a.applyOutcome(out)
	if a.err != "" || a.item() == nil {
		t.Fatalf("apply import: %q", a.err)
	}
	want := out.episodes[0].episode
	reopenSubtitleGroupStore(t, a, path)
	if len(a.items) != 1 || !reflect.DeepEqual(a.items[0].Episode, want) {
		t.Fatalf("source cues did not round-trip: %+v", a.items)
	}
	assertImportedGroups(t, a.items[0].Episode, groupedImportSRT)
	a.selectEpisode(0)
	a.showStudy()
	tt := seekTargetTester(a)
	if !tt.HasText("We need to finish this sentence.") || !tt.HasText("1 / 2") {
		t.Fatalf("grouped sentence missing from native view: %q", tt.Texts())
	}
	if imagePath := os.Getenv("EARLOOP_SUBTITLE_SCREENSHOT"); imagePath != "" {
		f, err := os.Create(imagePath)
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, tt.Image())
		closeErr := f.Close()
		if err != nil || closeErr != nil {
			t.Fatalf("screenshot: %v, %v", err, closeErr)
		}
	}
	if err := tt.Click("下一句"); err != nil {
		t.Fatal(err)
	}
	if a.segment().ID != want.Segments[1].ID || a.item().Session.Position != 0.75 {
		t.Fatalf("next unit = %+v, session %+v", a.segment(), a.item().Session)
	}
	if err := tt.Click("上一句"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("单句循环"); err != nil {
		t.Fatal(err)
	}
	if !a.item().Session.Loop || a.segment().Start != 0 || a.segment().End != 0.7 {
		t.Fatalf("sentence loop did not use grouped timing: %+v", a.segment())
	}
	// The ordinary page retains complete sentence-loop controls; short-range
	// exercise behavior is explicitly entered rather than inferred from import.
	tt.Frame()
	chooseStudyMode(t, tt, "听写练习")
	chooseMethod(t, a, tt, "整句听写")
	if tt.HasText("We need to finish this sentence.") || tt.HasText("Another sentence stays separate.") {
		t.Fatal("dictation leaked imported answers")
	}
	if err := tt.Click("第 1 个词"); err != nil {
		t.Fatal(err)
	}
	tt.Type("We need to finish this sentence.")
	if err := tt.Click("检查答案"); err != nil {
		t.Fatal(err)
	}
	if a.grade == nil || a.grade.Accuracy != 100 || a.segment().ID != want.Segments[0].ID {
		t.Fatalf("dictation did not grade the full grouped sentence: %+v", a.grade)
	}
	if err := tt.Click("通过了，听下一句"); err != nil {
		t.Fatal(err)
	}
	if a.segment().ID != want.Segments[1].ID || a.answer != "" || a.grade != nil {
		t.Fatalf("dictation next = %+v, answer %q, grade %+v", a.segment(), a.answer, a.grade)
	}
}

func TestReimportPreservesLegacySubtitleLearning(t *testing.T) {
	for _, changed := range []bool{false, true} {
		for _, pending := range []bool{false, true} {
			name := "same-source"
			if changed {
				name = "changed-source"
			}
			if pending {
				name += "/pending"
			} else {
				name += "/complete"
			}
			t.Run(name, func(t *testing.T) {
				a, path := subtitleGroupStoreApp(t)
				media := testWAV()
				mediaPath := writeMedia(t, "legacy.wav", media)
				legacy, err := newEpisode(mediaPath, []byte(groupedImportSRT))
				if err != nil {
					t.Fatal(err)
				}
				legacy.SubtitleSource = "原有字幕"
				legacy.Segments[0].Translation = "我们需要"
				legacy.Segments[1].Translation = "完成这个句子。"
				if pending {
					legacy.Pending = &study.Pending{Done: 0.7, Total: 10, Language: "en"}
				}
				id := legacy.Segments[1].ID
				session := study.Session{Mode: study.Dictation, SegmentID: id, Position: 0.4, Rate: 0.8, Loop: true, Drafts: map[string]string{id: "saved partial answer"}}
				record := progress.Record{Length: 10, Watched: []progress.Span{{From: 0, To: 0.7}}, Shadowed: map[string]bool{id: true}, Dictated: map[string]bool{id: true}}
				for _, err := range []error{a.store.SaveEpisode(legacy), a.store.SaveSession(legacy.ID, session), a.store.Bookmark(legacy, id, true), a.store.SaveRecord(legacy.ID, record)} {
					if err != nil {
						t.Fatal(err)
					}
				}
				subtitles := groupedImportSRT
				if changed {
					subtitles = strings.Replace(subtitles, "finish this sentence.", "finish a different thought.", 1)
				}
				out := localGroupedImport(t, a, media, subtitles)
				incoming := out.episodes[0].episode
				if len(incoming.Segments) != 2 || incoming.ID != legacy.ID {
					t.Fatalf("fresh import should group the same media: %+v", incoming)
				}
				// Hold queues without starting tools or network activity.
				a.rec.running, a.rec.episode = true, "other-recognition"
				a.tr.running, a.tr.episode = true, "other-translation"
				a.prefs.AutoTranslate = true
				a.applyOutcome(out)
				if a.err != "" || a.item() == nil {
					t.Fatalf("reimport: %q", a.err)
				}
				want := legacy
				want.MediaPath, want.MediaSize, want.MediaModified = incoming.MediaPath, incoming.MediaSize, incoming.MediaModified
				if !reflect.DeepEqual(a.item().Episode, want) || a.item().Session.Drafts[id] != "saved partial answer" {
					t.Fatalf("reimport replaced the old transcript/draft: %+v, answer %q", a.item(), a.answer)
				}
				if got := len(a.rec.queue); (pending && (got != 1 || a.rec.queue[0] != legacy.ID)) || (!pending && got != 0) {
					t.Fatalf("recognition queue did not use preserved pending state: %+v", a.rec.queue)
				}
				reopenSubtitleGroupStore(t, a, path)
				stored, ok, err := a.store.Episode(legacy.ID)
				if err != nil || !ok || !reflect.DeepEqual(stored, want) || len(a.items) != 1 || !reflect.DeepEqual(a.items[0].Session, session) {
					t.Fatalf("reopened transcript/session = %+v, %+v, found %v, %v", stored, a.items, ok, err)
				}
				marks, err := a.store.Bookmarks(stored)
				if err != nil || !marks[id] {
					t.Fatalf("bookmark lost: %+v, %v", marks, err)
				}
				gotRecord, err := a.store.Record(legacy.ID)
				if err != nil || !reflect.DeepEqual(gotRecord, record) {
					t.Fatalf("learning progress lost: %+v, %v", gotRecord, err)
				}
			})
		}
	}
}

func TestSubtitleReimportLookupErrorIsReported(t *testing.T) {
	a, _ := subtitleGroupStoreApp(t)
	out := localGroupedImport(t, a, testWAV(), groupedImportSRT)
	if err := a.store.Close(); err != nil {
		t.Fatal(err)
	}
	a.applyOutcome(out)
	if !strings.Contains(a.err, "素材未保存：") || a.item() != nil {
		t.Fatalf("lookup error was not reported: %q, item %+v", a.err, a.item())
	}
}

func TestImportedCompleteSubtitleVersionStaysRaw(t *testing.T) {
	a, _ := subtitleGroupStoreApp(t)
	data := strings.Replace(groupedImportSRT, "We need to\n", "We need to.\n", 1)
	out := localGroupedImport(t, a, testWAV(), data)
	want, version, err := study.ParseSubtitles([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	ep := out.episodes[0].episode
	if ep.TranscriptVersion != version || !reflect.DeepEqual(ep.Segments, want) {
		t.Fatalf("complete cues changed identity without a merge: %+v", ep)
	}
}

func TestImportedSubtitleGroupsPreserveBilingualVoices(t *testing.T) {
	a, path := subtitleGroupStoreApp(t)
	data := strings.Replace(groupedImportSRT, "We need to\n", "<v Alice>We need to</v>\n我们需要\n", 1)
	data = strings.Replace(data, "finish this sentence.\n", "<v Alice>finish this sentence.</v>\n完成这个句子。\n", 1)
	out := localGroupedImport(t, a, testWAV(), data)
	ep := out.episodes[0].episode
	raw, _, err := study.ParseSubtitles([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	if len(ep.Segments) != 2 || ep.Segments[0].Speaker != "Alice" || ep.Segments[0].Translation != "我们需要 完成这个句子。" {
		t.Fatalf("bilingual voice grouping = %+v", ep.Segments)
	}
	wantCues := []study.SubtitleCue{
		{ID: raw[0].ID, Start: raw[0].Start, End: raw[0].End, Text: raw[0].Text, Translation: "我们需要", Speaker: "Alice"},
		{ID: raw[1].ID, Start: raw[1].Start, End: raw[1].End, Text: raw[1].Text, Translation: "完成这个句子。", Speaker: "Alice"},
	}
	if !reflect.DeepEqual(ep.Segments[0].SourceCues, wantCues) {
		t.Fatalf("bilingual source cues = %+v", ep.Segments[0].SourceCues)
	}
	a.applyOutcome(out)
	if a.err != "" {
		t.Fatal(a.err)
	}
	reopenSubtitleGroupStore(t, a, path)
	stored, ok, err := a.store.Episode(ep.ID)
	if err != nil || !ok || !reflect.DeepEqual(stored, ep) {
		t.Fatalf("bilingual source cues did not round-trip: %+v, %v, %v", stored, ok, err)
	}
}

// The BBC's official captions are joined into whole sentences.
func TestBBCOfficialCaptionsGroupBySentence(t *testing.T) {
	const bbcCaptions = "1\n00:01:02,200 --> 00:01:03,880\nand then decide,\n\n2\n00:01:03,880 --> 00:01:06,800\nbut unfortunately, I really like them all,\n\n3\n00:01:06,800 --> 00:01:09,680\nso I need to make a decision.\n\n4\n00:01:09,680 --> 00:01:13,960\nOK. So, your plan was to return two of the dresses?\n\n"
	bbc, ok := source.BBCVideo("https://www.bbc.co.uk/learningenglish/english/features/real-easy-english/261204")
	if !ok {
		t.Fatal("not a BBC page")
	}
	a := newImportTestApp(t, httptest.NewServer(http.NotFoundHandler()))
	media := writeMedia(t, "ree.wav", testWAV())
	found := subtitles{data: []byte(bbcCaptions), origin: subtitleOfficial}
	ep, err := a.episodeWith(media, "", bbc.Origin, found)
	if err != nil || len(ep.Segments) != 2 || len(ep.Segments[0].SourceCues) != 3 {
		t.Fatalf("BBC segments = %+v, %v", ep.Segments, err)
	}
}
