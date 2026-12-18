package desktop

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"earloop/internal/source"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type douyinLogin struct {
	session    *mygo.Session
	jar        cookieJar
	window     *mygo.Window
	signedIn   bool
	done       chan struct{}
	checking   bool
	generation int
	mu         sync.Mutex
	lifetime   context.Context
	stop       context.CancelFunc
}

func newDouyinLogin() *douyinLogin {
	s := mygo.NewSession("douyin")
	l := &douyinLogin{session: s, jar: s.Cookies}
	l.reset()
	return l
}

func (l *douyinLogin) reset() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.stop != nil {
		l.stop()
	}
	l.lifetime, l.stop = context.WithCancel(context.Background())
	l.generation++
	l.signedIn = false
}

func (l *douyinLogin) job(parent context.Context) (context.Context, func()) {
	l.mu.Lock()
	defer l.mu.Unlock()
	ctx, cancel := context.WithCancel(parent)
	detach := context.AfterFunc(l.lifetime, cancel)
	return ctx, func() { detach(); cancel() }
}

func (l *douyinLogin) listCookies() ([]mygo.Cookie, bool, error) {
	if l == nil || l.jar == nil {
		return nil, false, source.ErrDouyinLogin
	}
	cookies, err := l.jar.List(mygo.CookieFilter{Domain: "douyin.com"})
	if err != nil {
		return nil, false, errors.New("无法读取抖音登录状态")
	}
	valid := make([]mygo.Cookie, 0, len(cookies))
	signed := false
	now := time.Now()
	for _, c := range cookies {
		domain := strings.TrimPrefix(strings.ToLower(c.Domain), ".")
		if domain != "douyin.com" && !strings.HasSuffix(domain, ".douyin.com") {
			continue
		}
		if !c.Expires.IsZero() && now.After(c.Expires) {
			continue
		}
		if c.Name == "" || c.Value == "" {
			continue
		}
		valid = append(valid, c)
		switch c.Name {
		case "sessionid", "sessionid_ss", "sid_tt", "uid_tt":
			signed = true
		}
	}
	return valid, signed, nil
}

// cookieHeader returns the signed-in Douyin cookies for metadata requests.
func (l *douyinLogin) cookieHeader() string {
	cookies, _, err := l.listCookies()
	if err != nil || len(cookies) == 0 {
		return ""
	}
	parts := make([]string, 0, len(cookies))
	for _, c := range cookies {
		parts = append(parts, c.Name+"="+c.Value)
	}
	return strings.Join(parts, "; ")
}

func (l *douyinLogin) verify() ([]mygo.Cookie, error) {
	cookies, signed, err := l.listCookies()
	if err != nil {
		return nil, err
	}
	if !signed {
		return nil, source.ErrDouyinLogin
	}
	return cookies, nil
}

func (a *app) checkDouyinLogin() {
	l := a.douyin
	if l == nil || l.checking {
		return
	}
	gen := l.generation
	l.checking = true
	var err error
	a.background(func() { _, err = l.verify() }, func() {
		l.checking = false
		if gen != l.generation {
			return
		}
		if err == nil {
			l.signedIn = true
			if l.window != nil {
				l.window.Close()
			}
		} else if errors.Is(err, source.ErrDouyinLogin) {
			l.signedIn = false
		}
	})
}

func (a *app) openDouyinLogin() {
	l := a.douyin
	if l == nil || l.session == nil || !mygo.WebViewAvailable() {
		a.reportError("当前环境不支持抖音登录。")
		return
	}
	if l.window != nil {
		l.window.Focus()
		return
	}
	w := mygo.NewWindow(mygo.WindowOptions{
		Title:  "登录抖音",
		Width:  960,
		Height: 700,
		Parent: a.win,
		URL:    "https://www.douyin.com/",
		Page:   mygo.PageOptions{Session: l.session},
	})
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
	w.Page().OnDidFinishLoad(a.checkDouyinLogin)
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
						a.checkDouyinLogin()
					}
				})
			}
		}
	}()
}

func (a *app) signOutDouyin() {
	l := a.douyin
	if l == nil {
		return
	}
	l.reset()
	if l.window != nil {
		l.window.Close()
	}
	if l.session != nil {
		if err := l.session.ClearData(mygo.SiteDataAll); err != nil {
			a.reportError("退出抖音失败：" + err.Error())
			return
		}
	}
	a.notice = "已退出抖音登录。"
}

func (a *app) douyinCredentials(ctx context.Context, report func(string)) (source.YouTubeLogin, func(), error) {
	l := a.douyin
	if l == nil {
		return source.YouTubeLogin{}, func() {}, source.ErrDouyinLogin
	}
	cookies, err := l.verify()
	if errors.Is(err, source.ErrDouyinLogin) && a.win != nil {
		if report != nil {
			report("等待扫码登录抖音…")
		}
		ready := make(chan chan struct{}, 1)
		a.post(func() {
			if ctx.Err() != nil {
				return
			}
			l.signedIn = false
			a.openDouyinLogin()
			ready <- l.done
		})
		select {
		case <-ctx.Done():
			return source.YouTubeLogin{}, func() {}, ctx.Err()
		case done := <-ready:
			if done == nil {
				return source.YouTubeLogin{}, func() {}, source.ErrDouyinLogin
			}
			select {
			case <-ctx.Done():
				return source.YouTubeLogin{}, func() {}, ctx.Err()
			case <-done:
			}
		}
		cookies, err = l.verify()
	}
	if ctx.Err() != nil {
		return source.YouTubeLogin{}, func() {}, ctx.Err()
	}
	if err != nil {
		return source.YouTubeLogin{}, func() {}, err
	}
	file, remove, err := privateCookieFile("douyin", cookies)
	if err != nil {
		remove()
		return source.YouTubeLogin{}, func() {}, err
	}
	return source.YouTubeLogin{CookieFile: file}, remove, nil
}

func (a *app) douyinSettings(c *ui.Context) {
	settingsSection(c, "抖音登录状态", func() {
		signedIn := a.douyin != nil && a.douyin.signedIn
		status := "未登录"
		if signedIn {
			status = "已登录"
		}
		settingRow(c, status, "", func() {
			if signedIn {
				if button(c, "douyin-sign-out", "退出登录", "", secondaryButton).Clicked() {
					a.signOutDouyin()
				}
			} else if button(c, "douyin-sign-in", "在应用内登录抖音", "", primaryButton).Clicked() {
				a.openDouyinLogin()
			}
		})
	})
}
