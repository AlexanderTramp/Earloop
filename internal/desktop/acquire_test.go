package desktop

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"earloop/internal/library"
	"earloop/internal/source"
	"earloop/internal/tools"
	"earloop/internal/transcribe"
)

const fakeFFmpeg = `#!/bin/sh
case "$*" in
  *-map*) for last; do :; done
    if [ -n "$EMBEDDED_SUBTITLES" ]; then printf '%s' "$EMBEDDED_SUBTITLES"; else printf '1\n00:00:00,000 --> 00:00:01,000\nEmbedded line.\n'; fi > "$last" ;;
  *-ar*) for last; do :; done
    # A piece is WAV_SECONDS long, or, in the long-recording tests, 90 seconds
    # for the first piece and 2 for the next.
    secs="${WAV_SECONDS:-1}"
    if [ -n "$PIECES" ]; then case "$5" in 0.000) secs=90 ;; *) secs=2 ;; esac; fi
    head -c $((44 + 32000 * secs)) /dev/zero > "$last" ;;
  *) printf '%s\n' "$LISTING" >&2; exit 1 ;;
esac
`

const fakeCrispASR = `#!/bin/sh
if [ -n "$CRISP_ARGS_FILE" ]; then printf '%s\n' "$*" >> "$CRISP_ARGS_FILE"; fi
if [ -n "$ASR_FAIL" ]; then echo "$ASR_FAIL" >&2; exit 3; fi
while [ $# -gt 0 ]; do case "$1" in -of) out="$2";; -f) wav="$2";; esac; shift; done
printf 'progress = 100%%\n' >&2
if [ -n "$ASR_SUBTITLES" ]; then
  printf '%s' "$ASR_SUBTITLES" > "$out.srt"
elif [ -z "$PIECES" ]; then
  printf '1\n00:00:00,000 --> 00:00:02,000\n Spoken line.\n' > "$out.srt"
elif [ "$(wc -c < "$wav")" -gt 1000000 ]; then
  printf '1\n00:00:00,000 --> 00:00:02,000\n First.\n\n2\n00:00:50,000 --> 00:00:55,000\n Second.\n\n3\n00:01:28,500 --> 00:01:30,000\n Cut off\n' > "$out.srt"
else
  printf '1\n00:00:00,500 --> 00:00:01,500\n Third.\n' > "$out.srt"
fi
`

// fakeYtDlp saves audio and, unless NO_SUBS is set, an official subtitle.
const fakeYtDlp = `#!/bin/sh
for a in "$@"; do case "$a" in */*.%\(ext\)s) out="$(dirname "$a")"; id="$(basename "$a" '.%(ext)s')";; esac; done
printf 'audio-%s' "$id" > "$out/$id.m4a"
if [ -z "$NO_SUBS" ]; then
  if [ -n "$OFFICIAL_SUBTITLES" ]; then printf '%s' "$OFFICIAL_SUBTITLES"; else printf '1\n00:00:00,000 --> 00:00:01,000\nOfficial line.\n'; fi > "$out/$id.en.vtt"
fi
printf '{"title":"Video %s"}' "$id" > "$out/$id.info.json"
`

