package source

import (
	"net/url"
	"strings"
	"testing"
)

func TestVOALLEFeedListsAllEverydayLessons(t *testing.T) {
	feed := VOALLEFeed()
	if feed.Title != "VOA 日常英语" || len(feed.Items) != 52+30 {
		t.Fatalf("title %q, %d lessons", feed.Title, len(feed.Items))
	}
	if feed.Cover != "https://assets.alexgilfoyle.uk/voa-lle/l1/01-WR9_nsLyaEY.jpg" {
		t.Fatalf("cover = %q", feed.Cover)
	}
	seenGUID := map[string]bool{}
	seenAudio := map[string]bool{}
	for _, item := range feed.Items {
		if seenGUID[item.GUID] {
			t.Fatalf("%s is listed twice", item.GUID)
		}
		seenGUID[item.GUID] = true
		for _, link := range []string{item.AudioURL, item.TranscriptURL, item.Thumb} {
			if u, err := url.Parse(link); err != nil || u.Scheme != "https" {
				t.Fatalf("%s: bad link %q", item.GUID, link)
			}
		}
		if !strings.HasPrefix(item.AudioURL, voaLLER2Base) || !strings.HasSuffix(item.AudioURL, ".mp4") {
			t.Fatalf("%s: expected R2 mp4 URL, got %q", item.GUID, item.AudioURL)
		}
		if !strings.HasPrefix(item.TranscriptURL, voaLLER2Base) || !strings.HasSuffix(item.TranscriptURL, ".vtt") {
			t.Fatalf("%s: expected R2 vtt URL, got %q", item.GUID, item.TranscriptURL)
		}
		if !IsVOALLEImage(item.Thumb) {
			t.Fatalf("%s: expected R2 thumb URL, got %q", item.GUID, item.Thumb)
		}
		if seenAudio[item.AudioURL] {
			t.Fatalf("%s: duplicate media URL %s", item.GUID, item.AudioURL)
		}
		seenAudio[item.AudioURL] = true
		if watchURL, ok := VOALLEWatchURL(item.GUID); !ok || !strings.HasPrefix(watchURL, youtubeWatch) {
			t.Fatalf("%s: bad fallback watch URL %q (%v)", item.GUID, watchURL, ok)
		}
	}
	if got := feed.Items[0].Title; got != "第一级 第1课 · Welcome!" {
		t.Fatalf("first lesson = %q", got)
	}
	if got := feed.Items[52].Title; got != "第二级 第1课 · Budget Cuts" {
		t.Fatalf("level 2 first lesson = %q", got)
	}
	if got := feed.Items[len(feed.Items)-1].Title; got != "第二级 第30课 · Dream a Little Dream" {
		t.Fatalf("last lesson = %q", got)
	}
}

func TestVOALLELevelNamesAndLookup(t *testing.T) {
	names := VOALLELevelNames()
	if len(names) != 2 || names[0] != "第一级" || names[1] != "第二级" {
		t.Fatalf("levels = %v", names)
	}
	for _, tc := range []struct {
		guid string
		want int
		ok   bool
	}{
		{"voa-lle:L1:01", 0, true},
		{"voa-lle:L1:52", 0, true},
		{"voa-lle:L2:01", 1, true},
		{"voa-lle:L2:30", 1, true},
		{"voa-lle:L9:01", 0, false},
		{"nce:NCE1:001&002.Excuse Me", 0, false},
	} {
		got, ok := VOALLELevelOf(tc.guid)
		if got != tc.want || ok != tc.ok {
			t.Fatalf("VOALLELevelOf(%q) = (%d, %v), want (%d, %v)", tc.guid, got, ok, tc.want, tc.ok)
		}
	}
}

func TestVOALLEThumbCandidateURLs(t *testing.T) {
	r2 := "https://assets.alexgilfoyle.uk/voa-lle/l1/01-WR9_nsLyaEY.jpg"
	yt := "https://i.ytimg.com/vi/WR9_nsLyaEY/hqdefault.jpg"
	for _, tc := range []struct {
		in   string
		want []string
	}{
		{r2, []string{r2, yt}},
		{yt, []string{r2, yt}},
		{"https://example.com/pic.jpg", []string{"https://example.com/pic.jpg"}},
	} {
		got := VOALLEThumbCandidateURLs(tc.in)
		if len(got) != len(tc.want) {
			t.Fatalf("VOALLEThumbCandidateURLs(%q) = %v, want %v", tc.in, got, tc.want)
		}
		for i := range tc.want {
			if got[i] != tc.want[i] {
				t.Fatalf("VOALLEThumbCandidateURLs(%q)[%d] = %q, want %q", tc.in, i, got[i], tc.want[i])
			}
		}
	}
}

func TestVOALLEMirrorLessonsMatchCatalogue(t *testing.T) {
	lessons := VOALLEMirrorLessons()
	if len(lessons) != 82 {
		t.Fatalf("len = %d, want 82", len(lessons))
	}
	seenPages := map[string]bool{}
	for _, l := range lessons {
		if !strings.HasPrefix(l.PageURL, "https://learningenglish.voanews.com/") || !strings.HasSuffix(l.PageURL, ".html") {
			t.Fatalf("%s: bad PageURL %q", l.GUID, l.PageURL)
		}
		if seenPages[l.PageURL] {
			t.Fatalf("%s: duplicate PageURL %q", l.GUID, l.PageURL)
		}
		seenPages[l.PageURL] = true
	}
	if lessons[0].VideoKey != "voa-lle/l1/01-WR9_nsLyaEY.mp4" ||
		lessons[0].SubtitleKey != "voa-lle/l1/01-WR9_nsLyaEY.vtt" ||
		lessons[0].ThumbKey != "voa-lle/l1/01-WR9_nsLyaEY.jpg" {
		t.Fatalf("first mirror lesson = %+v", lessons[0])
	}
	if lessons[52].VideoKey != "voa-lle/l2/01-4XaAE5NRHVM.mp4" {
		t.Fatalf("level 2 first video key = %q", lessons[52].VideoKey)
	}
}
