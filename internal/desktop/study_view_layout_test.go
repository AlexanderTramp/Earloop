package desktop

import (
	"fmt"
	"math"
	"testing"
	"time"

	"earloop/internal/library"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// Every task of the playback page lays itself out the same way: its lines and
// buttons are centred on the card, and a short task sits in the middle of the
// area under the controls.
func TestStudyTasksAreCentredInTheirArea(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := studyApp(t)
			a.setMode(study.Dictation)
			tt := ui.NewTester(a.view, size[0], size[1])
			tt.Frame()
			prompt, ok := tt.Find("听原声，写下你听到的句子。")
			editor, editorOK := tt.Find("第 1 个词")
			left, right := editor.X, editor.X+editor.W
			for i := 2; ; i++ {
				box, found := tt.Find(fmt.Sprintf("第 %d 个词", i))
				if !found {
					break
				}
				left, right = min(left, box.X), max(right, box.X+box.W)
			}
			editor.X, editor.W = left, right-left
			check, checkOK := tt.Find("检查答案")
			if !ok || !editorOK || !checkOK {
				t.Fatalf("missing dictation parts: %v %v %v", ok, editorOK, checkOK)
			}
			// Dictation prompt and underline slots live in the right workbench and share the left edge.
			if editor.X < prompt.X || editor.X-prompt.X > 16 || right > prompt.X+prompt.W {
				t.Fatalf("the instruction and editor must fit the padded workbench: %+v %+v", prompt, editor)
			}
			a.setMode(study.Watch)
			a.listening.Blind = blindHidden
			tt.Frame()
			// The switch between tasks fades and lifts; wait for it to settle.
			tt.Advance(time.Second)
			tt.Frame()
			hidden, hiddenOK := tt.Find("字幕已隐藏")
			speed, speedOK := tt.Find("1×")
			if !hiddenOK || !speedOK || hidden.Y+hidden.H/2 < speed.Y+speed.H {
				t.Fatalf("a short task must sit below the controls: %+v %+v", hidden, speed)
			}
			a.setMode(study.Dictation)
			tt.Frame()
			actions, _ := tt.Find("加入复习")
			if actions.W == 0 || check.Y+check.H > float32(size[1]) {
				t.Fatalf("the action row must be visible inside the workbench: check=%+v review=%+v", check, actions)
			}
		})
	}
}

// The sentence list's right edge is the right edge of the button above it that
// folds it away, at the end of the bar.
func TestStudySideListMatchesThePageBarWidth(t *testing.T) {
	// The smallest window keeps the task's width instead.
	for _, size := range [][2]int{{1340, 900}, {1280, 800}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := docsApp(t)
			a.media = mediaUsable
			a.showStudy()
			tt := ui.NewTester(a.view, size[0], size[1])
			tt.SetTitleBar(macBar)
			tt.Frame()
			more, ok := tt.AccessByRole(ui.RoleMenuButton, "更多")
			if !ok {
				t.Fatal("the top-right more button is missing")
			}
			subMenu, menuOK := tt.AccessByRole(ui.RoleMenuButton, "更多字幕操作")
			if !menuOK {
				t.Fatal("the subtitle menu is missing")
			}
			assertNear(t, "right edges", subMenu.Bounds.X+subMenu.Bounds.W, more.Bounds.X+more.Bounds.W)
		})
	}
}

// The page bar carries no 普通 / 专注 switch: the study page is the only
// practice page.
func TestStudyBarHasNoFocusSwitch(t *testing.T) {
	a := studyApp(t)
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	for _, label := range []string{"普通", "专注"} {
		if _, ok := tt.Find(label); ok {
			t.Fatalf("the page bar must not offer %q", label)
		}
	}
}