// installFakeTools puts stand-in programs where the tool manager looks for
// installed copies, so no test downloads anything.
func installFakeTools(t *testing.T, a *app) {
	t.Helper()
	dir := t.TempDir()
	m := &tools.Manager{Dir: dir, Assets: map[string]tools.Asset{}}
	for name, body := range map[string]string{tools.FFmpeg: fakeFFmpeg, tools.CrispASR: fakeCrispASR, tools.YtDlp: fakeYtDlp, "model:base.en": "model", "model:base": "model"} {
		m.Assets[name] = tools.Asset{Dir: name, Entry: "bin", Executable: !strings.HasPrefix(name, "model:")}
		path := filepath.Join(dir, name, "bin")
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	a.tools = m
	a.jobPrefs = preferences{Transcribe: true, Model: "base.en"}
}

func writeMedia(t *testing.T, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestMediaWithoutSubtitlesIsTranscribed(t *testing.T) {
	a := newImportTestApp(t, podcastServer(t))
	installFakeTools(t, a)
	var progress []string
	out, err := a.workPaths(context.Background(), func(status string) { progress = append(progress, status) }, []string{writeMedia(t, "talk.wav", testWAV())})
	if err != nil || len(out.episodes) != 1 {
		t.Fatalf("%+v, %v", out, err)
	}
	if !slices.Contains(progress, "正在生成字幕 0%") || !slices.Contains(progress, "正在准备音频…") {
		t.Fatalf("subtitle progress should describe the work without filenames: %q", progress)
	}
	ep := out.episodes[0].episode
	if ep.SubtitleSource != "自动转写（Whisper base）" || ep.Segments[0].Text != "Spoken line." || ep.Source != "本地文件" {
		t.Fatalf("episode = %+v", ep)
	}
	if got := sourceLabel(ep); got != "本地文件 / 自动转写（Whisper base）" {
		t.Fatalf("label = %q", got)
	}
}

func TestVideoWithEmbeddedSubtitlesSkipsRecognition(t *testing.T) {
	a := newImportTestApp(t, podcastServer(t))
	installFakeTools(t, a)
	t.Setenv("LISTING", "  Stream #0:2[0x3](eng): Subtitle: mov_text (tx3g / 0x67337874)")
	out, err := a.workPaths(context.Background(), func(string) {}, []string{writeMedia(t, "clip.mp4", []byte("video"))})
	if err != nil || len(out.episodes) != 1 {
		t.Fatalf("%+v, %v", out, err)
	}
	if ep := out.episodes[0].episode; ep.SubtitleSource != subtitleEmbedded || ep.Segments[0].Text != "Embedded line." {
		t.Fatalf("episode = %+v", ep)
	}

	// Without a subtitle track the same video falls back to recognition.
	t.Setenv("LISTING", "  Stream #0:1(eng): Audio: aac")
	if out, err = a.workPaths(context.Background(), func(string) {}, []string{writeMedia(t, "plain.mp4", []byte("video2"))}); err != nil {
		t.Fatal(err)
	}
	if ep := out.episodes[0].episode; !strings.HasPrefix(ep.SubtitleSource, subtitleTranscript) {
		t.Fatalf("episode = %+v", ep)
	}
}

func TestRecognitionOffReportsBatchFilesInsteadOfAsking(t *testing.T) {
	a := newImportTestApp(t, podcastServer(t))
	installFakeTools(t, a)
	a.jobPrefs.Transcribe = false
	paths := []string{writeMedia(t, "a.wav", testWAV()), writeMedia(t, "b.wav", append(testWAV(), 1))}
	if _, err := a.workPaths(context.Background(), func(string) {}, paths); err == nil || !strings.Contains(err.Error(), "自动转写未开启") {
		t.Fatalf("err = %v", err)
	}
}

func TestYouTubeShowItemUsesOfficialSubtitlesThenRecognition(t *testing.T) {
	a := newImportTestApp(t, podcastServer(t))
	installFakeTools(t, a)
	show := library.Show{ID: "s1", Title: "Daily English", FeedURL: "https://www.youtube.com/feeds/videos.xml?playlist_id=UULFx"}
	item := library.ShowItem{GUID: "yt:video:abcDEF12345", Title: "Fill me in", AudioURL: "https://www.youtube.com/watch?v=abcDEF12345"}

	out, err := a.workShowItem(context.Background(), func(string) {}, show, item)
	if err != nil || len(out.episodes) != 1 {
		t.Fatalf("%+v, %v", out, err)
	}
	got := out.episodes[0]
	if got.showID != "s1" || got.guid != item.GUID || got.episode.Title != "Fill me in" || got.episode.Source != "YouTube · Daily English" || got.episode.SubtitleSource != subtitleOfficial {
		t.Fatalf("imported = %+v", got)
	}

	t.Setenv("NO_SUBS", "1")
	item.AudioURL = "https://www.youtube.com/watch?v=zzzDEF12345"
	if out, err = a.workShowItem(context.Background(), func(string) {}, show, item); err != nil {
		t.Fatal(err)
	}
	if ep := out.episodes[0].episode; !strings.HasPrefix(ep.SubtitleSource, subtitleTranscript) {
		t.Fatalf("a video without subtitles must be recognised: %+v", ep)
	}
}

func TestPodcastItemWithoutTranscriptIsRecognised(t *testing.T) {
	srv := podcastServer(t)
	a := newImportTestApp(t, srv)
	installFakeTools(t, a)
	show := library.Show{ID: "s1", Title: "Everyday English", FeedURL: srv.URL + "/feed"}
	item := library.ShowItem{GUID: "g", Title: "No transcript", AudioURL: srv.URL + "/ep1.wav"}
	out, err := a.workShowItem(context.Background(), func(string) {}, show, item)
	if err != nil || len(out.episodes) != 1 {
		t.Fatalf("%+v, %v", out, err)
	}
	if ep := out.episodes[0].episode; ep.Source != "播客 · Everyday English" || !strings.HasPrefix(ep.SubtitleSource, subtitleTranscript) {
		t.Fatalf("episode = %+v", ep)
	}
	item.TranscriptURL = srv.URL + "/ep1.srt"
	if out, err = a.workShowItem(context.Background(), func(string) {}, show, item); err != nil || out.episodes[0].episode.SubtitleSource != subtitleOfficial {
		t.Fatalf("a published transcript wins: %+v, %v", out, err)
	}
}

func TestApplyOutcomeKeepsTheEpisodeBeingStudied(t *testing.T) {
	a := newImportTestApp(t, podcastServer(t))
	installFakeTools(t, a)
	for _, name := range []string{"first.wav", "second.wav"} {
		path := writeMedia(t, name, append(testWAV(), byte(len(name))))
		found, err := a.findSubtitles(context.Background(), func(string) {}, path, name, "en", false)
		if err != nil {
			t.Fatal(err)
		}
		ep, err := a.episodeWith(path, name, "本地文件", found)
		if err != nil {
			t.Fatal(err)
		}
		a.applyOutcome(outcome{episodes: []importedEpisode{{episode: ep}}})
	}
	studying := a.item().Episode.ID
	a.applyOutcome(outcome{message: "工具已就绪"})
	if a.item() == nil || a.item().Episode.ID != studying || !strings.Contains(a.notice, "工具已就绪") {
		t.Fatalf("selection moved: item=%v notice=%q", a.item(), a.notice)
	}
}

func TestRefreshAllStoresNewEpisodesAndReports(t *testing.T) {
	srv := podcastServer(t)
	a := newImportTestApp(t, srv)
	feed, err := source.FetchFeed(context.Background(), srv.Client(), srv.URL+"/feed")
	if err != nil {
		t.Fatal(err)
	}
	show, items := newShow(srv.URL+"/feed", feed)
	if _, err = a.store.SaveShow(show, items[:0]); err != nil {
		t.Fatal(err)
	}
	broken := library.Show{ID: "broken", Title: "Broken", FeedURL: srv.URL + "/missing"}
	if _, err = a.store.SaveShow(broken, nil); err != nil {
		t.Fatal(err)
	}
	a.reloadShows()

	shows := append([]library.Show(nil), a.shows...)
	a.applyRefresh(shows, fetchShows(context.Background(), source.Resolver{HTTP: srv.Client()}, shows, nil), false)
	if !strings.Contains(a.notice, "新增 1 集") || !strings.Contains(a.notice, "Everyday English") {
		t.Fatalf("a scheduled run reports new episodes: %q", a.notice)
	}
	if a.autoUpdatedAt.IsZero() || len(a.shows) != 2 {
		t.Fatalf("checked at %v, shows %d", a.autoUpdatedAt, len(a.shows))
	}

	a.notice = ""
	a.applyRefresh(shows, fetchShows(context.Background(), source.Resolver{HTTP: srv.Client()}, shows, nil), false)
	if a.notice != "" {
		t.Fatalf("a scheduled run with nothing new stays silent: %q", a.notice)
	}
	a.applyRefresh(shows, fetchShows(context.Background(), source.Resolver{HTTP: srv.Client()}, shows, nil), true)
	if !strings.Contains(a.err, "1 个读取失败") {
		t.Fatalf("a manual run reports failures: %q", a.err)
	}
}

func TestAutoUpdateDueFollowsTheChosenInterval(t *testing.T) {
	a := &app{}
	now := time.Now()
	if a.autoUpdateDue(now) {
		t.Fatal("zero preferences turn updates off")
	}
	a.prefs.AutoUpdateHours = 6
	if !a.autoUpdateDue(now) {
		t.Fatal("never checked means due")
	}
	a.autoUpdatedAt = now.Add(-5 * time.Hour)
	if a.autoUpdateDue(now) {
		t.Fatal("not due yet")
	}
	a.autoUpdatedAt = now.Add(-7 * time.Hour)
	if !a.autoUpdateDue(now) {
		t.Fatal("due")
	}
}

func TestPreferencesPersistOverDefaults(t *testing.T) {
	a := newImportTestApp(t, podcastServer(t))
	a.loadPreferences()
	if !reflect.DeepEqual(a.prefs, defaultPreferences) {
		t.Fatalf("defaults = %+v", a.prefs)
	}
	a.prefs.Transcribe, a.prefs.Browser, a.prefs.AutoUpdateHours = false, "chrome", 0
	a.savePreferences()
	a.prefs = preferences{}
	a.loadPreferences()
	if a.prefs.Transcribe || a.prefs.Browser != "chrome" || a.prefs.AutoUpdateHours != 0 || a.prefs.Model != "small.en" {
		t.Fatalf("loaded = %+v", a.prefs)
	}
}

func TestSearchResultsAreShownAndSubscribable(t *testing.T) {
	a := newImportTestApp(t, podcastServer(t))
	a.page = pageImport
	a.searchQuery = "all ears english"
	a.finishSearch([]source.SearchResult{{Title: "All Ears English", Author: "Lindsay", Kind: "播客", Link: "https://feeds/x"}}, nil)
	tt := newTester(a, 1120, 900)
	for _, want := range []string{"All Ears English", "播客 · Lindsay", "订阅"} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q on the import page", want)
		}
	}
	a.finishSearch(nil, nil)
	if tt = newTester(a, 1120, 900); !tt.HasText("没有找到相关节目") {
		t.Fatal("an empty search must say so")
	}
	a.finishSearch(nil, context.DeadlineExceeded)
	if tt = newTester(a, 1120, 900); !tt.HasText("context deadline exceeded") {
		t.Fatal("a failed search must show why")
	}
	a.finishSearch([]source.SearchResult{{Title: "All Ears English", Kind: "播客", Link: "https://feeds/x"}}, nil)
	a.searchQuery = "  "
	if tt = newTester(a, 1120, 900); tt.HasText("All Ears English") || a.searched || len(a.searchResults) != 0 {
		t.Fatal("clearing the search box must clear its results")
	}
}

