package desktop

import (
	"errors"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"earloop/internal/library"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

func TestHomeActionCoverAndFallbackKeepPracticeAvailable(t *testing.T) {
	for _, scene := range []string{"episode", "show", "missing", "failed"} {
		for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
			t.Run(fmt.Sprintf("%s-%dx%d", scene, size[0], size[1]), func(t *testing.T) {
				a := homeActionApp(t)
				item := &a.items[0]
				item.Episode.Title = "Talk About Your Memories in English | Comprehensible Input and Conversations from Everyday Life"
				item.Session = study.Session{Mode: study.Watch, Rate: 1, SegmentID: "3", Position: 11.25}
				const cover = "https://example.com/practice-cover.png"
				a.imported = map[string]library.RecentItem{}
				if scene == "episode" || scene == "failed" {
					a.imported[item.Episode.ID] = library.RecentItem{Item: library.ShowItem{Thumb: cover}}
				} else if scene == "show" {
					a.shows = []library.Show{{ID: "cover-show", Title: "Cover show", Cover: cover}}
					a.imported[item.Episode.ID] = library.RecentItem{ShowID: "cover-show"}
				}
				fetched := 0
				a.thumbs.fetch = func(url string) ([]byte, error) {
					if url != cover {
						t.Fatalf("unexpected image request: %s", url)
					}
					fetched++
					if scene == "failed" {
						return nil, errors.New("cover unavailable")
					}
					return solidPNG(t, 60), nil
				}
				tt := ui.NewTester(a.view, size[0], size[1])
				tt.Frame()
				picture, ok := tt.Find("练习素材封面")
				if !ok || picture.W <= 0 || picture.H <= 0 {
					t.Fatal("practice card has no cover/placeholder")
				}
				start := homeAction(t, tt, startLabel(a))
				choose := homeAction(t, tt, "换一份素材")
				title, titleOK := tt.Find(item.Episode.Title)
				if !titleOK || choose.Bounds.X+choose.Bounds.W > float32(size[0]) || start.Bounds.Y+start.Bounds.H > float32(size[1]) {
					t.Fatalf("cover disrupts content/actions: picture=%+v title=%+v start=%+v choose=%+v", picture, title, start.Bounds, choose.Bounds)
				}
				if !vibrantOn {
					feed, feedOK := tt.Find("订阅更新")
					if !feedOK || title.X <= picture.X+picture.W || start.Bounds.X <= picture.X+picture.W || start.Bounds.Y+start.Bounds.H > feed.Y || picture.Y+picture.H >= feed.Y {
						t.Fatalf("cover disrupts content/actions: picture=%+v title=%+v start=%+v choose=%+v", picture, title, start.Bounds, choose.Bounds)
					}
				} else if picture.X <= title.X || title.X+title.W > picture.X+4 {
					t.Fatalf("vibrant hero cover should sit cleanly to the right of the title: picture=%+v title=%+v", picture, title)
				}
				assertNear(t, "practice buttons align", start.Bounds.Y, choose.Bounds.Y)
				pixel := tt.Image().RGBAAt(int(picture.X+picture.W/4), int(picture.Y+picture.H/4))
				if scene == "episode" || scene == "show" {
					if pixel.R > 160 || fetched != 1 {
						t.Fatalf("cover was fetched but not displayed: pixel=%v fetched=%d", pixel, fetched)
					}
				} else if vibrantOn {
					p := tt.Image().RGBAAt(int(picture.X+picture.W*.8), int(picture.Y+picture.H*.55))
					if int(p.B)-int(p.R) < 70 {
						t.Fatalf("missing gradient planet: %v", p)
					}
				} else if pixel.R < 200 {
					t.Fatal("missing/failed cover did not retain neutral placeholder")
				}
				tt.Frame()
				if fetched > 1 || a.err != "" {
					t.Fatal("failed cover retried every frame or raised disruptive error")
				}
				if dir := os.Getenv("EARLOOP_HOME_ACTION_SCREENSHOT_DIR"); dir != "" {
					if err := os.MkdirAll(dir, 0755); err != nil {
						t.Fatal(err)
					}
					f, err := os.Create(filepath.Join(dir, fmt.Sprintf("home-cover-%s-%dx%d.png", scene, size[0], size[1])))
					if err != nil {
						t.Fatal(err)
					}
					err = png.Encode(f, tt.Image())
					closeErr := f.Close()
					if err != nil || closeErr != nil {
						t.Fatalf("save cover screenshot: %v %v", err, closeErr)
					}
				}
				id := item.Episode.ID
				if err := tt.Click(startLabel(a)); err != nil || a.page != pageStudy || a.item().Episode.ID != id {
					t.Fatalf("cover state blocked practice: %v", err)
				}
			})
		}
	}
}
