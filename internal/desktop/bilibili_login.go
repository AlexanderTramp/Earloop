package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"earloop/internal/source"
	"github.com/egoist/mygo"
)

var errBiliLogin = errors.New("请先登录哔哩哔哩")

type biliLogin struct {
	session *mygo.Session
	jar     cookieJar
	client  *http.Client
	// Only the UI thread owns the window and its waiting imports.
	window     *mygo.Window
	account    string
	done       chan struct{}
	checking   bool
	generation int
	mu         sync.Mutex
	lifetime   context.Context
	stop       context.CancelFunc
}

func newBiliLogin() *biliLogin {
	s := mygo.NewSession("bilibili")
	l := &biliLogin{session: s, jar: s.Cookies, client: &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	l.reset()
	return l
}

// Invalidate all workers holding a copy of the previous login.
func (l *biliLogin) reset() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.stop != nil {
		l.stop()
	}
	l.lifetime, l.stop = context.WithCancel(context.Background())
	l.generation++
	l.account = ""
}

// cookieHeader returns the signed-in Bilibili cookies for metadata requests
// without checking the account again over the network.
func (l *biliLogin) cookieHeader() string {
	if l == nil || l.jar == nil {
		return ""
	}
	cookies, err := l.jar.List(mygo.CookieFilter{Domain: "bilibili.com"})
	if err != nil {
		return ""
	}
	var parts []string
	for _, c := range cookies {
		domain := strings.TrimPrefix(c.Domain, ".")
		if domain != "bilibili.com" && domain != "api.bilibili.com" && domain != "www.bilibili.com" {
			continue
		}
		if !c.Expires.IsZero() && time.Now().After(c.Expires) {
			continue
		}
		if c.Name == "" || c.Value == "" {
			continue
		}
		parts = append(parts, c.Name+"="+c.Value)
	}
	return strings.Join(parts, "; ")
}

func (l *biliLogin) job(parent context.Context) (context.Context, func()) {
	l.mu.Lock()
	defer l.mu.Unlock()
	ctx, cancel := context.WithCancel(parent)
	detach := context.AfterFunc(l.lifetime, cancel)
	return ctx, func() { detach(); cancel() }
}

// Verify the same session that will be handed to yt-dlp. A local cookie
// alone does not establish that the server still accepts the account.
func (l *biliLogin) verify(ctx context.Context) ([]mygo.Cookie, string, error) {
	cookies, err := l.jar.List(mygo.CookieFilter{Domain: "bilibili.com"})
	if err != nil {
		return nil, "", errors.New("无法读取哔哩哔哩登录状态")
	}
	req, err := http.NewRequestWithContext(ctx, "GET", "https://api.bilibili.com/x/web-interface/nav", nil)
	if err != nil {
		return nil, "", err
	}
	valid := cookies[:0]
	signed := false
	for _, c := range cookies {
		domain := strings.TrimPrefix(c.Domain, ".")
		if domain != "bilibili.com" && domain != "api.bilibili.com" && domain != "www.bilibili.com" {
			continue
		}
		if !c.Expires.IsZero() && time.Now().After(c.Expires) {
			continue
		}
		valid = append(valid, c)
		if domain == "www.bilibili.com" {
			continue
		}
		req.AddCookie(&http.Cookie{Name: c.Name, Value: c.Value})
		if c.Name == "SESSDATA" && c.Value != "" {
			signed = true
		}
	}
	if !signed {
		return nil, "", errBiliLogin
	}
	req.Header.Set("Referer", "https://www.bilibili.com/")
	req.Header.Set("User-Agent", safariAgent)
	resp, err := l.client.Do(req)
	if err != nil {
		return nil, "", errors.New("无法连接哔哩哔哩验证登录状态")
	}
	defer resp.Body.Close()
	var result struct {
		Code int
		Data struct {
			IsLogin bool
			Uname   string
			Mid     int64
		}
	}
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result) != nil || result.Code != 0 && result.Code != -101 {
		return nil, "", errors.New("无法验证哔哩哔哩登录状态，请稍后重试")
	}
	if !result.Data.IsLogin || result.Code != 0 || result.Data.Mid <= 0 {
		return nil, "", errBiliLogin
	}
	return valid, fmt.Sprintf("%s · UID %d", result.Data.Uname, result.Data.Mid), nil
}

func (a *app) checkBiliLogin() {
	l := a.bili
	if l == nil || l.checking {
		return
	}
	gen := l.generation
	l.checking = true
	var account string
	var err error
	a.background(func() { _, account, err = l.verify(context.Background()) }, func() {
		l.checking = false
		if gen != l.generation {
			return
		}
		if err == nil {
			l.account = account
			if l.window != nil {
				l.window.Close()
			}
		} else if errors.Is(err, errBiliLogin) {
			l.account = ""
		}
	})
}

func (a *app) openBiliLogin() {
	l := a.bili
	if l == nil || l.session == nil || !mygo.WebViewAvailable() {
		a.reportError("当前环境不支持哔哩哔哩登录。")
		return
	}
	if l.window != nil {
		l.window.Focus()
		return
	}
	w := mygo.NewWindow(mygo.WindowOptions{Title: "登录哔哩哔哩", Width: 920, Height: 680, Parent: a.win, URL: "https://passport.bilibili.com/login", Page: mygo.PageOptions{Session: l.session}})
	done := make(chan struct{})
	l.window, l.done = w, done
	w.OnClosed(func() {
		a.post(func() {
			if l.window == w {
				l.window = nil
				l.done = nil
				close(done)
			}
		})
	})
	w.Page().OnDidFinishLoad(a.checkBiliLogin)
	go func() {
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				a.post(func() {
					if l.window == w {
						a.checkBiliLogin()
					}
				})
			}
		}
	}()
}

func (a *app) signOutBili() {
	l := a.bili
	l.reset()
	if l.window != nil {
		l.window.Close()
	}
	if l.session != nil {
		if err := l.session.ClearData(mygo.SiteDataAll); err != nil {
			a.reportError("退出哔哩哔哩失败：" + err.Error())
			return
		}
	}
	a.notice = "已退出哔哩哔哩登录。"
}

func (a *app) biliCredentials(ctx context.Context, report func(string)) (source.YouTubeLogin, func(), error) {
	l := a.bili
	cookies, _, err := l.verify(ctx)
	if errors.Is(err, errBiliLogin) && a.win != nil {
		report("等待登录哔哩哔哩…")
		ready := make(chan chan struct{}, 1)
		a.post(func() {
			if ctx.Err() != nil {
				return
			}
			l.account = ""
			a.openBiliLogin()
			ready <- l.done
		})
		select {
		case <-ctx.Done():
			return source.YouTubeLogin{}, nil, ctx.Err()
		case done := <-ready:
			if done == nil {
				return source.YouTubeLogin{}, nil, errBiliLogin
			}
			select {
			case <-ctx.Done():
				return source.YouTubeLogin{}, nil, ctx.Err()
			case <-done:
			}
		}
		cookies, _, err = l.verify(ctx)
	}
	if ctx.Err() != nil {
		return source.YouTubeLogin{}, nil, ctx.Err()
	}
	if err != nil {
		return source.YouTubeLogin{}, nil, err
	}
	file, remove, err := privateCookieFile("bilibili", cookies)
	if err != nil {
		remove()
		return source.YouTubeLogin{}, nil, err
	}
	return source.YouTubeLogin{CookieFile: file}, remove, nil
}