func TestSettingsPagesRender(t *testing.T) {
	a := newImportTestApp(t, podcastServer(t))
	a.prefs = defaultPreferences
	for _, tab := range []settingsTab{settingsTools, settingsUpdate} {
		a.openSettings(tab)
		tt := newTester(a, 1120, 900)
		want := map[settingsTab][]string{settingsTools: {"自动转写", "识别模型", "yt-dlp", "YouTube 登录状态", "在应用内登录 YouTube"}, settingsUpdate: {"自动检查订阅", "立即检查全部订阅"}}[tab]
		for _, text := range want {
			if !tt.HasText(text) {
				t.Fatalf("tab %d is missing %q", tab, text)
			}
		}
	}
	a.openSettings(settingsTools)
	tt := newTester(a, 1120, 900)
	if err := tt.Click("没有字幕时自动转写"); err != nil || a.prefs.Transcribe {
		t.Fatalf("turning recognition off: %v, %+v", err, a.prefs)
	}
}

// recommend makes the given shows the recommendations of the learner's region.
func recommend(t *testing.T, a *app, shows ...recommendation) {
	t.Helper()
	setRecommendations(t, shows, regionGlobal)
	a.prefs.Region = regionGlobal
}

// setRecommendationList replaces the recommendation list and returns the
// previous one. It lives in the tests because only they swap the embedded
// list; production reads it through recommendationList.
func setRecommendationList(list []recommendation) []recommendation {
	recommendationsMu.Lock()
	defer recommendationsMu.Unlock()
	previous := recommendations
	recommendations = list
	return previous
}

