package source

import (
	"net/url"
	"strings"
	"testing"
)

func TestNCEFeedListsEveryLessonOfTheFourBooks(t *testing.T) {
	feed := NCEFeed()
	if feed.Title != "新概念英语" || len(feed.Items) != 72+96+60+48 {
		t.Fatalf("title %q, %d lessons", feed.Title, len(feed.Items))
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
	if first.Title != "第一册 第1、2课 · Excuse Me" || first.AudioURL != "https://nce.mleo.site/NCE1/001&002.Excuse%20Me.mp3" {
		t.Fatalf("first lesson: %+v", first)
	}
	if last := feed.Items[len(feed.Items)-1]; last.Title != "第四册 第48课 · Planning a Share Portfolio" {
		t.Fatalf("last lesson: %+v", last)
	}
}

func TestNCELessonsCarryTheirIllustrations(t *testing.T) {
	feed := NCEFeed()
	if first := feed.Items[0]; first.Thumb != "https://cdn.jsdelivr.net/gh/xiao2shiqi/visual-nce@"+nceArt.Commit+"/public/images/nce1/l1/thumb.webp" {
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
