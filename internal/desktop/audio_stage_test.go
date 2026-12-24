package desktop

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"earloop/internal/library"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

func audioSettle(tt *ui.Tester) {
	for range 4 {
		tt.Frame()
		tt.Advance(300 * time.Millisecond)
	}
	tt.Frame()
}

func audioWithCover(t *testing.T) *app {
	t.Helper()
	a := studyAppWithAudio(t, 120)
	a.media = mediaUsable
	ep := &a.items[0].Episode
	ep.Title, ep.Source = "A Daily Briefing", "The Example Times"
	ep.Segments[1].Translation = "我们可以练习一小段短文。"
	for i := range ep.Segments {
		if ep.Segments[i].Translation == "" {
			ep.Segments[i].Translation = fmt.Sprintf("第 %d 句译文。", i+1)
		}
	}
	a.imported = map[string]library.RecentItem{ep.ID: {
		ShowID: "show", Item: library.ShowItem{GUID: "episode-cover", Thumb: "https://example.test/cover.png"},
	}}
	a.thumbs.fetch = func(url string) ([]byte, error) { return solidPNG(t, 40), nil }
	a.seek(1, false)
	a.showStudy()
	a.prefs.Workbench = workbenchFolded
	a.hideSidebar = true
	return a
}

// With the sentence list folded, watching audio lays out the full square cover
// and playback controls above the full-width bilingual reading area.
func TestFoldedAudioWatchShowsCoverSentenceAndWaveform(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := audioWithCover(t)
			tt := newTester(a, size[0], size[1])
			tt.SetPreferences(ui.Preferences{ReduceMotion: false, TextScale: 1})
			tt.SetTitleBar(macBar)
			audioSettle(tt)

			cover, ok := tt.AccessByRole(ui.RoleButton, "点击音频播放")
			if !ok {
				t.Fatalf("the audio cover is missing: %v", tt.Texts())
			}
			side := audioWatchCoverSize(float32(size[1]))
			if math.Abs(float64(cover.Bounds.H-side)) > 1 {
				t.Fatalf("cover height %.1f, want %.1f", cover.Bounds.H, side)
			}
			if math.Abs(float64(cover.Bounds.W-cover.Bounds.H*(1+audioDiscExpose))) > 1.5 {
				t.Fatalf("cover and exposed record %.1fx%.1f, want 1.27:1", cover.Bounds.W, cover.Bounds.H)
			}

			seg := a.segment()
			line, lineOK := tt.Find(seg.Text)
			translation, translationOK := tt.Find(seg.Translation)
			wave, waveOK := tt.Find("本句波形")
			play, playOK := tt.Find("播放")
			if !lineOK || !translationOK || !waveOK || !playOK {
				t.Fatalf("missing stage parts: line=%v translation=%v wave=%v play=%v: %v", lineOK, translationOK, waveOK, playOK, tt.Texts())
			}
			if wave.X < right(cover.Bounds)+space3 || play.X < right(cover.Bounds) || bottom(wave) >= play.Y {
				t.Fatalf("wave and transport must share the right column: %v %v %v", cover.Bounds, wave, play)
			}
			bar, ok := tt.Find("双语")
			if !ok || line.Y <= max(bottom(bar), bottom(cover.Bounds)) || translation.Y < bottom(line) || math.Abs(float64(line.X-cover.Bounds.X)) > 12 || math.Abs(float64(translation.X-line.X)) > 2 {
				t.Fatalf("captions should start on the left below the toolbar: %v %v %v %v", cover.Bounds, bar, line, translation)
			}
			if wave.H < audioWaveHeight-1 || wave.W < 200 {
				t.Fatalf("waveform %.0fx%.0f is not the sentence waveform", wave.W, wave.H)
			}

			// The practice lane is centred in the room left of the icon rail (or full width in vibrant mode).
			rail := max(railWidth, macBar.Left+space2)
			if vibrantOn {
				rail = 0
			}
			wantCentre := (rail + float32(size[0])) / 2
			gotCentre := cover.Bounds.X + studyAudioLaneWidth(float32(size[0]))/2
			if math.Abs(float64(gotCentre-wantCentre)) > 1.5 {
				t.Fatalf("lane centre %.1f, want %.1f (cover %.1f)", gotCentre, wantCentre, cover.Bounds.X)
			}
			// The folded tools sit in the media header under the native window controls.
			fold, foldOK := tt.AccessByRole(ui.RoleButton, "展开句子列表")
			headerTop := studyChromeTop(macBar)
			if !foldOK || fold.Bounds.Y < headerTop || fold.Bounds.Y+fold.Bounds.H > headerTop+topBarHeight {
				t.Fatalf("missing or misplaced folded toggle: %v %v", foldOK, fold.Bounds)
			}

			// Clicking the cover still plays and turns the record; pausing keeps
			// its angle.
			if err := tt.Click("点击音频播放"); err != nil || !a.player.Playing() {
				t.Fatalf("cover click did not play: %v, playing %v", err, a.player.Playing())
			}
			tt.Frame()
			tt.Advance(200 * time.Millisecond)
			if !a.vinyl.spinning || !tt.FramePending() {
				t.Fatalf("the record must turn and request frames while playing: spinning=%v pending=%v", a.vinyl.spinning, tt.FramePending())
			}
			if err := tt.Click("点击音频暂停"); err != nil || a.player.Playing() {
				t.Fatalf("cover click did not pause: %v, playing %v", err, a.player.Playing())
			}
			tt.Frame()
			tt.Advance(time.Second)
			if a.vinyl.spinning {
				t.Fatal("pausing must stop the record")
			}

			// Previous and next start playing the sentence they move to.
			a.seek(1, false)
			before := a.segment().ID
			studyClick(t, tt, "下一句")
			if a.segment().ID == before || !a.player.Playing() {
				t.Fatalf("next did not move and play: %s -> %s, playing %v", before, a.segment().ID, a.player.Playing())
			}
			a.player.Pause()
			a.seek(2, false)
			moved := a.segment().ID
			studyClick(t, tt, "上一句")
			if a.segment().ID == moved || !a.player.Playing() {
				t.Fatalf("previous did not move and play: %s -> %s, playing %v", moved, a.segment().ID, a.player.Playing())
			}
			a.player.Pause()
			audioSettle(tt)
			saveScreenshot(t, tt, "audio-watch-folded", size)
		})
	}
}