// setRecommendations replaces the list for the test, making every show a
// default of the region.
func setRecommendations(t *testing.T, shows []recommendation, region string) {
	t.Helper()
	var list []recommendation
	for _, s := range shows {
		s.Region, s.Default, s.Group = region, true, "learning"
		list = append(list, s)
	}
	saved := setRecommendationList(list)
	t.Cleanup(func() { setRecommendationList(saved) })
}

func TestDefaultSubscriptionsAreSeededOnceAndSurviveUnsubscribe(t *testing.T) {
	srv := podcastServer(t)
	a := newImportTestApp(t, srv)
	recommend(t, a, recommendation{Name: "Everyday English", Link: srv.URL + "/feed"}, recommendation{Name: "Offline", Link: srv.URL + "/missing"})

	pending := a.pendingDefaults()
	if len(pending) != 2 {
		t.Fatalf("pending = %+v", pending)
	}
	a.page = pageHome
	results := fetchDefaults(context.Background(), a.resolver, pending, func(i int, r refreshed) {
		if a.applyDefault(pending[i], r) {
			a.reloadShows()
		}
	})
	a.reportDefaults(pending, results)
	if len(a.shows) != 1 {
		t.Fatalf("shows = %d", len(a.shows))
	}
	if !strings.Contains(a.err, "Offline 暂时无法连接") {
		t.Fatalf("an unreachable default must be reported: %q", a.err)
	}
	if len(a.items) != 0 || a.page != pageHome || len(a.jobs) != 0 {
		t.Fatalf("subscribing downloads nothing: items=%d page=%d jobs=%d", len(a.items), a.page, len(a.jobs))
	}
	if !strings.Contains(a.notice, "已为你订阅 1 个推荐节目：Everyday English") {
		t.Fatalf("notice = %q", a.notice)
	}
	if left := a.pendingDefaults(); len(left) != 1 || left[0].Name != "Offline" {
		t.Fatalf("an unreachable show is retried next launch: %+v", left)
	}

	if err := a.store.DeleteShow(a.shows[0].ID); err != nil {
		t.Fatal(err)
	}
	a.reloadShows()
	if left := a.pendingDefaults(); len(left) != 1 {
		t.Fatalf("an unsubscribed show must not return: %+v", left)
	}
}

