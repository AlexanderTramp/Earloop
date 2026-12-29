package source

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
)

func TestNCEFeedListsEveryLessonOfTheFourBooks(t *testing.T) {
	feed := NCEFeed()
	if feed.Title != "新概念英语" || len(feed.Items) != 72+96+60+48 {
		t.Fatalf("title %q, %d lessons", feed.Title, len(feed.Items))
	}
	if feed.Cover != "https://assets.alexgilfoyle.uk/nce/audio/NCE1/NCE1.jpg" {
		t.Fatalf("cover = %q", feed.Cover)
	}
	seen := map[string]bool{}
	for _, item := range feed.Items {
		if seen[item.GUID] {
			t.Fatalf("%s is listed twice", item.GUID)
		}
		seen[item.GUID] = true
		for _, link := range []string{item.AudioURL, item.TranscriptURL, item.Thumb} {
			if u, err := url.Parse(link); err != nil || u.Scheme != "https" {
				t.Fatalf("%s: bad link %q", item.GUID, link)
			}
		}
		if !strings.HasSuffix(item.AudioURL, ".mp3") || !strings.HasSuffix(item.TranscriptURL, ".lrc") {
			t.Fatalf("%s: %q, %q", item.GUID, item.AudioURL, item.TranscriptURL)
		}
	}
	first := feed.Items[0]
	if first.Title != "第一册 第1、2课 · Excuse Me" || first.AudioURL != "https://assets.alexgilfoyle.uk/nce/audio/NCE1/001&002.Excuse%20Me.mp3" {
		t.Fatalf("first lesson: %+v", first)
	}
	if first.TranscriptURL != "https://assets.alexgilfoyle.uk/nce/audio/NCE1/001&002.Excuse%20Me.lrc" {
		t.Fatalf("first transcript: %+v", first)
	}
	if last := feed.Items[len(feed.Items)-1]; last.Title != "第四册 第48课 · Planning a Share Portfolio" {
		t.Fatalf("last lesson: %+v", last)
	}
}

func TestNCELessonsCarryTheirIllustrations(t *testing.T) {
	feed := NCEFeed()
	if first := feed.Items[0]; first.Thumb != "https://assets.alexgilfoyle.uk/nce/visual-nce/"+nceArt.Commit+"/public/images/nce1/l1/thumb.webp" {
		t.Fatalf("a lesson's cover is its own picture: %q", first.Thumb)
	}
	scenes := NCEScenes(feed.Items[0].GUID)
	if len(scenes) != 6 || scenes[0].At != 0 || !strings.HasSuffix(scenes[1].URL, "/nce1/l1/1.webp") || scenes[1].At != 15.1 {
		t.Fatalf("scenes follow the story: %+v", scenes)
	}
	for _, item := range feed.Items {
		scenes := NCEScenes(item.GUID)
		if len(scenes) == 0 || scenes[0].At != 0 {
			t.Fatalf("%s: every lesson has a first picture: %+v", item.GUID, scenes)
		}
		for i := 1; i < len(scenes); i++ {
			if scenes[i].At <= scenes[i-1].At {
				t.Fatalf("%s: scenes are in time order: %+v", item.GUID, scenes)
			}
		}
	}
	// Lessons the illustrators have not drawn a cover for use a scene.
	if got := feed.Items[72].Thumb; !strings.Contains(got, "/nce2/l1/scene1_b.webp") {
		t.Fatalf("a lesson with no cover uses its first scene: %q", got)
	}
	if NCEScenes("https://example.com/ep") != nil || NCEScenes("nce:NCE9:01.x") != nil {
		t.Fatal("other episodes have no scenes")
	}
}

