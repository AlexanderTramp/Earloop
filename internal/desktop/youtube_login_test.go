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