// The controls under the seek bar keep to one line in the practice modes
// that have fewer buttons, in both window sizes; the watching mode has the
// most and only has to do so in the wide one.
func TestStudyControlsStayOnOneLine(t *testing.T) {
	cases := []struct {
		mode study.Mode
		size [2]int
	}{
		{study.Watch, [2]int{1340, 900}},
		{study.Shadow, [2]int{1340, 900}}, {study.Shadow, [2]int{1120, 760}},
		{study.Dictation, [2]int{1340, 900}}, {study.Dictation, [2]int{1120, 760}},
	}
	for _, tc := range cases {
		a := studyApp(t)
		a.setMode(tc.mode)
		tt := ui.NewTester(a.view, tc.size[0], tc.size[1])
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		loop, ok := tt.AccessByRole(ui.RoleButton, "循环本句")
		rightLabel := "双语"
		if tc.mode == study.Dictation {
			rightLabel = "1×"
		}
		rightMenu, found := tt.AccessByRole(ui.RoleMenuButton, rightLabel)
		if !ok || !found || math.Abs(float64(centreY(loop.Bounds)-centreY(rightMenu.Bounds))) > 1 {
			t.Fatalf("%s at %v: the controls wrap: %+v %+v", tc.mode, tc.size, loop.Bounds, rightMenu.Bounds)
		}
	}
}

// The study modes are three tabs in the study page's top band, always in view
// whether the list is open or folded; the method menu stays in the control row
// under the picture.
func TestStudyModesAreTabsInTheTopBandAndTheMethodMenuStaysInTheControls(t *testing.T) {
	for _, folded := range []bool{false, true} {
		for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
			a := docsApp(t)
			a.media = mediaUsable
			a.showStudy()
			if folded {
				a.prefs.Workbench = workbenchFolded
			} else {
				a.prefs.Workbench = workbenchOpen
			}
			a.hideSidebar = folded
			tt := ui.NewTester(a.view, size[0], size[1])
			tt.SetTitleBar(macBar)
			tt.Frame()
			tt.Advance(time.Second)
			var last float32
			for _, name := range []string{"观看聆听", "口语跟读", "听写练习"} {
				tab, ok := tt.Find(name)
				if !ok {
					t.Fatalf("%v folded %v: the %s tab is missing", size, folded, name)
				}
				if tab.Y < 14 || bottom(tab) > 76 || tab.X < last || tab.X+tab.W > float32(size[0]) {
					t.Fatalf("%v folded %v: %s tab %+v is not in the top band, in order and in the window", size, folded, name, tab)
				}
				last = tab.X + tab.W
			}
			loop, loopOK := tt.Find("循环本句")
			method, ok := tt.AccessByRole(ui.RoleMenuButton, "聆听方式：带字幕听")
			if !ok || !loopOK || loop.Y < 76 || math.Abs(float64(centreY(method.Bounds)-centreY(loop))) > 2 {
				t.Fatalf("%v folded %v: the method menu %+v must align with the loop button", size, folded, method.Bounds)
			}
			if _, ok := tt.AccessByRole(ui.RoleMenuButton, "学习方式"); ok {
				t.Fatalf("%v folded %v: the study mode must not also be a menu", size, folded)
			}
			saveScreenshot(t, tt, fmt.Sprintf("study-mode-tabs-folded-%v", folded), size)
		}
	}
}

// While the list is folded the controls under the picture are no wider than
// the picture, and stay on their lines.
func TestStudyControlsFollowThePictureWidthWhileTheListIsFolded(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a := docsApp(t)
		a.media = mediaUsable
		ep := a.item().Episode
		a.imported = map[string]library.RecentItem{ep.ID: {ShowID: nceShowID, Item: library.ShowItem{GUID: "nce:NCE1:001&002.Excuse Me"}}}
		a.showStudy()
		a.prefs.Workbench = workbenchFolded
		a.hideSidebar = true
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
		play, playOK := tt.AccessByRole(ui.RoleButton, "播放")
		last, lastOK := tt.AccessByRole(ui.RoleMenuButton, "双语")
		if !playOK || !lastOK {
			t.Fatalf("%v: missing controls: %v %v", size, playOK, lastOK)
		}
		limit := max(a.pictureHeightLimit(float32(size[1]))*sceneRatio, studyControlsMinWidth)
		if width := last.Bounds.X + last.Bounds.W - play.Bounds.X; width > limit+2 {
			t.Fatalf("%v: the controls are %.0f wide, the picture allows %.0f", size, width, limit)
		}
		saveScreenshot(t, tt, "study-folded", size)
	}
}

