package desktop

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"earloop/internal/library"
	"earloop/internal/source"
	"earloop/internal/study"
)

type douyinTestTransport func(*http.Request) (*http.Response, error)

func (f douyinTestTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func douyinJSONResp(status int, body any) *http.Response {
	var data []byte
	if body != nil {
		data, _ = json.Marshal(body)
	}
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(bytes.NewReader(data)),
	}
}

func TestDouyinImportPreviewToggleAndSubscribeDirectly(t *testing.T) {
	a, _ := newProviderApp(t)
	secUID := "MS4wLjABAAAALSfR2uRhKs3_4BbUmrr_K4PL7n6eOJvlQ_s7oxBrT1U"
	vid := "7703083027433510137"
	creatorURL := "https://www.douyin.com/user/" + secUID

	a.resolver.HTTP = &http.Client{Transport: douyinTestTransport(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/aweme/v1/web/user/profile/other/":
			return douyinJSONResp(200, map[string]any{
				"status_code": 0,
				"user": map[string]any{
					"nickname":    "Ben叔学习笔记",
					"unique_id":   "BenDaShuBuBen",
					"signature":   "分享旅行途中的实用英语",
					"aweme_count": 15,
				},
			}), nil
		case "/aweme/v1/web/aweme/post/":
			return douyinJSONResp(200, map[string]any{
				"status_code": 0,
				"aweme_list": []map[string]any{
					{
						"aweme_id": vid,
						"desc":     "沉浸式在新加坡樟宜机场入住酒店",
						"video":    map[string]any{"duration": 93000},
					},
					{
						"aweme_id": "7703083027433510138",
						"desc":     "沉浸式在吉隆坡机场买电话卡",
						"video":    map[string]any{"duration": 108000},
					},
				},
			}), nil
		default:
			return douyinJSONResp(404, nil), nil
		}
	})}
	a.resolver.DouyinSite = "https://douyin.test"

	a.page = pageImport
	a.douyinDraft = &douyinImportDraft{
		rawURL:        "https://www.douyin.com/video/" + vid,
		videoURL:      "https://www.douyin.com/video/" + vid,
		videoID:       vid,
		title:         "沉浸式在新加坡樟宜机场入住酒店",
		duration:      93,
		resolution:    "1080P",
		author:        "Ben叔学习笔记",
		authorURL:     creatorURL,
		authorWorks:   15,
		subscribeAlso: true,
	}

	tt := newTester(a, 1340, 900)
	tt.Frame()
	if !tt.HasText("沉浸式在新加坡樟宜机场入住酒店") || !tt.HasText("订阅并开始学习") {
		t.Fatalf("expected Douyin preview and subscribe CTA to render")
	}

	// Unchecking switches CTA to single-video import.
	if err := tt.Click("同时订阅「Ben叔学习笔记」"); err != nil {
		t.Fatalf("toggle subscribe checkbox: %v", err)
	}
	tt.Frame()
	if a.douyinDraft.subscribeAlso {
		t.Fatalf("expected subscribeAlso to toggle off")
	}
	if !tt.HasText("导入并开始学习") {
		t.Fatalf("expected CTA to switch to 导入并开始学习 when unchecked")
	}

	// Re-checking restores subscribe CTA and exercises the direct-subscription path.
	if err := tt.Click("同时订阅「Ben叔学习笔记」"); err != nil {
		t.Fatalf("re-check subscribe checkbox: %v", err)
	}
	tt.Frame()
	if !a.douyinDraft.subscribeAlso || !tt.HasText("订阅并开始学习") {
		t.Fatalf("expected subscribeAlso back on")
	}

	out, err := a.workDouyinSubscribeAndStudy(context.Background(), func(string) {}, *a.douyinDraft)
	if err != nil {
		t.Fatalf("workDouyinSubscribeAndStudy: %v", err)
	}
	if len(out.shows) != 1 || out.studyAfter == nil {
		t.Fatalf("expected 1 show and studyAfter target, got %+v", out)
	}
	if len(out.episodes) != 0 {
		t.Fatalf("must not create a standalone episode when subscribing to the creator")
	}

	// Apply outcome: show is persisted, study page opens in preparing state for the subscription item.
	a.applyOutcome(out)
	if a.page != pageStudy {
		t.Fatalf("expected pageStudy after subscribe-and-study, got %d", a.page)
	}
	if a.opening == nil || a.opening.item.GUID != "douyin-"+vid || a.opening.show.FeedURL != creatorURL {
		t.Fatalf("expected opening to track subscribed item, got %+v", a.opening)
	}
	if a.showID != out.shows[0].show.ID {
		t.Fatalf("expected showID to point to subscribed creator")
	}
}

