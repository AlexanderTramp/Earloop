package source

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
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
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	r.HTTP = &http.Client{Transport: rewrite{srv.URL}}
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

func TestBilibiliCollectionPages(t *testing.T) {
	const link = "https://space.bilibili.com/3546896268266167/lists/5547416?type=season"
	for _, complete := range []bool{true, false} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			switch req.URL.Query().Get("page_num") {
			case "1":
				io.WriteString(w, `{"code":0,"data":{"meta":{"title":"英语"},"page":{"total":2},"archives":[{"bvid":"BV16M7uzSENV","title":"第一课","pubdate":1,"pic":"//i1.hdslb.com/a.jpg","stat":{"view":142}}]}}`)
			case "2":
				if !complete {
					http.Error(w, "busy", 412)
					return
				}
				io.WriteString(w, `{"code":0,"data":{"meta":{"title":"英语"},"page":{"total":2},"archives":[{"bvid":"BV1LqjizQE4f","title":"第二课","pubdate":2}]}}`)
			default:
				http.NotFound(w, req)
			}
		}))
		t.Cleanup(srv.Close)
		r := Resolver{HTTP: &http.Client{Transport: rewrite{srv.URL}}}
		feed, err := r.FetchFeed(context.Background(), link)
		if !complete {
			if err == nil || len(feed.Items) > 0 {
				t.Fatal("truncated collection replaced a complete one")
			}
			continue
		}
		if err != nil || len(feed.Items) != 2 || feed.Items[0].Title != "第一课" || feed.Items[0].Views != 142 || feed.Items[0].Thumb != "https://i1.hdslb.com/a.jpg" {
			t.Fatal(feed, err)
		}
	}
}

func TestBilibiliDataRecoversFrom412WithBuvid(t *testing.T) {
	var buvidAsked bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/x/frontend/finger/spi":
			buvidAsked = true
			io.WriteString(w, `{"code":0,"data":{"b_3":"visitor-3","b_4":"visitor-4"}}`)
		case "/x/web-interface/view":
			if !strings.Contains(req.Header.Get("Cookie"), "buvid3=visitor-3") {
				http.Error(w, "risk control", http.StatusPreconditionFailed)
				return
			}
			io.WriteString(w, `{"code":0,"data":{"bvid":"BV17FySzaEEx","title":"慢速英语"}}`)
		default:
			http.NotFound(w, req)
		}
	}))
	defer srv.Close()
	r := NewResolver()
	r.HTTP = &http.Client{Transport: rewrite{srv.URL}}
	info, err := r.biliInfo(context.Background(), "bvid=BV17FySzaEEx")
	if err != nil || info.Title != "慢速英语" || !buvidAsked {
		t.Fatalf("info=%+v err=%v buvid=%v", info, err, buvidAsked)
	}
}
