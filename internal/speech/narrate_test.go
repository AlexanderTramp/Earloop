package speech

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"earloop/internal/document"
	"earloop/internal/study"
	mp3 "github.com/hajimehoshi/go-mp3"
)

func testFrame44() []byte {
	b := make([]byte, 417)
	b[0], b[1], b[2], b[3] = 0xFF, 0xFB, 0x90, 0x00
	return b
}

func testFrame48() []byte {
	b := make([]byte, 384)
	b[0], b[1], b[2], b[3] = 0xFF, 0xFB, 0x94, 0x00
	return b
}

func testMP3(frames int) []byte {
	return bytes.Repeat(testFrame44(), frames)
}

func testMP3At48(frames int) []byte {
	return bytes.Repeat(testFrame48(), frames)
}

func decodeTestMP3(t *testing.T, data []byte) []byte {
	t.Helper()
	dec, err := mp3.NewDecoder(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	pcm, err := io.ReadAll(dec)
	if err != nil {
		t.Fatal(err)
	}
	return pcm
}

func narrateDoc(sentences ...string) document.Document {
	d := document.Document{Title: "Narrated lesson", FileHash: "file-hash", BodyHash: "body-hash"}
	for i, text := range sentences {
		d.Sentences = append(d.Sentences, document.Sentence{ID: fmt.Sprintf("s%d", i+1), Text: text})
	}
	return d
}

type parsedWAV struct {
	channels   int
	sampleRate int
	bits       int
	blockAlign int
	byteRate   uint32
	pcm        []byte
}

func parseWAV(t *testing.T, data []byte) parsedWAV {
	t.Helper()
	if len(data) < 44 {
		t.Fatalf("WAV too short: %d", len(data))
	}
	if string(data[0:4]) != "RIFF" || string(data[8:12]) != "WAVE" || string(data[12:16]) != "fmt " || string(data[36:40]) != "data" {
		t.Fatalf("unexpected WAV chunks: %q %q %q %q", data[0:4], data[8:12], data[12:16], data[36:40])
	}
	if got := binary.LittleEndian.Uint32(data[4:8]); int(got) != len(data)-8 {
		t.Fatalf("RIFF size = %d, want %d", got, len(data)-8)
	}
	if got := binary.LittleEndian.Uint32(data[16:20]); got != 16 {
		t.Fatalf("fmt size = %d", got)
	}
	if got := binary.LittleEndian.Uint16(data[20:22]); got != 1 {
		t.Fatalf("audio format = %d, want PCM", got)
	}
	channels := int(binary.LittleEndian.Uint16(data[22:24]))
	rate := int(binary.LittleEndian.Uint32(data[24:28]))
	byteRate := binary.LittleEndian.Uint32(data[28:32])
	blockAlign := int(binary.LittleEndian.Uint16(data[32:34]))
	bits := int(binary.LittleEndian.Uint16(data[34:36]))
	dataSize := int(binary.LittleEndian.Uint32(data[40:44]))
	if dataSize != len(data)-44 {
		t.Fatalf("data size = %d, want %d", dataSize, len(data)-44)
	}
	if channels != 2 || bits != 16 || blockAlign != 4 || byteRate != uint32(rate*4) {
		t.Fatalf("WAV format = channels %d bits %d align %d byteRate %d rate %d", channels, bits, blockAlign, byteRate, rate)
	}
	return parsedWAV{channels: channels, sampleRate: rate, bits: bits, blockAlign: blockAlign, byteRate: byteRate, pcm: data[44:]}
}

func testNear(t *testing.T, name string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-12 {
		t.Fatalf("%s = %v, want %v", name, got, want)
	}
}

func testPartFiles(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var files []string
	for _, e := range entries {
		if !e.IsDir() {
			files = append(files, filepath.Join(dir, e.Name()))
		}
	}
	return files
}

func TestNarrateExactTimestampsFormatAndDuplicate(t *testing.T) {
	dir := t.TempDir()
	d := narrateDoc("one", "two", "one")
	frames := map[string]int{"one": 2, "two": 5}
	calls := map[string]int{}
	synth := func(ctx context.Context, text string) ([]byte, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		calls[text]++
		return testMP3(frames[text]), nil
	}
	var events [][2]int
	ep, err := Narrate(t.Context(), dir, "doc-one", d, synth, func(done, total int) {
		events = append(events, [2]int{done, total})
	})
	if err != nil {
		t.Fatal(err)
	}
	if ep.ID != "doc-one" || ep.Title != d.Title || ep.Source != "文档 · 合成朗读" {
		t.Fatalf("episode identity = %+v", ep)
	}
	if ep.MediaPath != filepath.Join(dir, "doc-one.wav") {
		t.Fatalf("media path = %q", ep.MediaPath)
	}
	if ep.MediaSize == 0 || ep.MediaModified == 0 || ep.TranscriptVersion == "" {
		t.Fatalf("episode metadata missing: %+v", ep)
	}
	if calls["one"] != 1 || calls["two"] != 1 {
		t.Fatalf("synthesis calls = %v, duplicate should reuse cache", calls)
	}
	if len(ep.Segments) != 3 {
		t.Fatalf("segments = %+v", ep.Segments)
	}
	const rate = 44100.0
	var frameCount int64
	wantSegments := []study.Segment{
		{ID: "s1", Text: "one", Start: 0, End: 2 * 1152 / rate},
		{ID: "s2", Text: "two", Start: 2 * 1152 / rate, End: 7 * 1152 / rate},
		{ID: "s3", Text: "one", Start: 7 * 1152 / rate, End: 9 * 1152 / rate},
	}
	for i, want := range wantSegments {
		got := ep.Segments[i]
		if got.ID != want.ID || got.Text != want.Text {
			t.Fatalf("segment %d = %+v, want %+v", i, got, want)
		}
		testNear(t, fmt.Sprintf("segment %d start", i), got.Start, want.Start)
		testNear(t, fmt.Sprintf("segment %d end", i), got.End, want.End)
		frameCount = int64(want.End * rate)
	}
	raw, err := os.ReadFile(ep.MediaPath)
	if err != nil {
		t.Fatal(err)
	}
	if ep.MediaSize != int64(len(raw)) {
		t.Fatalf("media size = %d, file size = %d", ep.MediaSize, len(raw))
	}
	wav := parseWAV(t, raw)
	if wav.sampleRate != 44100 {
		t.Fatalf("sample rate = %d", wav.sampleRate)
	}
	wantPCM := make([]byte, 0, frameCount*4)
	decoded := map[string][]byte{}
	for _, text := range []string{"one", "two"} {
		decoded[text] = decodeTestMP3(t, testMP3(frames[text]))
	}
	wantPCM = append(wantPCM, decoded["one"]...)
	wantPCM = append(wantPCM, decoded["two"]...)
	wantPCM = append(wantPCM, decoded["one"]...)
	if !bytes.Equal(wav.pcm, wantPCM) {
		t.Fatalf("PCM bytes differ: got %d want %d", len(wav.pcm), len(wantPCM))
	}
	wantEvents := [][2]int{{0, 3}, {1, 3}, {2, 3}, {3, 3}}
	if fmt.Sprint(events) != fmt.Sprint(wantEvents) {
		t.Fatalf("progress events = %v, want %v", events, wantEvents)
	}
	if _, err := os.Stat(filepath.Join(dir, "doc-one.parts")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cache directory remains: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "doc-one.wav" {
		t.Fatalf("output directory has leftovers: %+v", entries)
	}
}

func TestNarrateChunksLongSentenceOnUTF8Boundaries(t *testing.T) {
	dir := t.TempDir()
	long := strings.Repeat("a", 4094) + "你" + strings.Repeat("😀", 1100)
	d := narrateDoc(long, "short")
	var chunks []string
	synth := func(ctx context.Context, text string) ([]byte, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if text == "short" {
			return testMP3(2), nil
		}
		chunks = append(chunks, text)
		return testMP3(1), nil
	}
	ep, err := Narrate(t.Context(), dir, "doc-long", d, synth, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(chunks) < 2 {
		t.Fatalf("long sentence was not split: %d chunks", len(chunks))
	}
	var joined strings.Builder
	for i, chunk := range chunks {
		if len(chunk) == 0 || len(chunk) > maxSpeechText {
			t.Fatalf("chunk %d length = %d", i, len(chunk))
		}
		if !utf8.ValidString(chunk) {
			t.Fatalf("chunk %d is not valid UTF-8", i)
		}
		joined.WriteString(chunk)
	}
	if joined.String() != long {
		t.Fatal("chunks do not reconstruct the long sentence")
	}
	longFrames := len(chunks) * 1152
	const rate = 44100.0
	longEnd := float64(longFrames) / rate
	if len(ep.Segments) != 2 {
		t.Fatalf("segments = %+v", ep.Segments)
	}
	testNear(t, "long end", ep.Segments[0].End, longEnd)
	testNear(t, "short start", ep.Segments[1].Start, longEnd)
	testNear(t, "short end", ep.Segments[1].End, longEnd+2*1152/rate)
	raw, err := os.ReadFile(ep.MediaPath)
	if err != nil {
		t.Fatal(err)
	}
	wav := parseWAV(t, raw)
	if want := (longFrames + 2*1152) * 4; len(wav.pcm) != want {
		t.Fatalf("PCM bytes = %d, want %d", len(wav.pcm), want)
	}
}

func TestNarrateRetrySkipsCompletedSentences(t *testing.T) {
	dir := t.TempDir()
	d := narrateDoc("alpha", "beta", "gamma")
	fail := true
	calls := map[string]int{}
	synth := func(ctx context.Context, text string) ([]byte, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		calls[text]++
		if text == "beta" && fail {
			return nil, errors.New("network down")
		}
		return testMP3(len(text)%3 + 1), nil
	}
	if _, err := Narrate(t.Context(), dir, "doc-retry", d, synth, nil); err == nil || !strings.Contains(err.Error(), "network down") {
		t.Fatalf("first run error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "doc-retry.wav")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed run published output: %v", err)
	}
	if calls["alpha"] != 1 || calls["beta"] != 1 || calls["gamma"] != 0 {
		t.Fatalf("first run calls = %v", calls)
	}
	if files := testPartFiles(t, filepath.Join(dir, "doc-retry.parts")); len(files) == 0 {
		t.Fatal("completed sentence was not cached")
	}
	fail = false
	ep, err := Narrate(t.Context(), dir, "doc-retry", d, synth, nil)
	if err != nil {
		t.Fatal(err)
	}
	if calls["alpha"] != 1 {
		t.Fatalf("alpha was synthesized again: %v", calls)
	}
	if calls["beta"] != 2 || calls["gamma"] != 1 {
		t.Fatalf("resume calls = %v", calls)
	}
	if len(ep.Segments) != 3 || ep.Segments[0].ID != "s1" || ep.Segments[2].ID != "s3" {
		t.Fatalf("segments = %+v", ep.Segments)
	}
	if _, err := os.Stat(filepath.Join(dir, "doc-retry.parts")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cache not cleaned after success: %v", err)
	}
	if raw, err := os.ReadFile(ep.MediaPath); err != nil {
		t.Fatal(err)
	} else if wav := parseWAV(t, raw); len(wav.pcm) == 0 {
		t.Fatal("empty output")
	}
}

func TestNarrateRepairsCorruptCache(t *testing.T) {
	for _, tc := range []struct {
		name    string
		corrupt func(t *testing.T, path string)
	}{
		{name: "bad envelope", corrupt: func(t *testing.T, path string) {
			if err := os.WriteFile(path, []byte("broken cache"), 0o600); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "valid envelope with invalid mp3", corrupt: func(t *testing.T, path string) {
			if err := writeNarrationPart(path, []byte("not an mp3")); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "truncated envelope", corrupt: func(t *testing.T, path string) {
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, raw[:len(raw)/2], 0o600); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			d := narrateDoc("alpha", "beta")
			fail := true
			calls := map[string]int{}
			synth := func(ctx context.Context, text string) ([]byte, error) {
				calls[text]++
				if text == "beta" && fail {
					return nil, errors.New("stop")
				}
				return testMP3(1), nil
			}
			if _, err := Narrate(t.Context(), dir, "doc-corrupt", d, synth, nil); err == nil {
				t.Fatal("expected first run to fail")
			}
			files := testPartFiles(t, filepath.Join(dir, "doc-corrupt.parts"))
			if len(files) != 1 {
				t.Fatalf("cached files = %v", files)
			}
			tc.corrupt(t, files[0])
			fail = false
			ep, err := Narrate(t.Context(), dir, "doc-corrupt", d, synth, nil)
			if err != nil {
				t.Fatal(err)
			}
			if calls["alpha"] != 2 {
				t.Fatalf("corrupt cache was reused; calls = %v", calls)
			}
			if len(ep.Segments) != 2 {
				t.Fatalf("segments = %+v", ep.Segments)
			}
			if _, err := os.Stat(filepath.Join(dir, "doc-corrupt.parts")); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("cache not cleaned: %v", err)
			}
		})
	}
}

func TestNarrateCancelDoesNotPublishAndRetryResumes(t *testing.T) {
	dir := t.TempDir()
	d := narrateDoc("first", "second")
	ctx, cancel := context.WithCancel(t.Context())
	calls := map[string]int{}
	synth := func(c context.Context, text string) ([]byte, error) {
		calls[text]++
		if text == "second" && calls[text] == 1 {
			cancel()
			return nil, c.Err()
		}
		if err := c.Err(); err != nil {
			return nil, err
		}
		return testMP3(1), nil
	}
	_, err := Narrate(ctx, dir, "doc-cancel", d, synth, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "doc-cancel.wav")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("canceled run published output: %v", err)
	}
	if calls["first"] != 1 || calls["second"] != 1 {
		t.Fatalf("canceled calls = %v", calls)
	}
	ep, err := Narrate(t.Context(), dir, "doc-cancel", d, synth, nil)
	if err != nil {
		t.Fatal(err)
	}
	if calls["first"] != 1 {
		t.Fatalf("first sentence resynthesized after cancel: %v", calls)
	}
	if calls["second"] != 2 {
		t.Fatalf("second sentence calls = %v", calls)
	}
	const rate = 44100.0
	testNear(t, "second start", ep.Segments[1].Start, 1152/rate)
	testNear(t, "second end", ep.Segments[1].End, 2*1152/rate)

	preDir := t.TempDir()
	pre, preCancel := context.WithCancel(t.Context())
	preCancel()
	if _, err := Narrate(pre, preDir, "doc-pre", d, func(context.Context, string) ([]byte, error) {
		t.Fatal("synth should not run after cancellation")
		return nil, nil
	}, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("pre-canceled error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(preDir, "doc-pre.wav")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("pre-canceled run published output: %v", err)
	}
}

func TestNarrateErrorsDoNotPublish(t *testing.T) {
	t.Run("invalid synthesized audio", func(t *testing.T) {
		dir := t.TempDir()
		d := narrateDoc("bad")
		calls := 0
		synth := func(ctx context.Context, text string) ([]byte, error) {
			calls++
			if calls == 1 {
				return []byte("not mp3"), nil
			}
			return testMP3(1), nil
		}
		if _, err := Narrate(t.Context(), dir, "doc-bad", d, synth, nil); err == nil {
			t.Fatal("invalid MP3 was accepted")
		}
		if _, err := os.Stat(filepath.Join(dir, "doc-bad.wav")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("invalid audio published output: %v", err)
		}
		if files := testPartFiles(t, filepath.Join(dir, "doc-bad.parts")); len(files) != 0 {
			t.Fatalf("invalid audio was cached: %v", files)
		}
		if _, err := Narrate(t.Context(), dir, "doc-bad", d, synth, nil); err != nil {
			t.Fatal(err)
		}
		if calls != 2 {
			t.Fatalf("retry calls = %d, want 2", calls)
		}
	})
	t.Run("inconsistent sample rate", func(t *testing.T) {
		dir := t.TempDir()
		d := narrateDoc("first", "second")
		synth := func(ctx context.Context, text string) ([]byte, error) {
			if text == "first" {
				return testMP3(1), nil
			}
			return testMP3At48(1), nil
		}
		if _, err := Narrate(t.Context(), dir, "doc-rate", d, synth, nil); err == nil {
			t.Fatal("inconsistent sample rate was accepted")
		}
		if _, err := os.Stat(filepath.Join(dir, "doc-rate.wav")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("failed run published output: %v", err)
		}
	})
	t.Run("existing output stays until success", func(t *testing.T) {
		dir := t.TempDir()
		out := filepath.Join(dir, "doc-old.wav")
		old := []byte("previous complete audio")
		if err := os.WriteFile(out, old, 0o600); err != nil {
			t.Fatal(err)
		}
		d := narrateDoc("first", "second")
		synth := func(ctx context.Context, text string) ([]byte, error) {
			if text == "second" {
				return nil, errors.New("failed")
			}
			return testMP3(1), nil
		}
		if _, err := Narrate(t.Context(), dir, "doc-old", d, synth, nil); err == nil {
			t.Fatal("expected failure")
		}
		got, err := os.ReadFile(out)
		if err != nil || !bytes.Equal(got, old) {
			t.Fatalf("existing output changed: %q %v", got, err)
		}
	})
	t.Run("empty document and blank sentence", func(t *testing.T) {
		dir := t.TempDir()
		if _, err := Narrate(t.Context(), dir, "doc-empty", document.Document{Title: "Empty"}, func(context.Context, string) ([]byte, error) {
			return testMP3(1), nil
		}, nil); err == nil {
			t.Fatal("empty document was accepted")
		}
		if _, err := Narrate(t.Context(), dir, "doc-blank", narrateDoc("   "), func(context.Context, string) ([]byte, error) {
			return testMP3(1), nil
		}, nil); err == nil {
			t.Fatal("blank sentence was accepted")
		}
		if entries, _ := os.ReadDir(dir); len(entries) != 0 {
			t.Fatalf("failed validation left files: %+v", entries)
		}
	})
}

func testEdgeMonoFrame() []byte {
	// MPEG-2 Layer III, 48 kbps, 24 kHz mono, no CRC: 144 bytes, 576 samples.
	b := make([]byte, 144)
	b[0], b[1], b[2], b[3] = 0xFF, 0xF3, 0x64, 0xC0
	return b
}

func TestNarrateEdgeFormatMPEG2Mono(t *testing.T) {
	dir := t.TempDir()
	d := narrateDoc("first edge sentence", "second edge sentence")
	frames := map[string]int{
		"first edge sentence":  3,
		"second edge sentence": 5,
	}
	synth := func(ctx context.Context, text string) ([]byte, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return bytes.Repeat(testEdgeMonoFrame(), frames[text]), nil
	}
	ep, err := Narrate(t.Context(), dir, "doc-edge", d, synth, nil)
	if err != nil {
		t.Fatal(err)
	}
	const (
		rate            = 24000.0
		samplesPerFrame = 576
	)
	firstFrames := frames["first edge sentence"]
	secondFrames := frames["second edge sentence"]
	firstEnd := float64(firstFrames*samplesPerFrame) / rate
	secondEnd := float64((firstFrames+secondFrames)*samplesPerFrame) / rate
	if len(ep.Segments) != 2 {
		t.Fatalf("segments = %+v", ep.Segments)
	}
	testNear(t, "first start", ep.Segments[0].Start, 0)
	testNear(t, "first end", ep.Segments[0].End, firstEnd)
	testNear(t, "second start", ep.Segments[1].Start, firstEnd)
	testNear(t, "second end", ep.Segments[1].End, secondEnd)

	raw, err := os.ReadFile(ep.MediaPath)
	if err != nil {
		t.Fatal(err)
	}
	wav := parseWAV(t, raw)
	if wav.sampleRate != 24000 || wav.channels != 2 || wav.bits != 16 || wav.byteRate != 96000 {
		t.Fatalf("Edge WAV format = %+v", wav)
	}
	wantFrames := (firstFrames + secondFrames) * samplesPerFrame
	if len(wav.pcm) != wantFrames*4 {
		t.Fatalf("PCM bytes = %d, want %d", len(wav.pcm), wantFrames*4)
	}
	// go-mp3 decodes mono MPEG-2 audio as 16-bit stereo PCM with the same frame count.
	firstPCM := decodeTestMP3(t, bytes.Repeat(testEdgeMonoFrame(), firstFrames))
	secondPCM := decodeTestMP3(t, bytes.Repeat(testEdgeMonoFrame(), secondFrames))
	if len(firstPCM) != firstFrames*samplesPerFrame*4 || len(secondPCM) != secondFrames*samplesPerFrame*4 {
		t.Fatalf("fixture decoded frames = %d, %d", len(firstPCM)/4, len(secondPCM)/4)
	}
	wantPCM := append(append([]byte{}, firstPCM...), secondPCM...)
	if !bytes.Equal(wav.pcm, wantPCM) {
		t.Fatal("Edge PCM bytes differ from decoded MPEG-2 mono frames")
	}
	if ep.MediaSize != int64(len(raw)) {
		t.Fatalf("media size = %d, file size = %d", ep.MediaSize, len(raw))
	}
}