func TestRegionSubscriptionsListTheRecommendedShows(t *testing.T) {
	if got := len(defaultShowsOf(regionGlobal)); got != 10 {
		t.Fatalf("global: got %d", got)
	}
	if got := len(defaultShowsOf(regionChina)); got != 10 {
		t.Fatalf("china: got %d", got)
	}
	bili := map[string]string{
		"https://space.bilibili.com/3747575628827676/video": "EnglishWithEvie",
		"https://space.bilibili.com/3546896268266167/video": "VolkaEnglish",
		"https://space.bilibili.com/385979916/video":        "跟着Lucy学英语",
	}
	news := 0
	for _, r := range defaultShowsOf(regionChina) {
		switch {
		case r.Group == "news":
			news++
		case source.BilibiliFeedURL(r.Link) != "":
			if r.Group != "learning" || bili[r.Link] != r.Name {
				t.Fatalf("unexpected Bilibili default: %+v", r)
			}
			delete(bili, r.Link)
		case !strings.HasPrefix(r.Link, "https://www.xiaoyuzhoufm.com/podcast/"):
			t.Fatalf("unexpected mainland recommendation: %+v", r)
		}
	}
	if len(bili) > 0 {
		t.Fatalf("missing Bilibili defaults: %v", bili)
	}
	if news != 2 {
		t.Fatalf("mainland default news shows = %d, want 2", news)
	}
}

