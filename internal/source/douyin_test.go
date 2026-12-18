package source

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func jsonResp(status int, body any) *http.Response {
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

func TestDouyinURLClassification(t *testing.T) {
	secUID := "MS4wLjABAAAALSfR2uRhKs3_4BbUmrr_K4PL7n6eOJvlQ_s7oxBrT1U"
	vid := "7703083027433510137"

	userWithVid := "https://www.douyin.com/user/" + secUID + "?from_tab_name=main&showSubTab=video&vid=" + vid
	v, ok := DouyinVideo(userWithVid)
	if !ok {
		t.Fatalf("expected user link with vid to be recognized as DouyinVideo")
	}
	if v.Origin != Douyin || v.ID != "douyin-"+vid || v.PageURL != "https://www.douyin.com/video/"+vid {
		t.Fatalf("unexpected video: %+v", v)
	}
	if _, ok := VideoOf(v.PageURL); !ok {
		t.Fatalf("VideoOf must recognize canonical Douyin video URL")
	}

	if got := DouyinFeedURL("https://www.douyin.com/user/" + secUID + "?from_tab_name=main"); got != "https://www.douyin.com/user/"+secUID {
		t.Fatalf("unexpected feed URL: %q", got)
	}
	if !IsDouyinSpace("https://www.iesdouyin.com/share/user/" + secUID + "/") {
		t.Fatalf("expected share user link to be Douyin space")
	}
	if DouyinFeedURL("https://www.douyin.com/video/"+vid) != "" {
		t.Fatalf("single video URL must not be treated as a creator feed URL")
	}
}

func TestResolveDouyinSingleVideoAndCreatorFeed(t *testing.T) {
	secUID := "MS4wLjABAAAALSfR2uRhKs3_4BbUmrr_K4PL7n6eOJvlQ_s7oxBrT1U"
	vid := "7703083027433510137"

	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/aweme/v1/web/aweme/detail/":
			return jsonResp(200, map[string]any{
				"status_code": 0,
				"aweme_detail": map[string]any{
					"aweme_id": vid,
					"desc":     "沉浸式在新加坡樟宜机场入住酒店",
					"author": map[string]any{
						"nickname":    "Ben叔学习笔记",
						"sec_uid":     secUID,
						"unique_id":   "BenDaShuBuBen",
						"aweme_count": 15,
					},
					"video": map[string]any{
						"duration": 93000,
						"width":    1920,
						"height":   1080,
						"cover": map[string]any{
							"url_list": []string{"https://example.com/cover.jpg"},
						},
					},
				},
			}), nil
		case "/aweme/v1/web/user/profile/other/":
			return jsonResp(200, map[string]any{
				"status_code": 0,
				"user": map[string]any{
					"nickname":    "Ben叔学习笔记",
					"unique_id":   "BenDaShuBuBen",
					"signature":   "分享旅行途中的实用英语",
					"aweme_count": 15,
					"avatar_larger": map[string]any{
						"url_list": []string{"https://example.com/avatar.jpg"},
					},
				},
			}), nil
		case "/aweme/v1/web/aweme/post/":
			return jsonResp(200, map[string]any{
				"status_code": 0,
				"aweme_list": []map[string]any{
					{
						"aweme_id":    vid,
						"desc":        "沉浸式在新加坡樟宜机场入住酒店",
						"create_time": 1766000000,
						"video": map[string]any{
							"duration": 93000,
							"cover": map[string]any{
								"url_list": []string{"https://example.com/cover1.jpg"},
							},
						},
						"statistics": map[string]any{"digg_count": 12000},
					},
					{
						"aweme_id":    "7703083027433510138",
						"desc":        "沉浸式在吉隆坡机场买电话卡",
						"create_time": 1765900000,
						"video": map[string]any{
							"duration": 108000,
							"cover": map[string]any{
								"url_list": []string{"https://example.com/cover2.jpg"},
							},
						},
						"statistics": map[string]any{"digg_count": 533},
					},
				},
			}), nil
		default:
			return jsonResp(404, nil), nil
		}
	})}

	res := NewResolver()
	res.HTTP = client
	res.DouyinSite = "https://douyin.test"

	// 1. Single video URL returns KindDouyin with full creator metadata.
	got, err := res.Resolve(context.Background(), "https://www.douyin.com/video/"+vid)
	if err != nil {
		t.Fatalf("Resolve single video: %v", err)
	}
	if got.Kind != KindDouyin || got.Douyin == nil {
		t.Fatalf("expected KindDouyin with preview, got %+v", got)
	}
	if got.Douyin.Title != "沉浸式在新加坡樟宜机场入住酒店" || got.Douyin.Author != "Ben叔学习笔记" {
		t.Fatalf("unexpected preview: %+v", got.Douyin)
	}
	if got.Douyin.AuthorURL != "https://www.douyin.com/user/"+secUID || got.Douyin.Resolution != "1080P" || got.Douyin.Duration != 93 {
		t.Fatalf("unexpected creator/video meta: %+v", got.Douyin)
	}

	// 2. Creator profile URL returns KindFeed with profile & posts.
	feedRes, err := res.Resolve(context.Background(), "https://www.douyin.com/user/"+secUID)
	if err != nil {
		t.Fatalf("Resolve creator feed: %v", err)
	}
	if feedRes.Kind != KindFeed {
		t.Fatalf("expected KindFeed, got %v", feedRes.Kind)
	}
	if feedRes.Feed.Title != "Ben叔学习笔记" || feedRes.Feed.Profile.Handle != "抖音号：BenDaShuBuBen" {
		t.Fatalf("unexpected creator profile: %+v", feedRes.Feed)
	}
	if len(feedRes.Feed.Items) != 2 || feedRes.Feed.Items[0].GUID != "douyin-"+vid {
		t.Fatalf("unexpected items: %+v", feedRes.Feed.Items)
	}
}

func TestDouyinLoginError(t *testing.T) {
	res := NewResolver()
	res.HTTP = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return jsonResp(http.StatusForbidden, nil), nil
	})}
	res.DouyinSite = "https://douyin.test"

	_, err := res.Resolve(context.Background(), "https://www.douyin.com/video/7703083027433510137")
	if !errors.Is(err, ErrDouyinLogin) {
		t.Fatalf("expected ErrDouyinLogin on 403, got %v", err)
	}
}