func TestFoldedWatchPictureAndBilingualCaption(t *testing.T) {
	for _, size := range laneSizes {
		a := designApp(t, study.Watch)
		a.prefs.Workbench = workbenchFolded
		a.hideSidebar = true
		s := &a.item().Episode.Segments[a.index()]
		s.Text = "And I can remember doing things like looking out the window on Christmas Eve and trying to see Santa, Father Christmas, arriving."
		s.Translation = "我记得在圣诞夜时常常透过窗户看着外面，试图看到圣诞老人的到来。"
		tt := newTester(a, size[0], size[1])
		tt.SetTitleBar(macBar)
		settle(tt)
		picture, ok := tt.Find("点击播放")
		if !ok || picture.H < float32(size[1])-480 || math.Abs(float64(picture.W-picture.H*stageRatio)) > 1 || math.Abs(float64(2*picture.X+picture.W)-float64(size[0])) > 1 {
			t.Fatalf("%v: expected a large centred 16:9 picture, got %v", size, picture)
		}
		rows := readLane(t, tt, size)
		checkLane(t, "folded watch", size, rows)
		tr, ok := tt.Find(s.Translation)
		if !ok || tr.H == 0 || bottom(tr) > bottom(rows.task)+1 || tr.Y < rows.task.Y || bottom(picture) > rows.seek.Y {
			t.Fatalf("%v: picture %v, controls %v, translation %v in %v", size, picture, rows.seek, tr, rows.task)
		}
		// The caption and the task's padding fit the task area whole: no scroll bar.
		if bottom(tr)+space3 > bottom(rows.task)+0.5 {
			t.Fatalf("%v: caption overflows its area: translation %v in %v", size, tr, rows.task)
		}
		s.Text = "I was really lucky because when I was a kid, I lived in Canada and there was always a white Christmas."
		s.Translation = "我真是太幸运了，因为小时候我住在加拿大，那里总是有着白色的圣诞节。"
		settle(tt)
		rows = readLane(t, tt, size)
		english, found := tt.Find(s.Text)
		tr, ok = tt.Find(s.Translation)
		if !found || !ok || english.W < rows.task.W-2*space2-2*space5-1 || tr.Y < bottom(english) || bottom(tr) > bottom(rows.task)+1 {
			t.Fatalf("%v: caption %v and translation %v should fit %v", size, english, tr, rows.task)
		}
		if size[0] == 1340 && (english.H < 76 || english.H > 96 || tr.H < 22) {
			t.Fatalf("wide captions should scale up and keep two English lines: %v %v", english, tr)
		}
		if bottom(tr)+space3 > bottom(rows.task)+0.5 {
			t.Fatalf("%v: caption overflows its area: translation %v in %v", size, tr, rows.task)
		}

	}
}

