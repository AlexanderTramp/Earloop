package source

import (
	"errors"
	"testing"
)

// A throttled YouTube session reports itself as missing formats or a refused
// download long before it says so.
func TestThrottledYouTubeSessionsAreReportedAsRateLimited(t *testing.T) {
	for _, out := range []string{
		"ERROR: [youtube] YgFpHp9D07Q: Requested format is not available. Use --list-formats for a list of available formats",
		"ERROR: unable to download video data: HTTP Error 403: Forbidden",
	} {
		if err := ytDlpError(out, true); !errors.Is(err, ErrYouTubeRateLimited) {
			t.Fatalf("%q: %v", out, err)
		}
		if err := ytDlpError(out, false); errors.Is(err, ErrYouTubeRateLimited) {
			t.Fatalf("another site is not rate-limited by YouTube: %q", out)
		}
	}
}
