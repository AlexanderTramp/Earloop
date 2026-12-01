package source

import "testing"

func TestMissingCookieStoreIsRecognised(t *testing.T) {
	if !missingCookieStore(`ERROR: could not find chrome cookies database in "/Users/x/Library/Application Support/Google/Chrome"`) {
		t.Fatal("the failure from the screenshot must be recognised")
	}
	if missingCookieStore("ERROR: Sign in to confirm you're not a bot") {
		t.Fatal("other failures must not trigger a retry without cookies")
	}
}