// The aids at the end of the folded Watch quick row (range, difficulty,
// speed, subtitles) are lavender vibrant pills like the loop and method
// pills; hovering or opening one deepens the lavender, never a gray fill.
func TestQuickRowAidsAreVibrantPills(t *testing.T) {
	a := designApp(t, study.Watch)
	a.prefs.Workbench = workbenchFolded
	a.hideSidebar = true
	tt := newTester(a, 1340, 900)
	tt.SetTitleBar(macBar)
	settle(tt)
	loop, ok := tt.Find("循环本句")
	if !ok {
		t.Fatal("the loop pill is missing")
	}
	var pills []ui.Rect
	for _, n := range tt.AccessAll() {
		if (n.Role == ui.RoleButton || n.Role == ui.RoleMenuButton) && n.Bounds.Y == loop.Y && n.Bounds.H == loop.H {
			pills = append(pills, n.Bounds)
		}
	}
	if len(pills) < 4 {
		t.Fatalf("expected the loop, method and aid pills, found %v", pills)
	}
	img := tt.Image()
	for _, r := range pills {
		if got := img.At(int(r.X+r.W/2), int(r.Y+4)); !near(got, ui.Hex("#F5F1FF"), 6) {
			t.Fatalf("pill %v at rest is %v, want the vibrant lavender", r, got)
		}
	}
	tt.Move(loop.X+loop.W/2, loop.Y+loop.H/2)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if got := tt.Image().At(int(loop.X+loop.W/2), int(loop.Y+4)); !near(got, ui.Hex("#EDE7FE"), 6) {
		t.Fatalf("hovered pill is %v, want the deeper lavender", got)
	}
	speed, ok := tt.AccessByRole(ui.RoleMenuButton, "1×")
	if !ok {
		t.Fatal("the speed pill is missing")
	}
	if err := tt.Click("1×"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if got := tt.Image().At(int(speed.Bounds.X+speed.Bounds.W/2), int(speed.Bounds.Y+4)); near(got, ui.Hex("#F5F5F5"), 3) || !near(got, ui.Hex("#EDE7FE"), 6) {
		t.Fatalf("the open speed pill is %v, want the deeper lavender", got)
	}
}

// Watching and shadowing show the sentence in the same reading zone: same
// card, padding, width, size and line breaks, and switching between them
// keeps the sentence where it is instead of fading or lifting it.
func TestWatchAndShadowCaptionsShareTheReadingZone(t *testing.T) {
	const text = "And one Christmas when my sister and I were really little, we woke up in the middle of the night."
	const translation = "有一次圣诞节，我和妹妹还很小的时候，我们在半夜突然醒了。"
	a := designApp(t, study.Watch)
	s := &a.item().Episode.Segments[a.index()]
	s.Text, s.Translation = text, translation
	tt := newTester(a, 1291, 949)
	tt.SetTitleBar(macBar)
	settle(tt)
	en, eok := tt.Find(text)
	tr, tok := tt.Find(translation)
	if !eok || !tok {
		t.Fatal("the watching caption is missing")
	}
	if got := tt.Image().At(int(en.X+4), int(en.Y-6)); !near(got, ui.Hex("#FFFFFF"), 3) {
		t.Fatalf("the caption is not in the reading zone card: %v", got)
	}
	type px struct{ r, g, b, a uint8 }
	x0, y0, x1, y1 := int(en.X)-4, int(en.Y)-4, int(en.X+en.W)+4, int(en.Y+en.H+tr.H+20)
	before := make([]px, 0, (x1-x0)*(y1-y0))
	first := tt.Image()
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			c := first.RGBAAt(x, y)
			before = append(before, px{c.R, c.G, c.B, c.A})
		}
	}
	studyClick(t, tt, "口语跟读")
	// The first frame in the other mode already shows the same caption, in the
	// same place: no entrance transition is played on it.
	tt.Frame()
	en2, _ := tt.Find(text)
	tr2, _ := tt.Find(translation)
	if en2 != en || tr2 != tr {
		t.Fatalf("the caption moved on switching to shadowing: %v/%v, was %v/%v", en2, tr2, en, tr)
	}
	i := 0
	second := tt.Image()
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			c := second.RGBAAt(x, y)
			if before[i] != (px{c.R, c.G, c.B, c.A}) {
				t.Fatalf("the caption flashed while switching modes at %d,%d", x, y)
			}
			i++
		}
	}
}

