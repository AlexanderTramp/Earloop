package source

import "testing"

func TestMissingCookieStoreIsRecognised(t *testing.T) {
	line := `ERROR: could not find chrome cookies database in "/Users/x/Library/Application Support/Google/Chrome"`
	if !missingCookieStore(line, "chrome") {
		t.Fatal("the failure from the screenshot must be recognised")
	}
	if missingCookieStore(line, "firefox") {
		t.Fatal("a chrome line is not a firefox miss")
	}
	if !missingCookieStore("ERROR: could not find safari cookies database", "safari") {
		t.Fatal("safari's error has no path and must still be recognised")
	}
	if missingCookieStore("note: could not find chrome cookies database in \"/secret\"", "chrome") {
		t.Fatal("a mention that is not yt-dlp's error line must not count")
	}
	if missingCookieStore("ERROR: Sign in to confirm you're not a bot", "chrome") {
		t.Fatal("other failures must not trigger a retry without cookies")
	}
}
