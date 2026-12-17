package desktop

import (
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func roughCurvesEqual(a, b []roughCurve) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func testCubicPoint(c roughCurve, t float32) roughPoint {
	u := 1 - t
	u2, u3 := u*u, u*u*u
	t2, t3 := t*t, t*t*t
	return roughPoint{
		x: u3*c.p0.x + 3*u2*t*c.c1.x + 3*u*t2*c.c2.x + t3*c.p3.x,
		y: u3*c.p0.y + 3*u2*t*c.c1.y + 3*u*t2*c.c2.y + t3*c.p3.y,
	}
}

func TestRoughLineCurvesAreStableDoubleBowedStrokes(t *testing.T) {
	from, to := roughPoint{20, 40}, roughPoint{170, 40}
	style := inkRoughStyle
	first := roughLineCurves(from, to, style, 9137)
	again := roughLineCurves(from, to, style, 9137)
	if !roughCurvesEqual(first, again) {
		t.Fatal("same seed must produce the same stroke")
	}
	if len(first) != 2 || first[0] == first[1] {
		t.Fatalf("want two distinct passes, got %d", len(first))
	}
	other := roughLineCurves(from, to, style, 4421)
	if roughCurvesEqual(first, other) {
		t.Fatal("different seeds must produce different strokes")
	}
	uneven := false
	for i, c := range first {
		if c.p0.x != from.x || c.p0.y != from.y || c.p3.x != to.x || c.p3.y != to.y {
			uneven = true
		}
		mid := testCubicPoint(c, .5)
		if abs32(mid.y-40) > 4 {
			t.Fatalf("pass %d bowed too far: %v", i, mid)
		}
	}
	if !uneven {
		t.Fatal("rough ends must not land exactly on the geometric endpoints")
	}
	mid0 := testCubicPoint(first[0], .5)
	mid1 := testCubicPoint(first[1], .5)
	if abs32(mid0.y-40) < .15 && abs32(mid1.y-40) < .15 {
		t.Fatal("rough line must bow a little, not stay geometric")
	}
	// The highlighter uses roughness 3 and two sweeps.
	if markerRoughStyle.iterations != 2 || markerRoughStyle.roughness != 3 {
		t.Fatalf("marker style = %+v", markerRoughStyle)
	}
	if style.roughness != 1.5 || style.bowing != 1 || style.iterations != 2 {
		t.Fatalf("ink style = %+v", style)
	}
}

func TestHighlighterTwoSlantedUnevenSweeps(t *testing.T) {
	r := ui.Rect{X: 10, Y: 20, W: 130, H: 24}
	first := highlighterSweeps(r, 771)
	again := highlighterSweeps(r, 771)
	if len(first) != 2 {
		t.Fatalf("want two sweeps, got %d", len(first))
	}
	for pass := range first {
		if len(first[pass].top) != len(again[pass].top) || len(first[pass].bottom) != len(again[pass].bottom) {
			t.Fatal("highlighter seed must be stable")
		}
		for i := range first[pass].top {
			if first[pass].top[i] != again[pass].top[i] || first[pass].bottom[i] != again[pass].bottom[i] {
				t.Fatal("highlighter geometry changed across redraws")
			}
		}
	}
	slant := func(s highlighterShape) (left, right float32) {
		n := len(s.top) - 1
		return s.top[0].x - s.bottom[0].x, s.top[n].x - s.bottom[n].x
	}
	l0, r0 := slant(first[0])
	l1, r1 := slant(first[1])
	if abs32(l0) < 2 || abs32(r0) < 2 || abs32(l1) < 1 || abs32(r1) < 1 {
		t.Fatalf("sweeps need slanted ends: pass0 %.2f/%.2f pass1 %.2f/%.2f", l0, r0, l1, r1)
	}
	if l0*r0 <= 0 || l1*r1 <= 0 {
		t.Fatalf("ends of one sweep should share a slant direction: %.2f/%.2f %.2f/%.2f", l0, r0, l1, r1)
	}
	if (l0 > 0) == (l1 > 0) && abs32(l0-l1) < 1.5 && abs32(r0-r1) < 1.5 {
		t.Fatal("the two sweeps need a visible change of slant")
	}
	for pass, sweep := range first {
		minTop, maxTop := float32(math.MaxFloat32), -float32(math.MaxFloat32)
		minBottom, maxBottom := float32(math.MaxFloat32), -float32(math.MaxFloat32)
		minThick, maxThick := float32(math.MaxFloat32), -float32(math.MaxFloat32)
		for i := range sweep.top {
			minTop, maxTop = min(minTop, sweep.top[i].y), max(maxTop, sweep.top[i].y)
			minBottom, maxBottom = min(minBottom, sweep.bottom[i].y), max(maxBottom, sweep.bottom[i].y)
			thick := sweep.bottom[i].y - sweep.top[i].y
			minThick, maxThick = min(minThick, thick), max(maxThick, thick)
		}
		if maxTop-minTop < .8 || maxBottom-minBottom < .8 {
			t.Fatalf("pass %d highlighter edge is too flat: top %.2f bottom %.2f", pass, maxTop-minTop, maxBottom-minBottom)
		}
		if maxThick-minThick < .8 {
			t.Fatalf("pass %d highlighter thickness is too uniform: %.2f", pass, maxThick-minThick)
		}
	}
	other := highlighterSweeps(r, 772)
	if other[0].top[0] == first[0].top[0] && other[1].top[0] == first[1].top[0] {
		t.Fatal("different objects need different highlighter wobble")
	}
}

func TestRoughBracketsExpandOutwardWithSafeSpacing(t *testing.T) {
	a := inkGrammarApp(t)
	tt := newTester(a, 1340, 900)
	for range 4 {
		tt.Frame()
	}
	doc, _ := inkDocFor(t, a, tt)
	if !containsRoughSpacing(doc.text, "girl", "who") {
		t.Fatalf("missing safe left spacing before bracketed clause: %q", doc.text)
	}
	if !containsRoughSpacing(doc.text, "door", "bought") {
		t.Fatalf("missing safe right spacing after bracketed clause: %q", doc.text)
	}
	m := inkMark(t, doc, "who lives next door")
	if len(m.rects) == 0 {
		t.Fatal("bracket clause has no rects")
	}
	first, last := m.rects[0], m.rects[len(m.rects)-1]
	leftX := first.rect.X - bracketGap
	rightX := last.rect.X + last.rect.W + bracketGap
	if leftX > first.rect.X-7.9 || rightX < last.rect.X+last.rect.W+7.9 {
		t.Fatalf("brackets sit too close to text: left %.1f vs %.1f, right %.1f vs %.1f", leftX, first.rect.X, rightX, last.rect.X+last.rect.W)
	}
	top := first.rect.Y - bracketPadY
	bottom := first.rect.Y + first.rect.H + bracketPadY
	if top >= first.rect.Y-2 || bottom <= first.rect.Y+first.rect.H+2 {
		t.Fatal("brackets should extend past the text height")
	}
	left := bracketPoints(leftX, top, bottom, 1)
	right := bracketPoints(rightX, top, bottom, -1)
	if !(left[0].x > leftX && left[4].x > leftX) || !(right[0].x < rightX && right[4].x < rightX) {
		t.Fatal("bracket ticks should turn inward toward the clause")
	}
	if !(left[2].x < leftX && right[2].x > rightX) {
		t.Fatal("bracket arms should bow outward from the text")
	}
	leftPaths := roughPolylinePaths(left, inkRoughStyle, roughSeed("bracket-left:"+m.id, float32(first.line)))
	if len(leftPaths) != 2 {
		t.Fatalf("bracket wants two passes, got %d", len(leftPaths))
	}
	leftAgain := roughPolylinePaths(left, inkRoughStyle, roughSeed("bracket-left:"+m.id, float32(first.line)))
	if leftPaths[0].Bounds() != leftAgain[0].Bounds() || leftPaths[1].Bounds() != leftAgain[1].Bounds() {
		t.Fatal("bracket stroke is not stable with its seed")
	}
	// Both bracketed colours (attributive purple and cause orange) share the
	// same outward shape, and every bracketed clause is spaced the same way.
	cause := inkMark(t, doc, "because she needed it")
	if len(cause.rects) == 0 {
		t.Fatal("cause clause has no rects")
	}
	if !containsRoughSpacing(doc.text, "car", "because") || !containsRoughSpacing(doc.text, "it", ".") {
		t.Fatalf("cause clause lacks safe spacing: %q", doc.text)
	}
}

func containsRoughSpacing(text, before, after string) bool {
	needle1 := before + " \u2002\u2009" + after
	needle2 := before + "\u2002\u2009 " + after
	needle3 := before + "\u2002\u2009" + after
	return strings.Contains(text, needle1) || strings.Contains(text, needle2) || strings.Contains(text, needle3)
}

func pointInsideRoughRect(p roughPoint, r ui.Rect) bool {
	return p.x > r.X && p.x < r.X+r.W && p.y > r.Y && p.y < r.Y+r.H
}

func TestArrowGuidesAreSmoothDashedAndAvoidText(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a := inkGrammarApp(t)
		tt := newTester(a, size[0], size[1])
		for range 4 {
			tt.Frame()
		}
		doc, _ := inkDocFor(t, a, tt)
		cases := []struct {
			text   string
			dashed bool
		}{
			{"who lives next door", false},
			{"because she needed it", false},
			{"she", true},
		}
		for _, tc := range cases {
			m := inkMark(t, doc, tc.text)
			guide, tip, dir, dashed, ok := doc.arrowGuide(m)
			if !ok {
				t.Fatalf("%s: no arrow route", tc.text)
			}
			if dashed != tc.dashed {
				t.Fatalf("%s: dashed=%v, want %v", tc.text, dashed, tc.dashed)
			}
			if len(guide) == 0 {
				t.Fatalf("%s: empty guide", tc.text)
			}
			if abs32(dir.x)+abs32(dir.y) < .01 {
				t.Fatalf("%s: zero arrowhead direction", tc.text)
			}
			last := guide[len(guide)-1]
			if distRough(last.p3, tip) > .001 {
				t.Fatalf("%s: tip %.2f/%.2f differs from guide end %.2f/%.2f", tc.text, tip.x, tip.y, last.p3.x, last.p3.y)
			}
			shared := false
			for _, s := range m.rects {
				for _, tr := range m.targetRects {
					if s.line == tr.line {
						shared = true
					}
				}
			}
			if !shared && len(guide) < 2 {
				t.Fatalf("%s: cross-line route should have curved segments", tc.text)
			}
			curved := false
			for _, c := range guide {
				// Cross product of the chord and the first control offset.
				dx, dy := c.p3.x-c.p0.x, c.p3.y-c.p0.y
				ox, oy := c.c1.x-c.p0.x, c.c1.y-c.p0.y
				if abs32(dx*oy-dy*ox) > 1.5 {
					curved = true
				}
				for i := 0; i <= 18; i++ {
					pt := testCubicPoint(c, float32(i)/18)
					for _, text := range doc.marks {
						for _, rect := range text.rects {
							if pointInsideRoughRect(pt, rect.rect) {
								t.Fatalf("%s route at %dx%d runs through text %q at %.1f/%.1f", tc.text, size[0], size[1], text.annotation.Text, pt.x, pt.y)
							}
						}
					}
				}
			}
			if !curved {
				t.Fatalf("%s route looks straight/geometric", tc.text)
			}
			main, head := doc.arrowPaths(m, guide)
			if len(main) != 2 || len(head) != 4 {
				t.Fatalf("%s: main %d head %d, want double-pass strokes", tc.text, len(main), len(head))
			}
		}
	}
}

