package source

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

const biliAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

// biliSession keeps the anonymous browser cookies Bilibili hands out. Without
// buvid3/buvid4 the metadata API answers 412 after a few requests.
type biliSession struct {
	mu    sync.Mutex
	buvid string
}

func (r Resolver) biliCookies(login, buvid string) string {
	var parts []string
	if login = strings.TrimSpace(login); login != "" {
		parts = append(parts, login)
	}
	if buvid != "" {
		parts = append(parts, buvid)
	}
	return strings.Join(parts, "; ")
}

func (r Resolver) biliLoginCookie() string {
	if r.BiliCookie == nil {
		return ""
	}
	return r.BiliCookie()
}

func (r Resolver) cachedBuvid() string {
	if r.bili == nil {
		return ""
	}
	r.bili.mu.Lock()
	defer r.bili.mu.Unlock()
	return r.bili.buvid
}

func (r Resolver) storeBuvid(cookie string) {
	if r.bili == nil || cookie == "" {
		return
	}
	r.bili.mu.Lock()
	r.bili.buvid = cookie
	r.bili.mu.Unlock()
}

// fetchBiliBuvid asks the finger/spi endpoint for an anonymous visitor id.
func fetchBiliBuvid(ctx context.Context, client *http.Client) string {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.bilibili.com/x/frontend/finger/spi", nil)
	if err != nil {
		return ""
	}
	req.Header.Set("Referer", "https://www.bilibili.com/")
	req.Header.Set("User-Agent", biliAgent)
	resp, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	var reply struct {
		Code int
		Data struct {
			B3 string `json:"b_3"`
			B4 string `json:"b_4"`
		}
	}
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&reply) != nil || reply.Code != 0 || reply.Data.B3 == "" {
		return ""
	}
	cookie := "buvid3=" + reply.Data.B3
	if reply.Data.B4 != "" {
		cookie += "; buvid4=" + reply.Data.B4
	}
	return cookie
}