func TestNothingIsSubscribedBeforeTheRegionIsChosen(t *testing.T) {
	srv := podcastServer(t)
	a := newImportTestApp(t, srv)
	setRecommendations(t, []recommendation{{Name: "Everyday English", Link: srv.URL + "/feed"}}, regionChina)

	if pending := a.pendingDefaults(); len(pending) != 0 {
		t.Fatalf("pending = %+v", pending)
	}
	a.needsSetup = true
	a.closed = true // the background fetch of the shows then changes nothing
	a.chooseRegion(regionChina)
	if a.needsSetup || a.prefs.Region != regionChina {
		t.Fatalf("the choice must end the setup: %+v", a.prefs)
	}
	if saved, _ := a.store.Get(preferencesKey); !strings.Contains(saved, `"region":"china"`) {
		t.Fatalf("the region must be remembered: %s", saved)
	}
	if pending := a.pendingDefaults(); len(pending) != 1 {
		t.Fatalf("the chosen region's shows are due: %+v", pending)
	}
}
func TestFirstRunSetupAsksForTheRegion(t *testing.T) {
	a := newImportTestApp(t, podcastServer(t))
	a.needsSetup = true
	a.closed = true // choosing starts the background fetch of the shows; keep it inert
	for _, size := range homeSizes {
		tt := newTester(a, size[0], size[1])
		saveScreenshot(t, tt, "setup-region", size)
		for _, text := range []string{"欢迎使用 Earloop", "选择国内", "选择国外", "Learning English Conversations", "EnglishWithEvie", "VolkaEnglish", "跟着Lucy学英语"} {
			if !tt.HasText(text) {
				t.Fatalf("the setup is missing %q", text)
			}
		}
	}
	tt := newTester(a, 1120, 760)
	if err := tt.Click("选择国内"); err != nil {
		t.Fatal(err)
	}
	if a.needsSetup || a.prefs.Region != regionChina {
		t.Fatalf("choosing 国内 must end the setup: needsSetup=%v region=%q", a.needsSetup, a.prefs.Region)
	}
	if tt = newTester(a, 1120, 900); tt.HasText("欢迎使用 Earloop") {
		t.Fatal("the setup must go away once a region is chosen")
	}
}

func TestAYouTubeShowIsNotTheRecommendedXiaoyuzhouShow(t *testing.T) {
	a := newImportTestApp(t, podcastServer(t))
	a.shows = []library.Show{{ID: "y", Title: "All Ears English", FeedURL: "https://www.youtube.com/feeds/videos.xml?playlist_id=x"}}
	if _, ok := a.subscribedDefault(recommendation{Name: "All Ears English", Link: "https://www.xiaoyuzhoufm.com/podcast/p"}); ok {
		t.Fatal("a subscription of another channel must not stand in for the recommendation")
	}
	if _, ok := a.subscribedDefault(recommendation{Name: "All Ears English", Link: "https://www.youtube.com/channel/c"}); !ok {
		t.Fatal("the same channel counts")
	}
}

func TestNewestItemPrefersTheLatestPublishDate(t *testing.T) {
	items := []library.ShowItem{{GUID: "a", Published: 10}, {GUID: "b", Published: 30}, {GUID: "c", Published: 20}}
	if got, _ := newestItem(items); got.GUID != "b" {
		t.Fatalf("got %s", got.GUID)
	}
	undated := []library.ShowItem{{GUID: "first"}, {GUID: "second"}}
	if got, _ := newestItem(undated); got.GUID != "first" {
		t.Fatalf("feed order decides when dates are missing: %s", got.GUID)
	}
	if _, ok := newestItem(nil); ok {
		t.Fatal("an empty feed has no latest episode")
	}
}

func TestChinesePodcastIsRecognisedWithTheMultilingualModel(t *testing.T) {
	srv := podcastServer(t)
	a := newImportTestApp(t, srv)
	installFakeTools(t, a)
	show := library.Show{ID: "s1", Title: "机核游戏频道", FeedURL: srv.URL + "/feed"}
	item := library.ShowItem{GUID: "g", Title: "元宇宙批评", AudioURL: srv.URL + "/ep1.wav"}
	out, err := a.workShowItem(context.Background(), func(string) {}, show, item)
	if err != nil || len(out.episodes) != 1 {
		t.Fatalf("%+v, %v", out, err)
	}
	if got := out.episodes[0].episode.SubtitleSource; !strings.HasSuffix(got, "（Whisper base）") {
		t.Fatalf("a Chinese episode needs the model without .en: %s", got)
	}
	if asrModelFor("small.en", "en") != "small.en" || asrModelFor("small.en", "zh") != "small" || asrModelFor("small.en", transcribe.Auto) != "small" || asrModelFor("large-v3-turbo", "zh") != "large-v3-turbo" {
		t.Fatal("model choice per language")
	}
}

