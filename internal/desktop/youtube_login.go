package desktop

import (
	"fmt"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"earloop/internal/source"
	"github.com/egoist/mygo"
)

const (
	youtubeSignInURL = "https://accounts.google.com/ServiceLogin?service=youtube&continue=" +
		"https%3A%2F%2Fwww.youtube.com%2F"
	// safariAgent names a real browser engine: Google turns away sign-ins
	// from pages that look like an embedded web view.
	safariAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 " +
		"(KHTML, like Gecko) Version/18.5 Safari/605.1.15"
	youtubeSession = "youtube"
)

// cookieJar is the part of a web session the YouTube sign-in reads.
type cookieJar interface {
	List(mygo.CookieFilter) ([]mygo.Cookie, error)
}

// youtubeLogin keeps a YouTube sign-in of the app's own, so that yt-dlp does
// not depend on reading a browser's cookie database. macOS keeps other apps
// out of Chrome's folder, and yt-dlp then reports "could not find chrome
// cookies database" even when the user is signed in there. The sign-in lives
// in the web view session; each yt-dlp job gets a short-lived copy as a
// cookie file.
type youtubeLogin struct {
	jar      cookieJar
	clear    func() error
	session  *mygo.Session
	window   *mygo.Window
	signedIn bool
}

// newYouTubeLogin uses the app's persistent "youtube" web session.
func newYouTubeLogin() *youtubeLogin {
	session := mygo.NewSession(youtubeSession)
	return &youtubeLogin{
		jar:     session.Cookies,
		clear:   func() error { return session.ClearData(mygo.SiteDataAll) },
		session: session,
	}
}

// cookies returns the YouTube and Google cookies of the session.
func (l *youtubeLogin) cookies() ([]mygo.Cookie, error) {
	var all []mygo.Cookie
	for _, domain := range []string{"youtube.com", "google.com"} {
		found, err := l.jar.List(mygo.CookieFilter{Domain: domain})
		if err != nil {
			return nil, err
		}
		all = append(all, found...)
	}
	return all, nil
}

// hasSignIn reports whether the cookies hold a signed-in YouTube account.
func hasSignIn(cookies []mygo.Cookie) bool {
	for _, c := range cookies {
		if c.Name == "LOGIN_INFO" && strings.HasSuffix(strings.TrimPrefix(c.Domain, "."), "youtube.com") {
			return true
		}
	}
	return false
}

func shouldFinishYouTubeSignIn(signedIn, previouslySignedIn bool, pageURL string) bool {
	if !signedIn {
		return false
	}
	if !previouslySignedIn {
		return true
	}
	u, err := url.Parse(pageURL)
	if err != nil || u.Scheme != "https" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "youtube.com" || strings.HasSuffix(host, ".youtube.com")
}

// netscapeJar writes cookies in the format yt-dlp reads with --cookies.
func netscapeJar(cookies []mygo.Cookie) string {
	var b strings.Builder
	b.WriteString("# Netscape HTTP Cookie File\n")
	clean := strings.NewReplacer("\t", "", "\n", "", "\r", "")
	for _, c := range cookies {
		if c.Domain == "" {
			continue
		}
		domain := c.Domain
		if !strings.HasPrefix(domain, ".") {
			domain = "." + domain
		}
		prefix := ""
		if c.HTTPOnly {
			prefix = "#HttpOnly_"
		}
		path := c.Path
		if path == "" {
			path = "/"
		}
		var expires int64
		if !c.Expires.IsZero() && c.Expires.Unix() > 0 {
			expires = c.Expires.Unix()
		}
		fmt.Fprintf(&b, "%s%s\tTRUE\t%s\t%s\t%d\t%s\t%s\n", prefix, domain, path,
			strings.ToUpper(fmt.Sprint(c.Secure)), expires, clean.Replace(c.Name), clean.Replace(c.Value))
	}
	return b.String()
}