// The top tabs follow the learning order — today's study hall, review, the
// words kept, the results, then the material and discovery — on one line.
func TestTopNavigationFollowsLearningOrder(t *testing.T) {
	a := docsApp(t)
	a.applySkin(false)
	tt := ui.NewTester(a.topNavIsland, 1340, 100)
	tt.SetTitleBar(macBar)
	settle(tt)
	want := []string{"学习大厅", "复习", "生词宝库", "学习成果", "素材与订阅", "发现"}
	first, ok := tt.Find(want[0])
	if !ok {
		t.Fatalf("tab %q missing", want[0])
	}
	prev := first
	for _, label := range want[1:] {
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("tab %q missing", label)
		}
		if r.X < right(prev) {
			t.Fatalf("tab %q is not after the one before it (%v after %v)", label, r, prev)
		}
		if math.Abs(float64(centerY(r)-centerY(first))) > 1 {
			t.Fatalf("tab %q is not on the same line as %q", label, want[0])
		}
		prev = r
	}
}

func TestTopNavReviewCount(t *testing.T) {
	a := docsApp(t)
	ep := a.item().Episode
	a.applySkin(false)
	for _, n := range []int{0, 6, 28, 126} {
		a.review.cards = make([]study.SentenceReview, n)
		for i := range a.review.cards {
			a.review.cards[i] = study.SentenceReview{ReviewKey: study.ReviewKey{EpisodeID: ep.ID, Version: ep.TranscriptVersion}, Status: study.ReviewPending, Manual: true}
		}
		tt := ui.NewTester(a.topNavIsland, 1120, 100)
		tt.SetTitleBar(macBar)
		settle(tt)
		digits, ok := tt.Find(fmt.Sprint(n))
		if n == 0 {
			if ok {
				t.Fatal("zero count must be hidden")
			}
			continue
		}
		tab, _ := tt.Find("复习")
		if !ok || math.Abs(float64(digits.Y+digits.H/2-tab.Y-tab.H/2)) > 1 || right(digits) > right(tab)-16 {
			t.Fatalf("%d: digits %v not centred inside %v", n, digits, tab)
		}
		img := tt.Image()
		left, top, xmax, ymax := 1120, 100, 0, 0
		for y := int(tab.Y); y < int(bottom(tab)); y++ {
			for x := int(tab.X); x < int(right(tab)); x++ {
				if near(img.At(x, y), ui.Hex("#00D69F"), 12) {
					left, top, xmax, ymax = min(left, x), min(top, y), max(xmax, x), max(ymax, y)
				}
			}
		}
		w, h := xmax-left+1, ymax-top+1
		if h < 18 || h > 21 || w < 18 || n < 10 && w > 21 || n >= 10 && float32(w) < digits.W+9 || math.Abs(float64(left+xmax+1)-float64(2*digits.X+digits.W)) > 2 {
			t.Fatalf("%d: badge %dx%d at %d,%d around %v", n, w, h, left, top, digits)
		}
	}
}