func TestDefaultShowsAppearAsEachListingArrives(t *testing.T) {
	srv := podcastServer(t)
	slow := make(chan struct{})
	slowSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-slow
		http.NotFound(w, r)
	}))
	t.Cleanup(slowSrv.Close)
	t.Cleanup(func() {
		select {
		case <-slow:
		default:
			close(slow)
		}
	})
	a := newImportTestApp(t, srv)
	pending := []recommendation{{Name: "Slow", Link: slowSrv.URL + "/feed"}, {Name: "Fast", Link: srv.URL + "/feed"}}

	arrived := make(chan string, 2)
	finished := make(chan struct{})
	go func() {
		fetchDefaults(context.Background(), a.resolver, pending, func(i int, r refreshed) { arrived <- pending[i].Name })
		close(finished)
	}()
	select {
	case name := <-arrived:
		if name != "Fast" {
			t.Fatalf("first to arrive = %s", name)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a fast show must not wait for a slow one")
	}
	select {
	case <-finished:
		t.Fatal("the slow show was still being read")
	default:
	}
	close(slow)
	<-finished
}

// A refresh reads a listing only up to the episodes the subscription already
// lists: a check for updates costs the episodes above them.
func TestRefreshReadsOnlyTheEpisodesItDoesNotList(t *testing.T) {
	var b strings.Builder
	b.WriteString(`<rss version="2.0"><channel><title>Everyday English</title>`)
	for i := 0; i < 5; i++ {
		fmt.Fprintf(&b, `<item><title>Ep %d</title><guid>g%d</guid><enclosure url="https://x.test/%d.mp3" type="audio/mpeg"/></item>`, i, i, i)
	}
	b.WriteString(`</channel></rss>`)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, b.String()) }))
	defer srv.Close()
	show := library.Show{ID: "show-1", Title: "Everyday English", FeedURL: srv.URL + "/feed.xml"}
	resolver := source.Resolver{HTTP: srv.Client()}

	// g3 is the newest episode the subscription lists.
	refreshed := fetchShows(context.Background(), resolver, []library.Show{show}, []map[string]bool{{"g3": true}})
	if err := refreshed[0].err; err != nil {
		t.Fatal(err)
	}
	if len(refreshed[0].items) != 4 || refreshed[0].items[3].GUID != "g3" {
		t.Fatalf("read %d episodes: %+v", len(refreshed[0].items), refreshed[0].items)
	}
	// A listing the subscription has nothing of is read as usual.
	full := fetchShows(context.Background(), resolver, []library.Show{show}, nil)
	if len(full[0].items) != 5 {
		t.Fatalf("read %d episodes in full", len(full[0].items))
	}
}

// The app hands a refresh the newest episodes each subscription lists, taken
// from the store.
func TestKnownEpisodesComeFromTheStore(t *testing.T) {
	srv := podcastServer(t)
	a := newImportTestApp(t, srv)
	feed, err := source.FetchFeed(context.Background(), srv.Client(), srv.URL+"/feed")
	if err != nil {
		t.Fatal(err)
	}
	show, items := newShow(srv.URL+"/feed", feed)
	if _, err = a.store.SaveShow(show, items); err != nil {
		t.Fatal(err)
	}
	known := a.knownEpisodes([]library.Show{show})
	if len(known) != 1 {
		t.Fatalf("known %v", known)
	}
	for _, item := range items {
		if !known[0][item.GUID] {
			t.Fatalf("%s is listed but not known", item.GUID)
		}
	}
	if len(known[0]) != len(items) {
		t.Fatalf("known %d of %d listed episodes", len(known[0]), len(items))
	}
}
