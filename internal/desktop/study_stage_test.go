package desktop

import (
	"math"
	"testing"
	"time"

	"earloop/internal/library"
	"earloop/internal/study"
)

// The picture of the playback page has one size and one shape in every mode,
// whatever the height of the window: listening, shadowing and dictation switch
// without the picture jumping or shrinking to a box of another ratio (which
// also loses its rounded corners to bands around the picture).
func TestStagePictureIsTheSameInEveryMode(t *testing.T) {
	shadowSupported = true
	for _, size := range [][2]int{{1340, 900}, {1120, 760}, {1120, 680}, {1340, 700}, {1568, 859}} {
		var watch, got [4]float32
		for i, mode := range []study.Mode{study.Watch, study.Shadow, study.Dictation} {
			a := docsApp(t)
			a.media = mediaUsable
			ep := a.item().Episode
			a.imported = map[string]library.RecentItem{ep.ID: {ShowID: nceShowID, Item: library.ShowItem{GUID: "nce:NCE1:001&002.Excuse Me"}}}
			a.item().Session.Mode = mode
			a.showStudy()
			tt := newTester(a, size[0], size[1])
			for range 200 {
				tt.Frame()
				if bmp, _ := a.illustrationOf(a.item().Episode); bmp != nil {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			tt.Advance(time.Second)
			tt.Frame()
			b, ok := tt.Find("点击播放")
			if !ok {
				t.Fatalf("%v %v: no picture on the page", size, mode)
			}
			got = [4]float32{b.X, b.Y, b.W, b.H}
			if ratio := b.W / b.H; math.Abs(float64(ratio-sceneRatio)) > .02 {
				t.Errorf("%v %v: picture %v is not in the ratio of its scene", size, mode, got)
			}
			if i == 0 {
				watch = got
				continue
			}
			for k := range got {
				if math.Abs(float64(got[k]-watch[k])) > 1 {
					t.Errorf("%v %v: picture %v differs from the listening page's %v", size, mode, got, watch)
					break
				}
			}
		}
	}
}