// The caption stage keeps one height from sentence to sentence: the two-line
// English slot and the two-line Chinese slot never move, and in folded Watch
// the picture keeps its size too, including across blind listening states.
func TestCaptionStageKeepsItsHeightAcrossSentences(t *testing.T) {
	cases := []struct{ name, text, translation string }{
		{"short", "We can practise one short passage.", "我们可以练习一段简短的段落。"},
		{"two-lines", "So, Neil, what kind of things do you enjoy about the Christmas period now that you're older?", "那么，尼尔，你年纪大了之后，在圣诞节期间喜欢做些什么呢？"},
		{"long", "How can you learn English in 2027 without wasting a single hour on lessons that were never meant for you?", "在 2027 年，你如何才能学好英语，而不把任何一小时浪费在根本不是为你准备的课程上？"},
	}
	for _, size := range [][2]int{{1120, 760}, {1340, 900}} {
		for _, folded := range []bool{true, false} {
			name := fmt.Sprintf("%dx%d/folded=%t", size[0], size[1], folded)
			t.Run(name, func(t *testing.T) {
				a := designApp(t, study.Watch)
				if folded {
					a.prefs.Workbench = workbenchFolded
				} else {
					a.prefs.Workbench = workbenchOpen
				}
				a.hideSidebar = folded
				tt := newTester(a, size[0], size[1])
				tt.SetTitleBar(macBar)
				settle(tt)
				seg := &a.item().Episode.Segments[a.index()]
				var picture, card ui.Rect
				for i, tc := range cases {
					seg.Text, seg.Translation = tc.text, tc.translation
					a.invalidatePracticeUnits()
					settle(tt)
					en, enOK := tt.Find(tc.text)
					tr, trOK := tt.Find(tc.translation)
					if !enOK || !trOK {
						t.Fatalf("%s: caption is missing: en=%v tr=%v", tc.name, enOK, trOK)
					}
					if gap := tr.Y - bottom(en); gap < space2-1 || gap > space2+1 {
						t.Fatalf("%s: the English and Chinese drifted apart: gap %.1f", tc.name, gap)
					}
					got := captionCardBounds(tt, en)
					if i == 0 {
						card = got
						if folded {
							var ok bool
							if picture, ok = tt.Find("点击播放"); !ok {
								t.Fatal("the folded picture is missing")
							}
						}
						continue
					}
					if d := got.Y - card.Y; d < -1 || d > 1 {
						t.Fatalf("%s: the caption card moved: %v -> %v", tc.name, card, got)
					}
					if d := got.H - card.H; d < -1 || d > 1 {
						t.Fatalf("%s: the caption card changed height: %.1f -> %.1f", tc.name, card.H, got.H)
					}
					if folded {
						if got, _ := tt.Find("点击播放"); got != picture {
							t.Fatalf("%s: the picture changed size or place: %v -> %v", tc.name, picture, got)
						}
					}
					saveScreenshot(t, tt, fmt.Sprintf("caption-stable-%s-folded-%v", tc.name, folded), size)
				}
				if !folded {
					return
				}
				seg.Text, seg.Translation = cases[1].text, cases[1].translation
				a.invalidatePracticeUnits()
				for _, blind := range []struct {
					name   string
					blind  int
					reveal bool
				}{
					{"hidden", blindHidden, false},
					{"hints", blindHints, false},
					{"revealed", blindHidden, true},
				} {
					a.listening.Blind, a.listening.BlindReveal = blind.blind, blind.reveal
					settle(tt)
					if got, _ := tt.Find("点击播放"); got != picture {
						t.Fatalf("blind %s changed the picture: %v -> %v", blind.name, picture, got)
					}
				}
				a.listening.Blind, a.listening.BlindReveal = blindOff, false
			})
		}
	}
}

// captionCardBounds reads the reading-zone card's box from the rendered frame
// by walking the card's background colour in its left padding.
func captionCardBounds(tt *ui.Tester, en ui.Rect) ui.Rect {
	img := tt.Image()
	x, mid := int(en.X-6), int(centreY(en))
	bg := img.At(x, mid)
	same := func(y int) bool {
		r1, g1, b1, a1 := bg.RGBA()
		r2, g2, b2, a2 := img.At(x, y).RGBA()
		diff := func(a, b uint32) bool { return a > b && a-b <= 2*257 || b >= a && b-a <= 2*257 }
		return diff(r1, r2) && diff(g1, g2) && diff(b1, b2) && diff(a1, a2)
	}
	top, bottomY := mid, mid
	for top > 0 && same(top-1) {
		top--
	}
	for bottomY+1 < img.Bounds().Dy() && same(bottomY+1) {
		bottomY++
	}
	return ui.Rect{X: en.X, Y: float32(top), W: en.W, H: float32(bottomY - top)}
}