// Dictation and shadowing keep a compact cover beside the original sound and
// its time range; the task stays below the controls with per-word boxes.
func TestFoldedAudioCompactStageForDictationAndShadow(t *testing.T) {
	shadowSupported = true
	for _, mode := range []study.Mode{study.Dictation, study.Shadow} {
		for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
			t.Run(fmt.Sprintf("%s/%dx%d", mode, size[0], size[1]), func(t *testing.T) {
				a := audioWithCover(t)
				a.setMode(mode)
				a.hideSidebar = true
				tt := newTester(a, size[0], size[1])
				tt.SetTitleBar(macBar)
				audioSettle(tt)

				cover, ok := tt.AccessByRole(ui.RoleButton, "点击音频播放")
				if !ok {
					t.Fatalf("the compact cover is missing: %v", tt.Texts())
				}
				side := audioCompactCoverSize(float32(size[1]))
				if math.Abs(float64(cover.Bounds.H-side)) > 1 || math.Abs(float64(cover.Bounds.W-cover.Bounds.H*(1+audioDiscExpose))) > 1.5 {
					t.Fatalf("compact cover %v, want %.1f high at 1.27:1", cover.Bounds, side)
				}
				if side >= audioWatchCoverSize(float32(size[1]))-60 {
					t.Fatalf("compact cover %.1f is not compact beside %.1f", side, audioWatchCoverSize(float32(size[1])))
				}

				seg := a.segment()
				header, headerOK := tt.Find("本句原声")
				rangeText, rangeOK := tt.Find(audioRangeLabel(seg))
				wave, waveOK := tt.Find("本句波形")
				play, playOK := tt.Find("播放")
				if !headerOK || !rangeOK || !waveOK || !playOK {
					t.Fatalf("missing compact stage parts: header=%v range=%v wave=%v play=%v: %v", headerOK, rangeOK, waveOK, playOK, tt.Texts())
				}
				if header.X < cover.Bounds.X+cover.Bounds.W || rangeText.X < header.X {
					t.Fatalf("compact reading must be right of the cover: cover %v, header %v, range %v", cover.Bounds, header, rangeText)
				}
				if !(wave.Y > header.Y && wave.Y+wave.H < play.Y) {
					t.Fatalf("compact waveform must sit between the header and the controls: header %v, wave %v, play %v", header, wave, play)
				}

				if mode == study.Dictation {
					words := strings.Fields(seg.Text)
					for i, word := range words {
						box, found := tt.Find(fmt.Sprintf("第 %d 个词", i+1))
						if !found {
							t.Fatalf("word %d box missing: %v", i+1, tt.Texts())
						}
						if box.Y < play.Y+play.H {
							t.Fatalf("word boxes must be below the controls: box %v, play %v", box, play)
						}
						wantW := slotWidth(word, "")
						if vibrantOn {
							if box.W < wantW || box.W > wantW+36 {
								t.Fatalf("word %d box width %.1f, want within [%.1f, %.1f]", i+1, box.W, wantW, wantW+36)
							}
						} else if math.Abs(float64(box.W-wantW)) > 1 {
							t.Fatalf("word %d box width %.1f, want %.1f", i+1, box.W, wantW)
						}
					}
				} else {
					line, found := tt.Find(seg.Text)
					if !found || line.Y < play.Y+play.H {
						t.Fatalf("shadowing keeps its sentence below the controls: %v", line)
					}
					if _, found := tt.Find("跟读本句"); !found {
						if _, found = tt.Find("开始跟读"); !found {
							t.Fatalf("shadow action is missing: %v", tt.Texts())
						}
					}
				}
				saveScreenshot(t, tt, fmt.Sprintf("audio-%s-folded", mode), size)
			})
		}
	}
}