func TestRoughTargetCircleIsHandDrawn(t *testing.T) {
	r := ui.Rect{X: 12, Y: 18, W: 46, H: 26}
	c0 := roughEllipseCurves(r, 2024, 0)
	c0Again := roughEllipseCurves(r, 2024, 0)
	c1 := roughEllipseCurves(r, 2024, 1)
	if len(c0) == 0 || len(c1) == 0 {
		t.Fatal("target circle has no curves")
	}
	if !roughCurvesEqual(c0, c0Again) {
		t.Fatal("target circle is not stable with its seed")
	}
	if roughCurvesEqual(c0, c1) {
		t.Fatal("target circle needs two different passes")
	}
	minX, maxX := float32(math.MaxFloat32), -float32(math.MaxFloat32)
	minY, maxY := float32(math.MaxFloat32), -float32(math.MaxFloat32)
	for _, c := range c0 {
		for i := 0; i <= 10; i++ {
			p := testCubicPoint(c, float32(i)/10)
			minX, maxX = min(minX, p.x), max(maxX, p.x)
			minY, maxY = min(minY, p.y), max(maxY, p.y)
			// A circle around the rect must not hug its four corners.
			if abs32(p.x-r.X) < 3 && abs32(p.y-r.Y) < 3 {
				t.Fatalf("target circle touches the top-left rectangle corner: %.1f/%.1f", p.x, p.y)
			}
		}
	}
	if maxX-minX < r.W*.8 || maxY-minY < r.H*.8 {
		t.Fatalf("target circle too small: %.1fx%.1f", maxX-minX, maxY-minY)
	}
	if maxX-minX > r.W+12 || maxY-minY > r.H+12 {
		t.Fatalf("target circle too wild: %.1fx%.1f", maxX-minX, maxY-minY)
	}
}

func TestGrammarRoughMarksRenderBothSizes(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a := inkGrammarApp(t)
		tt := newTester(a, size[0], size[1])
		for range 4 {
			tt.Frame()
		}
		if tt.Image() == nil {
			t.Fatalf("%dx%d rendered no image", size[0], size[1])
		}
		// Every bracket annotation still reaches the legend and the sentence.
		if !tt.HasText("主语") || !tt.HasText("谓语") || !tt.HasText("宾语") {
			t.Fatalf("%dx%d missing the rough role legend", size[0], size[1])
		}
	}
}