func setupDouyinProfile(t *testing.T, a *app) {
	t.Helper()
	secUID := "MS4wLjABAAAALSfR2uRhKs3_4BbUmrr_K4PL7n6eOJvlQ_s7oxBrT1U"
	feedURL := "https://www.douyin.com/user/" + secUID
	show := library.Show{
		ID:      source.FeedID(feedURL),
		FeedURL: feedURL,
		Title:   "Ben叔学习笔记",
		Author:  "Ben叔学习笔记",
		Handle:  "抖音号：BenDaShuBuBen",
		About:   "分享旅行途中的实用英语",
		Stats:   "5 个作品",
	}

	// Save one in-progress episode (3/5) and one completed episode (2/2) into library.
	epLearning := study.Episode{
		ID:        "ep-dy-1",
		Title:     "沉浸式在新加坡樟宜机场入住酒店",
		Source:    "抖音 · Ben叔学习笔记",
		SourceURL: "https://www.douyin.com/video/7703083027433510137",
		Segments: []study.Segment{
			{ID: "s1", Text: "Good evening."},
			{ID: "s2", Text: "I have a reservation."},
			{ID: "s3", Text: "Here is my passport."},
			{ID: "s4", Text: "Breakfast is included."},
			{ID: "s5", Text: "Thank you very much."},
		},
	}
	epDone := study.Episode{
		ID:        "ep-dy-2",
		Title:     "沉浸式在吉隆坡机场买电话卡",
		Source:    "抖音 · Ben叔学习笔记",
		SourceURL: "https://www.douyin.com/video/7703083027433510138",
		Segments: []study.Segment{
			{ID: "d1", Text: "I need a SIM card."},
			{ID: "d2", Text: "Seven days please."},
		},
	}
	if err := a.store.SaveEpisode(epLearning); err != nil {
		t.Fatal(err)
	}
	if err := a.store.SaveSession(epLearning.ID, study.Session{SegmentID: "s3"}); err != nil {
		t.Fatal(err)
	}
	if err := a.store.SaveEpisode(epDone); err != nil {
		t.Fatal(err)
	}
	if err := a.store.SaveSession(epDone.ID, study.Session{SegmentID: "d2"}); err != nil {
		t.Fatal(err)
	}

	items := []library.ShowItem{
		{GUID: "douyin-7703083027433510137", Title: "沉浸式在新加坡樟宜机场入住酒店", AudioURL: epLearning.SourceURL, Duration: 93},
		{GUID: "douyin-7703083027433510138", Title: "沉浸式在吉隆坡机场买电话卡", AudioURL: epDone.SourceURL, Duration: 108},
		{GUID: "douyin-7703083027433510139", Title: "沉浸式在吉隆坡机场值机", AudioURL: "https://www.douyin.com/video/7703083027433510139", Duration: 108},
		{GUID: "douyin-7703083027433510140", Title: "沉浸式在大阪买鞋", AudioURL: "https://www.douyin.com/video/7703083027433510140", Duration: 125},
		{GUID: "douyin-7703083027433510141", Title: "沉浸式在京都入住酒店", AudioURL: "https://www.douyin.com/video/7703083027433510141", Duration: 112},
	}
	if _, err := a.store.SaveShow(show, items); err != nil {
		t.Fatal(err)
	}
	if err := a.store.MarkImported(show.ID, items[0].GUID, epLearning.ID); err != nil {
		t.Fatal(err)
	}
	if err := a.store.MarkImported(show.ID, items[1].GUID, epDone.ID); err != nil {
		t.Fatal(err)
	}

	loaded, err := a.store.List()
	if err != nil {
		t.Fatal(err)
	}
	a.items = loaded
	a.reloadShows()
	a.page = pageShows
	a.openShow(show.ID)
}
func TestDouyinCreatorProfileLayoutAndClickToStudy(t *testing.T) {
	a, _ := newProviderApp(t)
	setupDouyinProfile(t, a)
	// Test default window (1340x900) and minimum window (1120x760).
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		tt := newTester(a, size[0], size[1])
		tt.Frame()
		tt.Advance(400 * time.Millisecond)
		if !tt.HasText("Ben叔学习笔记") || !tt.HasText("抖音号：BenDaShuBuBen · 5 个作品 · 已练 2 条") {
			t.Fatalf("size %v: missing creator header info", size)
		}
		if !tt.HasText("3/5 句") || !tt.HasText("已完成") || !tt.HasText("01:48") {
			t.Fatalf("size %v: missing bottom-left study progress badges", size)
		}
	}

	// Verify filter "已下载" narrows the list to the 2 downloaded works.
	tt := newTester(a, 1340, 900)
	tt.Frame()
	if err := tt.Click("已下载"); err != nil {
		t.Fatalf("click 已下载 filter: %v", err)
	}
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	if !tt.HasText("沉浸式在新加坡樟宜机场入住酒店") || tt.HasText("沉浸式在吉隆坡机场值机") {
		t.Fatalf("expected 已下载 filter to hide undownloaded work")
	}

	// Switch back to 全部 and click an undownloaded work -> opens study page immediately (studyNow).
	if err := tt.Click("全部"); err != nil {
		t.Fatalf("click 全部 filter: %v", err)
	}
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	if err := tt.Click("沉浸式在吉隆坡机场值机"); err != nil {
		t.Fatalf("click undownloaded work: %v", err)
	}
	tt.Frame()
	if a.page != pageStudy || a.opening == nil || a.opening.item.GUID != "douyin-7703083027433510139" {
		t.Fatalf("expected clicking undownloaded work to open study page via studyNow, page=%d opening=%+v", a.page, a.opening)
	}
}