// The waveform peaks are read from the media itself: a louder half makes
// taller bars than a quiet half.
func TestAudioWaveformDecodesRealPeaks(t *testing.T) {
	const rate = 8000
	samples := make([]int16, rate)
	for i := range samples {
		amp := 0.05
		if i >= rate/2 {
			amp = 0.8
		}
		samples[i] = int16(math.Round(amp * 32767 * math.Sin(2*math.Pi*440*float64(i)/rate)))
	}
	var b bytes.Buffer
	b.WriteString("RIFF")
	binary.Write(&b, binary.LittleEndian, uint32(36+len(samples)*2))
	b.WriteString("WAVEfmt ")
	for _, v := range []any{uint32(16), uint16(1), uint16(1), uint32(rate), uint32(rate * 2), uint16(2), uint16(16)} {
		binary.Write(&b, binary.LittleEndian, v)
	}
	b.WriteString("data")
	binary.Write(&b, binary.LittleEndian, uint32(len(samples)*2))
	binary.Write(&b, binary.LittleEndian, samples)
	path := filepath.Join(t.TempDir(), "tone.wav")
	if err := os.WriteFile(path, b.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	peaks := decodeSentencePeaks(path, 0, 1, 40)
	if len(peaks) < 30 {
		t.Fatalf("peaks = %v", peaks)
	}
	var quiet, loud float32
	for i, v := range peaks {
		if i < len(peaks)/4 {
			quiet += v
		} else if i >= len(peaks)*3/4 {
			loud += v
		}
	}
	quiet /= float32(len(peaks) / 4)
	loud /= float32(len(peaks) / 4)
	if loud <= quiet*2 {
		t.Fatalf("the louder half must make taller peaks: quiet %.2f, loud %.2f (%v)", quiet, loud, peaks)
	}

	// Progress moves the accent across the waveform.
	render := func(progress float32) *image.RGBA {
		tt := ui.NewTester(func(c *ui.Context) {
			ui.Box(c).Size(240, audioWaveHeight).Draw(func(p *ui.Painter, r ui.Rect) {
				paintWaveform(p, r, progress)
			})
		}, 240, int(audioWaveHeight))
		tt.Frame()
		return tt.Image()
	}
	start, middle, end := render(0), render(.5), render(1)
	for x := range 240 {
		for y := range int(audioWaveHeight) {
			want := start
			if x < 120 {
				want = end
			}
			if middle.RGBAAt(x, y) != want.RGBAAt(x, y) {
				t.Fatalf("incorrect half-played waveform at %d,%d", x, y)
			}
		}
	}
	for _, x := range []int{6, 234} {
		if start.RGBAAt(x, 26) == end.RGBAAt(x, 26) {
			t.Fatalf("bar at x=%d did not change with playback", x)
		}
	}
}

// The new folded audio rows keep their order, fit the window and share the
// lane's edges in every mode, at both acceptance sizes and in a short window,
// including the states that add a status line.
func TestFoldedAudioStageRowsStayApart(t *testing.T) {
	for _, variant := range []string{"plain", "status", "error"} {
		for _, mode := range []study.Mode{study.Watch, study.Shadow, study.Dictation} {
			for _, size := range laneSizes {
				name := fmt.Sprintf("%s/%s/%dx%d", variant, mode, size[0], size[1])
				t.Run(name, func(t *testing.T) {
					a := laneApp(t, mode, audioLaneVariants[variant])
					a.prefs.Workbench = workbenchFolded
					a.hideSidebar = true
					tt := newTester(a, size[0], size[1])
					tt.SetTitleBar(macBar)
					settle(tt)
					rows := readLane(t, tt, size)
					checkLane(t, name, size, rows)
				})
			}
		}
	}
}

// Blind listening hides the sentence and its translation in the folded stage,
// and unfolding and folding the panel brings the list back without losing the
// sentence or the stage.
func TestFoldedAudioWatchBlindAndFoldToggle(t *testing.T) {
	a := audioWithCover(t)
	seg := a.segment()
	a.listening.Blind = blindHidden
	tt := newTester(a, 1340, 900)
	tt.SetTitleBar(macBar)
	audioSettle(tt)
	if tt.HasText(seg.Text) || tt.HasText(seg.Translation) {
		t.Fatalf("blind listening leaked the sentence: %v", tt.Texts())
	}
	if !tt.HasText("字幕已隐藏") {
		t.Fatalf("the hidden state is missing: %v", tt.Texts())
	}
	if _, ok := tt.Find("本句波形"); !ok {
		t.Fatal("the sound waveform stays visible in blind listening")
	}
	studyClick(t, tt, "展开句子列表")
	audioSettle(tt)
	if a.hideSidebar {
		t.Fatal("unfolding the panel did not open it")
	}
	if _, ok := tt.Find("收起句子列表"); !ok {
		t.Fatal("the fold control is missing after unfolding")
	}
	studyClick(t, tt, "收起句子列表")
	audioSettle(tt)
	if !a.hideSidebar || a.segment().ID != seg.ID {
		t.Fatalf("refolding lost the page state: folded=%v segment=%s", a.hideSidebar, a.segment().ID)
	}
	if _, ok := tt.Find("点击音频播放"); !ok {
		t.Fatal("the folded audio stage did not come back")
	}
}

func TestFoldedAudioLongSentenceUsesWholeLane(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a := audioWithCover(t)
		s := &a.item().Episode.Segments[1]
		s.Text = "Maybe it's summer in your country right now, but here in the mountains the mornings are still cold enough for us to wear a warm coat on the way to work."
		s.Translation = "也许你所在的国家现在正值夏天，但这里的山间清晨依然很冷，上班路上我们还得穿上厚外套。"
		tt := newTester(a, size[0], size[1])
		tt.SetTitleBar(macBar)
		audioSettle(tt)
		en, e := tt.Find(s.Text)
		zh, z := tt.Find(s.Translation)
		bar, b := tt.Find("双语")
		cover, k := tt.Find("点击音频播放")
		if !e || !z || !b || !k || math.Abs(float64(en.X-cover.X)) > 12 || en.W < studyAudioLaneWidth(float32(size[0]))*.88 || en.H < 50 || en.Y <= bottom(bar) || zh.Y < bottom(en) || bottom(zh) > float32(size[1]) {
			t.Fatalf("%v: long captions outside reading area: %v %v bar %v cover %v", size, en, zh, bar, cover)
		}
		saveScreenshot(t, tt, "audio-watch-long", size)
	}
}

