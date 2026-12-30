package desktop

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

// fakeJar answers like a web session holding the given cookies.
type fakeJar []mygo.Cookie

func (j fakeJar) List(f mygo.CookieFilter) ([]mygo.Cookie, error) {
	var out []mygo.Cookie
	for _, c := range j {
		if d := strings.TrimPrefix(c.Domain, "."); d == f.Domain || strings.HasSuffix(d, "."+f.Domain) {
			out = append(out, c)
		}
	}
	return out, nil
}

type changingJar struct{ cookies fakeJar }

func (j *changingJar) List(filter mygo.CookieFilter) ([]mygo.Cookie, error) {
	return j.cookies.List(filter)
}

var signedInJar = fakeJar{
	{Name: "LOGIN_INFO", Value: "abc", Domain: ".youtube.com", Path: "/", Secure: true, HTTPOnly: true, Expires: time.Unix(2000000000, 0)},
	{Name: "PREF", Value: "f6=4", Domain: "www.youtube.com"},
	{Name: "other", Value: "x", Domain: ".example.com"},
}

func TestNetscapeJarMatchesWhatYtDlpReads(t *testing.T) {
	cookies, _ := (&youtubeLogin{jar: signedInJar}).cookies()
	if len(cookies) != 2 || !hasSignIn(cookies) || hasSignIn(cookies[1:]) {
		t.Fatalf("only YouTube and Google cookies count: %+v", cookies)
	}
	jar := netscapeJar(cookies)
	for _, want := range []string{
		"# Netscape HTTP Cookie File\n",
		"#HttpOnly_.youtube.com\tTRUE\t/\tTRUE\t2000000000\tLOGIN_INFO\tabc\n",
		".www.youtube.com\tTRUE\t/\tFALSE\t0\tPREF\tf6=4\n",
	} {
		if !strings.Contains(jar, want) {
			t.Fatalf("missing %q in\n%s", want, jar)
		}
	}
}

func TestCookieFileIsPrivateAndRemovedAfterTheJob(t *testing.T) {
	a := newImportTestApp(t, podcastServer(t))
	a.youtube = &youtubeLogin{jar: signedInJar}
	a.jobPrefs.Browser = "chrome"
	login, remove := a.youtubeCredentials(a.jobPrefs)
	if login.CookieFile == "" || login.Browser != "" {
		t.Fatalf("the app's own sign-in wins over a browser: %+v", login)
	}
	info, err := os.Stat(login.CookieFile)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("cookie file: %v %v", info, err)
	}
	remove()
	if _, err := os.Stat(login.CookieFile); !os.IsNotExist(err) {
		t.Fatal("the cookie file must be deleted when the job ends")
	}
}

func TestWithoutAnAppSignInTheChosenBrowserIsUsed(t *testing.T) {
	a := newImportTestApp(t, podcastServer(t))
	a.youtube = &youtubeLogin{jar: fakeJar{{Name: "PREF", Domain: ".youtube.com"}}}
	a.jobPrefs.Browser = "chrome"
	login, remove := a.youtubeCredentials(a.jobPrefs)
	defer remove()
	if login.CookieFile != "" || login.Browser != "chrome" {
		t.Fatalf("login = %+v", login)
	}
}

func TestSignInStatusIsRefreshedFromTheSession(t *testing.T) {
	a := newImportTestApp(t, podcastServer(t))
	a.youtube = &youtubeLogin{jar: signedInJar}
	a.refreshYouTubeLogin()
	if !a.youtube.signedIn {
		t.Fatal("a session holding LOGIN_INFO is signed in")
	}
}

func TestYouTubeSignInCompletesAtTheRightPage(t *testing.T) {
	for _, tc := range []struct {
		name, page                                  string
		signedIn, previouslySignedIn, renewed, want bool
	}{
		{"first login on a redirect", "https://accounts.google.com/redirect", true, false, false, true},
		{"returning user still on Google", "https://accounts.google.com/ServiceLogin", true, true, false, false},
		{"returning user at YouTube", "https://www.youtube.com/", true, true, false, true},
		{"returning user who signed in again, left on Google", "https://accounts.google.com/signin/continue", true, true, true, true},
		{"lookalike host", "https://youtube.com.attacker.test/", true, true, false, false},
		{"not signed in", "https://www.youtube.com/", false, false, false, false},
		{"not signed in, session changed", "https://www.youtube.com/", false, true, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := shouldFinishYouTubeSignIn(tc.signedIn, tc.previouslySignedIn, tc.renewed, tc.page); got != tc.want {
				t.Fatalf("finish = %t, want %t", got, tc.want)
			}
		})
	}
}

// Signing in again replaces the session cookies; refreshing the page does not.
func TestSignInMarkChangesOnlyWhenTheAccountSessionIsReplaced(t *testing.T) {
	session := func(login, sid string) []mygo.Cookie {
		return []mygo.Cookie{
			{Name: "LOGIN_INFO", Value: login, Domain: ".youtube.com"},
			{Name: "SID", Value: sid, Domain: ".youtube.com"},
			{Name: "PREF", Value: "x", Domain: ".youtube.com"},
			{Name: "SID", Value: "google", Domain: ".google.com"},
		}
	}
	first := signInMark(session("a", "1"))
	if first == "" || first != signInMark(session("a", "1")) {
		t.Fatalf("an unchanged session keeps its mark: %q", first)
	}
	if first == signInMark(session("b", "1")) || first == signInMark(session("a", "2")) {
		t.Fatal("a new session must have another mark")
	}
	if signInMark(nil) != "" {
		t.Fatal("nobody signed in has no mark")
	}
}

func TestYouTubeSignInStatusRefreshesWhileSettingsDisappearAndReturn(t *testing.T) {
	a := newImportTestApp(t, podcastServer(t))
	jar := &changingJar{}
	a.youtube = &youtubeLogin{jar: jar}
	a.page, a.settingsTab = pageSettings, settingsSources
	tt := newTester(a, 1340, 900)
	if !tt.HasText("尚未登录") {
		t.Fatal("settings must show the unsigned state")
	}
	jar.cookies = signedInJar
	a.refreshYouTubeLogin()
	tt.Frame()
	if !tt.HasText("已登录") || tt.HasText("尚未登录") {
		t.Fatal("settings did not show the refreshed sign-in state")
	}
	if err := tt.Click("首页"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("设置"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("订阅与平台"); err != nil {
		t.Fatal(err)
	}
	tt.SetSize(1120, 760)
	if !tt.HasText("已登录") {
		t.Fatal("sign-in state was lost when settings returned")
	}
	jar.cookies = nil
	a.refreshYouTubeLogin()
	tt.Frame()
	if !tt.HasText("尚未登录") || tt.HasText("已登录") {
		t.Fatal("settings did not show the refreshed signed-out state")
	}
}
