package source

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBilibiliLinks(t *testing.T) {
	r := NewResolver()
	v, e := r.Resolve(context.Background(), "https://m.bilibili.com/video/BV1GJ411x7h7/?p=2&share=abc")
	if e != nil || v.Video().ID != "bilibili-BV1GJ411x7h7-p2" || v.URL != "https://www.bilibili.com/video/BV1GJ411x7h7?p=2" {
		t.Fatal(v, e)
	}
	for _, bad := range []string{"https://badbilibili.com/video/BV1GJ411x7h7", v.URL + "bad", "https://www.bilibili.com/video/../"} {
		if _, ok := BilibiliVideo(bad); ok {
			t.Fatal(bad)
		}
	}
	if _, err := FetchVideo(context.Background(), "", v.Video(), t.TempDir(), YouTubeOptions{}); err == nil || !strings.Contains(err.Error(), "登录") {
		t.Fatal(err)
	}
	const base = "https://space.bilibili.com/123"
	for input, want := range map[string]string{"": "/video", "/upload/video": "/video", "/channel/seriesdetail?sid=4": "/lists/4?type=series", "/lists/4": "/lists/4?type=season"} {
		if got := BilibiliFeedURL(base + input); got != base+want {
			t.Error(got)
		}
	}
}
func TestBilibiliSubscription(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "yt-dlp")
	if err := os.WriteFile(bin, []byte(`#!/bin/sh
echo '{"title":"英语","entries":[{"id":"BV1GJ411x7h7","title":"Lesson"},{"url":"https://www.bilibili.com/video/BV1GJ411x7h7","title":"Duplicate"}]}'
`), 0700); err != nil {
		t.Fatal(err)
	}
	r := NewResolver()
	r.BiliTool = func(context.Context) (string, error) { return bin, nil }
	got, err := r.Resolve(context.Background(), "https://space.bilibili.com/123/lists/4?type=season")
	if err != nil || got.Kind != KindFeed || len(got.Feed.Items) != 1 || got.Feed.Items[0].Title != "Lesson" {
		t.Fatal(got, err)
	}
	updated, err := r.FetchFeedUpdates(context.Background(), got.URL, func(string) bool { return true })
	if err != nil || len(updated.Items) != 1 {
		t.Fatal(updated, err)
	}
}