func TestStageSeekWaveform(t *testing.T) {
	oldOn, oldTheme, oldDark := vibrantOn, vibrantDefaultTheme, appDark
	defer func() { vibrantOn, vibrantDefaultTheme, appDark = oldOn, oldTheme, oldDark }()
	vibrantOn, vibrantDefaultTheme, appDark = true, true, false
	pos := 19.0
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Background(ui.Hex("#FFFFFF")).Children(func() {
			stageSeek(c, &pos, 34).FillWidth()
		})
	}, 403, 48)
	tt.Frame()
	img := tt.Image()
	white := ui.Hex("#FFFFFF")
	for i, h := range []int{14, 26, 38, 22, 42, 30, 18, 36, 44, 28, 16, 32, 40, 24, 34, 20, 38, 26, 14, 28, 36, 22, 18, 30, 24, 16, 22, 14, 26, 18, 12, 20, 14, 18} {
		x := i * 12
		for y := range 48 {
			inside := y >= 24-h/2 && y < 24+h/2
			if near(img.At(x+3, y), white, 5) == inside {
				t.Fatalf("bar %d height %d at y=%d: %v", i, h, y, img.At(x+3, y))
			}
		}
		for dx := 0; dx < 12 && x+dx < 403; dx++ {
			pixel := img.At(x+dx, 24)
			want := white
			if dx < 7 {
				want = ui.Hex("#E5E0F5")
				if i < 19 {
					want = mix(ui.Hex("#FF3B7F"), ui.Hex("#FF8E42"), (float64(dx)+.5)/7)
				}
			}
			if !near(pixel, want, 8) {
				t.Fatalf("bar %d pixel %d: got %v want %v", i, dx, pixel, want)
			}
		}
	}
}