func TestDouyinLoginErrorToastGuidesToSettingsAndSignIn(t *testing.T) {
	a, _ := newProviderApp(t)
	a.page = pageImport
	a.err = "素材准备失败：" + source.ErrDouyinLogin.Error()

	tt := newTester(a, 1340, 900)
	tt.Frame()
	if !tt.HasText("设置 → 订阅与平台 → 抖音登录状态") {
		t.Fatalf("toast must tell the user where to sign in")
	}
	if !tt.HasText("在应用内登录抖音") || !tt.HasText("前往订阅与平台") {
		t.Fatalf("toast must offer both direct sign-in and settings jump buttons")
	}
	if err := tt.Click("前往订阅与平台"); err != nil {
		t.Fatalf("click 前往订阅与平台: %v", err)
	}
	tt.Frame()
	if a.page != pageSettings || a.settingsTab != settingsSources {
		t.Fatalf("expected jump to settings/sources, got page=%d tab=%d", a.page, a.settingsTab)
	}
	if !tt.HasText("抖音登录状态") || !tt.HasText("在应用内登录抖音") {
		t.Fatalf("expected Douyin login section to be visible on settings/tools")
	}
	// Signed-in state matches Bilibili: only one secondary "退出登录" button.
	a.douyin = &douyinLogin{signedIn: true}
	tt.Frame()
	if tt.HasText("重新登录") || !tt.HasText("退出登录") {
		t.Fatalf("signed-in Douyin row must match Bilibili style with only 退出登录")
	}
}

func TestDownloadDouyinStreamWritesAtomicMP4(t *testing.T) {
	payload := bytes.Repeat([]byte{0x00, 0x00, 0x00, 0x18, 'f', 't', 'y', 'p'}, 256)
	client := &http.Client{Transport: douyinTestTransport(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Referer") != "https://www.douyin.com/" {
			t.Errorf("missing Douyin referer: %q", r.Header.Get("Referer"))
		}
		if r.URL.Path == "/bad" {
			return &http.Response{
				StatusCode: 200,
				Header:     http.Header{"Content-Type": []string{"text/html"}},
				Body:       io.NopCloser(bytes.NewReader([]byte("<html>blocked</html>"))),
			}, nil
		}
		return &http.Response{
			StatusCode:    200,
			ContentLength: int64(len(payload)),
			Header:        http.Header{"Content-Type": []string{"video/mp4"}},
			Body:          io.NopCloser(bytes.NewReader(payload)),
		}, nil
	})}

	dir := t.TempDir()
	badDest := filepath.Join(dir, "bad.mp4")
	if err := downloadDouyinStream(context.Background(), client, "https://v.test/bad", "sessionid=abc", badDest, nil); err == nil {
		t.Fatalf("expected non-video response to fail")
	}
	if _, err := os.Stat(badDest); !os.IsNotExist(err) {
		t.Fatalf("failed download must not leave dest file behind")
	}

	dest := filepath.Join(dir, "douyin-7708229700288732666.mp4")
	var lastReport string
	if err := downloadDouyinStream(context.Background(), client, "https://v.test/ok.mp4", "sessionid=abc", dest, func(s string) { lastReport = s }); err != nil {
		t.Fatalf("downloadDouyinStream: %v", err)
	}
	got, err := os.ReadFile(dest)
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("downloaded file mismatch: err=%v len=%d", err, len(got))
	}
	if lastReport == "" {
		t.Fatalf("expected progress report during download")
	}
}