// cookieFile writes the current sign-in to a private file for one yt-dlp job.
// It returns an empty path when nobody is signed in; call remove afterwards.
func (l *youtubeLogin) cookieFile() (path string, remove func(), err error) {
	remove = func() {}
	if l == nil || l.jar == nil {
		return "", remove, nil
	}
	cookies, err := l.cookies()
	if err != nil || !hasSignIn(cookies) {
		return "", remove, err
	}
	f, err := os.CreateTemp("", "mygo-youtube-*.txt") // created with mode 0600
	if err != nil {
		return "", remove, err
	}
	remove = func() { os.Remove(f.Name()) }
	if _, err = f.WriteString(netscapeJar(cookies)); err != nil {
		f.Close()
		remove()
		return "", func() {}, err
	}
	return f.Name(), remove, f.Close()
}

// youtubeCredentials is what yt-dlp may use for the current job.
func (a *app) youtubeCredentials(prefs preferences) (source.YouTubeLogin, func()) {
	file, remove, err := a.youtube.cookieFile()
	if err != nil || file == "" {
		return source.YouTubeLogin{Browser: prefs.Browser}, remove
	}
	return source.YouTubeLogin{CookieFile: file}, remove
}

// refreshYouTubeLogin reads the session again to learn whether the user is
// signed in.
func (a *app) refreshYouTubeLogin() {
	if a.youtube == nil || a.youtube.jar == nil {
		return
	}
	var signed bool
	a.background(func() {
		cookies, err := a.youtube.cookies()
		signed = err == nil && hasSignIn(cookies)
	}, func() { a.youtube.signedIn = signed })
}

// openYouTubeSignIn shows Google's sign-in page in a window of its own. Google
// can leave the page on an intermediate redirect after setting the YouTube
// cookie, so navigation, completed loads, and a short poll check for sign-in.
func (a *app) openYouTubeSignIn() {
	l := a.youtube
	if l == nil || l.session == nil {
		a.reportError("当前环境不支持应用内登录。")
		return
	}
	if l.window != nil {
		l.window.Focus()
		return
	}
	if !mygo.WebViewAvailable() {
		a.reportError("系统的网页组件不可用，无法打开登录窗口。")
		return
	}
	win := mygo.NewWindow(mygo.WindowOptions{
		Title: "登录 YouTube", Width: 480, Height: 680, URL: youtubeSignInURL, Parent: a.win,
		Page: mygo.PageOptions{Session: l.session, UserAgent: safariAgent},
	})
	l.window = win
	previouslySignedIn := l.signedIn
	var closed atomic.Bool
	var checking atomic.Bool
	done := make(chan struct{})
	win.OnClosed(func() {
		if closed.Swap(true) {
			return
		}
		close(done)
		a.post(func() {
			if l.window != win {
				return
			}
			l.window = nil
			a.refreshYouTubeLogin()
		})
	})
	checkSignIn := func() {
		if closed.Load() || !checking.CompareAndSwap(false, true) {
			return
		}
		// Reading cookies waits on the web view, so keep it off its callbacks.
		var signedIn bool
		a.background(func() {
			cookies, err := l.cookies()
			signedIn = err == nil && hasSignIn(cookies)
		}, func() {
			checking.Store(false)
			if closed.Load() || l.window != win ||
				!shouldFinishYouTubeSignIn(signedIn, previouslySignedIn, win.Page().URL()) {
				return
			}
			l.signedIn = true
			a.notice = "已登录 YouTube，之后的下载会使用这个登录状态。"
			win.Close()
		})
	}
	win.Page().OnDidNavigate(func(string) { checkSignIn() })
	win.Page().OnDidFinishLoad(checkSignIn)
	win.Page().OnPageTitleUpdated(func(*mygo.TitleEvent) { checkSignIn() })
	go func() {
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				a.post(checkSignIn)
			}
		}
	}()
}

// signOutYouTube forgets the app's YouTube sign-in.
func (a *app) signOutYouTube() {
	if a.youtube == nil || a.youtube.clear == nil {
		return
	}
	if err := a.youtube.clear(); err != nil {
		a.reportError("退出登录失败：" + err.Error())
		return
	}
	a.youtube.signedIn = false
	a.notice = "已退出 YouTube 登录。"
}