func TestNCECandidateURLsAndIsNCEImage(t *testing.T) {
	r2Audio := nceR2AudioRoot + "NCE1/001&002.Excuse%20Me.mp3"
	origAudio := nceOriginRoot + "NCE1/001&002.Excuse%20Me.mp3"
	for _, tc := range []struct {
		in   string
		want []string
	}{
		{r2Audio, []string{r2Audio, origAudio}},
		{origAudio, []string{r2Audio, origAudio}},
		{
			nceR2ImageHost + "abc/public/images/nce1/l1/thumb.webp",
			[]string{
				nceR2ImageHost + "abc/public/images/nce1/l1/thumb.webp",
				nceOriginImgHost + "abc/public/images/nce1/l1/thumb.webp",
				nceFastlyImgHost + "abc/public/images/nce1/l1/thumb.webp",
			},
		},
		{
			nceOriginImgHost + "abc/public/images/nce1/l1/thumb.webp",
			[]string{
				nceR2ImageHost + "abc/public/images/nce1/l1/thumb.webp",
				nceOriginImgHost + "abc/public/images/nce1/l1/thumb.webp",
				nceFastlyImgHost + "abc/public/images/nce1/l1/thumb.webp",
			},
		},
		{"https://example.com/audio.mp3", []string{"https://example.com/audio.mp3"}},
	} {
		got := NCECandidateURLs(tc.in)
		if len(got) != len(tc.want) {
			t.Fatalf("NCECandidateURLs(%q) = %v, want %v", tc.in, got, tc.want)
		}
		for i := range tc.want {
			if got[i] != tc.want[i] {
				t.Fatalf("NCECandidateURLs(%q)[%d] = %q, want %q", tc.in, i, got[i], tc.want[i])
			}
		}
	}
	for _, u := range []string{
		r2Audio,
		origAudio,
		nceR2ImageHost + "abc/public/images/nce1/l1/0.webp",
		nceOriginImgHost + "abc/public/images/nce1/l1/0.webp",
		nceFastlyImgHost + "abc/public/images/nce1/l1/0.webp",
	} {
		if !IsNCEImage(u) {
			t.Errorf("IsNCEImage(%q) = false, want true", u)
		}
	}
	if IsNCEImage("https://example.com/pic.jpg") {
		t.Error("non-NCE image matched IsNCEImage")
	}
}

func TestNCEMirrorFileLists(t *testing.T) {
	audio := NCEAudioFiles()
	if len(audio) != 556 {
		t.Fatalf("NCEAudioFiles len = %d, want 556", len(audio))
	}
	images := NCEImageFiles()
	if len(images) == 0 {
		t.Fatal("NCEImageFiles empty")
	}
	seen := map[string]bool{}
	for _, f := range append(append([]NCEMirrorFile{}, audio...), images...) {
		if seen[f.Key] {
			t.Fatalf("duplicate key %q", f.Key)
		}
		seen[f.Key] = true
		if f.ContentType == "" || len(f.Sources) == 0 {
			t.Fatalf("incomplete mirror file %+v", f)
		}
	}
}

func TestDownloadAndDownloadTextFallBackFromR2ToOrigin(t *testing.T) {
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Host+r.URL.Path)
		if strings.Contains(r.Host, "assets.alexgilfoyle.uk") {
			http.Error(w, "mirror down", http.StatusBadGateway)
			return
		}
		if strings.HasSuffix(r.URL.Path, ".lrc") {
			w.Write([]byte("[00:00.00]Hello | 你好\n"))
			return
		}
		w.Header().Set("Content-Type", "audio/mpeg")
		w.Write([]byte("mp3data"))
	}))
	defer srv.Close()

	client := &http.Client{Transport: rewriteTransport{target: srv.URL}}
	dir := t.TempDir()
	rawAudio := nceR2AudioRoot + "NCE1/001&002.Excuse%20Me.mp3"
	got, err := Download(context.Background(), client, rawAudio, dir, nil)
	if err != nil {
		t.Fatalf("Download failed: %v", err)
	}
	if data, _ := os.ReadFile(got); string(data) != "mp3data" {
		t.Fatalf("downloaded body = %q", data)
	}
	if len(seen) != 2 || !strings.HasPrefix(seen[0], "assets.alexgilfoyle.uk/") || !strings.HasPrefix(seen[1], "nce.mleo.site/") {
		t.Fatalf("Download attempt order = %v", seen)
	}

	seen = nil
	rawLRC := nceR2AudioRoot + "NCE1/001&002.Excuse%20Me.lrc"
	text, err := DownloadText(context.Background(), client, rawLRC)
	if err != nil {
		t.Fatalf("DownloadText failed: %v", err)
	}
	if !strings.Contains(string(text), "Hello") {
		t.Fatalf("DownloadText body = %q", text)
	}
	if len(seen) != 2 || !strings.HasPrefix(seen[0], "assets.alexgilfoyle.uk/") || !strings.HasPrefix(seen[1], "nce.mleo.site/") {
		t.Fatalf("DownloadText attempt order = %v", seen)
	}
}

type rewriteTransport struct{ target string }

func (rt rewriteTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	u, err := url.Parse(rt.target)
	if err != nil {
		return nil, err
	}
	clone := req.Clone(req.Context())
	clone.URL.Scheme = u.Scheme
	clone.URL.Host = u.Host
	clone.Host = req.URL.Host
	return http.DefaultTransport.RoundTrip(clone)
}