func TestDouyinDefaultsToEnglishTranscription(t *testing.T) {
	dy, _ := source.DouyinVideo("https://www.douyin.com/video/7708229700288732666")
	if got := videoTranscribeLanguage(dy); got != "en" {
		t.Fatalf("expected Douyin video to default to English transcription, got %q", got)
	}
	yt := source.YouTubeVideo("dQw4w9WgXcQ")
	if got := videoTranscribeLanguage(yt); got == "en" {
		t.Fatalf("expected non-Douyin video to keep auto detection, got %q", got)
	}

	a, _ := newProviderApp(t)
	ep := study.Episode{
		ID:        "ep-dy-en",
		Title:     "当你坐飞机被安排在安全出口",
		Source:    "抖音 · Ben叔学习笔记",
		SourceURL: dy.PageURL,
		Segments:  []study.Segment{{ID: "s1", Text: "hello"}},
	}
	if err := a.store.SaveEpisode(ep); err != nil {
		t.Fatal(err)
	}
	items, err := a.store.List()
	if err != nil {
		t.Fatal(err)
	}
	a.items = items
	a.selectEpisode(0)
	if got := a.defaultRetranscribeLanguage(); got != "en" {
		t.Fatalf("expected Douyin episode retranscription default to be en, got %q", got)
	}
}

func TestVideoHighlightsAppearInSubtitleMarks(t *testing.T) {
	a, _ := newProviderApp(t)
	seg := study.Segment{
		ID:         "s1",
		Text:       "Could you place it on the scale, please?",
		Highlights: []string{"place it on the scale"},
	}
	spans := study.SpokenWordSpans(seg.Text)
	marks := a.subtitleMarks(seg, spans)
	if len(marks) != 5 {
		t.Fatalf("expected 5 highlighted words for 'place it on the scale', got %d (%+v)", len(marks), marks)
	}
	if marks[2].kind != keyExpression || marks[3].kind != expressionContinuation {
		t.Fatalf("expected continuous expression highlight on 'place it ...', got %+v", marks)
	}
}

func TestSentenceManualEditAndDelete(t *testing.T) {
	a, _ := newProviderApp(t)
	ep := study.Episode{
		ID:     "ep-edit-1",
		Title:  "当你坐飞机被安排在安全出口",
		Source: "抖音 · Ben叔学习笔记",
		Segments: []study.Segment{
			{ID: "s1", Start: 16, End: 20, Text: "please put your luggage (in the)", Translation: "请把您的行李放进头顶行李架"},
			{ID: "s2", Start: 26, End: 27, Text: "LU", Translation: "非常口座席"},
		},
	}
	if err := a.store.SaveEpisode(ep); err != nil {
		t.Fatal(err)
	}
	items, err := a.store.List()
	if err != nil {
		t.Fatal(err)
	}
	a.items = items
	a.selectEpisode(0)
	a.page = pageStudy

	// Edit first sentence through the modal state & UI save button.
	a.openSentenceEdit(0)
	tt := newTester(a, 1340, 900)
	tt.Frame()
	if !tt.HasText("编辑本句") || !tt.HasText("保存") {
		t.Fatalf("expected sentence edit modal to open")
	}
	a.segEdit.text = "please put your luggage in the overhead compartment"
	a.segEdit.translation = "请把您的行李放进头顶行李架"
	tt.Frame()
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("click 保存: %v", err)
	}
	tt.Frame()
	if a.segEdit.open {
		t.Fatalf("modal must close after saving")
	}
	saved, ok, err := a.store.Episode(ep.ID)
	if err != nil || !ok {
		t.Fatalf("load saved episode: ok=%v err=%v", ok, err)
	}
	if saved.Segments[0].Text != "please put your luggage in the overhead compartment" {
		t.Fatalf("edited sentence text was not persisted: %q", saved.Segments[0].Text)
	}

	// Delete the noisy second sentence ("LU").
	a.deleteSentence(1)
	saved, ok, err = a.store.Episode(ep.ID)
	if err != nil || !ok || len(saved.Segments) != 1 {
		t.Fatalf("expected 1 segment after deletion, got %d (err=%v)", len(saved.Segments), err)
	}
}
