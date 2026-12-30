package speech

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"earloop/internal/document"
)

// narrateDoc is a document with one sentence per given text, in order.
func narrateDoc(sentences ...string) document.Document {
	d := document.Document{Title: "Narrated lesson", FileHash: "file-hash", BodyHash: "body-hash"}
	for i, text := range sentences {
		d.Sentences = append(d.Sentences, document.Sentence{ID: fmt.Sprintf("s%d", i+1), Text: text})
	}
	return d
}

// parsedWAV is the header and PCM payload of a narration WAV file.
type parsedWAV struct {
	channels   int
	sampleRate int
	bits       int
	blockAlign int
	byteRate   uint32
	pcm        []byte
}

// parseWAV reads a narration WAV file and checks its header against its
// payload, so a malformed header fails the test that produced it.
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

// testNear fails unless got and want agree to within float rounding.
func testNear(t *testing.T, name string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-12 {
		t.Fatalf("%s = %v, want %v", name, got, want)
	}
}

// testPartFiles lists the files in a narration parts cache, if it exists.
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

func TestNarrateOfflineExactTimelineAndStereoWAV(t *testing.T) {
	dir := t.TempDir()
	d := narrateDoc("First offline sentence.", "Second offline sentence.")
	first := []int16{100, -200, 300, 0}
	second := []int16{-1, 2, 3, 4, 5}
	audio := map[string][]int16{
		"First offline sentence.":  first,
		"Second offline sentence.": second,
	}
	calls := map[string]int{}
	synth := func(ctx context.Context, text string) ([]int16, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		calls[text]++
		return append([]int16(nil), audio[text]...), nil
	}
	var events [][2]int
	ep, err := NarrateOffline(t.Context(), dir, "doc-offline-one", d, "af_heart", synth, func(done, total int) {
		events = append(events, [2]int{done, total})
	})
	if err != nil {
		t.Fatal(err)
	}
	if ep.ID != "doc-offline-one" || ep.Title != d.Title || ep.Source != narrationSource {
		t.Fatalf("episode = %+v", ep)
	}
	if ep.MediaPath != filepath.Join(dir, "doc-offline-one.wav") {
		t.Fatalf("media path = %q", ep.MediaPath)
	}
	if calls["First offline sentence."] != 1 || calls["Second offline sentence."] != 1 {
		t.Fatalf("synth calls = %v", calls)
	}
	const rate = 24000.0
	firstEnd := float64(len(first)) / rate
	secondEnd := float64(len(first)+len(second)) / rate
	if len(ep.Segments) != 2 {
		t.Fatalf("segments = %+v", ep.Segments)
	}
	if ep.Segments[0].ID != "s1" || ep.Segments[0].Text != d.Sentences[0].Text ||
		ep.Segments[1].ID != "s2" || ep.Segments[1].Text != d.Sentences[1].Text {
		t.Fatalf("segment identity = %+v", ep.Segments)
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
	if wav.sampleRate != offlineSampleRate || wav.channels != 2 || wav.bits != 16 || wav.byteRate != offlineSampleRate*4 {
		t.Fatalf("offline WAV format = %+v", wav)
	}
	all := append(append([]int16{}, first...), second...)
	if len(wav.pcm) != len(all)*4 {
		t.Fatalf("PCM bytes = %d, want %d", len(wav.pcm), len(all)*4)
	}
	for i, sample := range all {
		offset := i * 4
		left := int16(binary.LittleEndian.Uint16(wav.pcm[offset : offset+2]))
		right := int16(binary.LittleEndian.Uint16(wav.pcm[offset+2 : offset+4]))
		if left != sample || right != sample {
			t.Fatalf("frame %d = (%d, %d), want (%d, %d)", i, left, right, sample, sample)
		}
	}
	wantEvents := [][2]int{{0, 2}, {1, 2}, {2, 2}}
	if len(events) != len(wantEvents) {
		t.Fatalf("progress events = %v, want %v", events, wantEvents)
	}
	for i := range wantEvents {
		if events[i] != wantEvents[i] {
			t.Fatalf("progress events = %v, want %v", events, wantEvents)
		}
	}
	if ep.MediaSize != int64(len(raw)) || ep.MediaModified == 0 || ep.TranscriptVersion == "" {
		t.Fatalf("episode metadata = %+v", ep)
	}
	if _, err := os.Stat(filepath.Join(dir, "doc-offline-one.parts")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cache not cleaned: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "doc-offline-one.wav" {
		t.Fatalf("output directory has leftovers: %+v", entries)
	}
}

func TestNarrateOfflineSplitsLongSentences(t *testing.T) {
	for _, tc := range []struct {
		name string
		text string
	}{
		{name: "english punctuation", text: strings.Repeat("This is a long Kokoro sentence that must be split. ", 12)},
		{name: "chinese without punctuation", text: strings.Repeat("这是一个很长的离线朗读句子没有标点", 30)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			var chunks []string
			synth := func(ctx context.Context, text string) ([]int16, error) {
				if err := ctx.Err(); err != nil {
					return nil, err
				}
				chunks = append(chunks, text)
				return make([]int16, 50), nil
			}
			ep, err := NarrateOffline(t.Context(), dir, "doc-offline-long", narrateDoc(tc.text), "af_heart", synth, nil)
			if err != nil {
				t.Fatal(err)
			}
			if len(chunks) < 2 {
				t.Fatalf("long sentence was not split: %d chunks", len(chunks))
			}
			var joined strings.Builder
			for i, chunk := range chunks {
				if chunk == "" || !utf8.ValidString(chunk) {
					t.Fatalf("chunk %d is empty or invalid UTF-8", i)
				}
				if n := len([]rune(chunk)); n > offlineMaxSpeechRunes {
					t.Fatalf("chunk %d has %d runes, limit %d", i, n, offlineMaxSpeechRunes)
				}
				joined.WriteString(chunk)
			}
			if joined.String() != tc.text {
				t.Fatal("chunks do not reconstruct the long sentence")
			}
			if len(ep.Segments) != 1 {
				t.Fatalf("segments = %+v", ep.Segments)
			}
			wantEnd := float64(len(chunks)*50) / offlineSampleRate
			testNear(t, "long end", ep.Segments[0].Start, 0)
			testNear(t, "long end", ep.Segments[0].End, wantEnd)
			raw, err := os.ReadFile(ep.MediaPath)
			if err != nil {
				t.Fatal(err)
			}
			wav := parseWAV(t, raw)
			if len(wav.pcm) != len(chunks)*50*4 {
				t.Fatalf("PCM bytes = %d, want %d", len(wav.pcm), len(chunks)*50*4)
			}
		})
	}
}

func TestNarrateOfflineCacheIsolationAndRetry(t *testing.T) {
	if narrationOfflineModel != "kokoro-int8-multi-lang-v1_0" {
		t.Fatalf("offline model = %q", narrationOfflineModel)
	}
	if OfflinePartKey("voice-a", "alpha") == OfflinePartKey("voice-b", "alpha") {
		t.Fatal("offline cache key ignores the voice")
	}
	dir := t.TempDir()
	d := narrateDoc("alpha", "beta")
	fail := true
	calls := map[string]map[string]int{}
	voiceSynth := func(voice string) func(context.Context, string) ([]int16, error) {
		calls[voice] = map[string]int{}
		return func(ctx context.Context, text string) ([]int16, error) {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			calls[voice][text]++
			if text == "beta" && fail {
				return nil, errors.New("offline stop")
			}
			out := make([]int16, len(text)*10)
			for i := range out {
				out[i] = int16(i + len(voice))
			}
			return out, nil
		}
	}
	synthA := voiceSynth("voice-a")
	synthB := voiceSynth("voice-b")
	if _, err := NarrateOffline(t.Context(), dir, "doc-offline-iso", d, "voice-a", synthA, nil); err == nil {
		t.Fatal("expected voice-a first run to fail")
	}
	if calls["voice-a"]["alpha"] != 1 || calls["voice-a"]["beta"] != 1 {
		t.Fatalf("voice-a first calls = %v", calls["voice-a"])
	}
	if _, err := os.Stat(filepath.Join(dir, "doc-offline-iso.wav")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed run published output: %v", err)
	}
	if _, err := NarrateOffline(t.Context(), dir, "doc-offline-iso", d, "voice-b", synthB, nil); err == nil {
		t.Fatal("expected voice-b first run to fail")
	}
	if calls["voice-b"]["alpha"] != 1 {
		t.Fatalf("voice-b reused voice-a cache: %v", calls["voice-b"])
	}
	if _, err := NarrateOffline(t.Context(), dir, "doc-offline-iso", d, "voice-b", synthB, nil); err == nil {
		t.Fatal("expected voice-b second run to fail")
	}
	if calls["voice-b"]["alpha"] != 1 {
		t.Fatalf("voice-b resynthesized cached alpha: %v", calls["voice-b"])
	}
	fail = false
	ep, err := NarrateOffline(t.Context(), dir, "doc-offline-iso", d, "voice-a", synthA, nil)
	if err != nil {
		t.Fatal(err)
	}
	if calls["voice-a"]["alpha"] != 1 {
		t.Fatalf("voice-a resynthesized cached alpha: %v", calls["voice-a"])
	}
	if calls["voice-a"]["beta"] != 2 {
		t.Fatalf("voice-a retry calls = %v", calls["voice-a"])
	}
	if len(ep.Segments) != 2 {
		t.Fatalf("segments = %+v", ep.Segments)
	}
	if _, err := os.Stat(filepath.Join(dir, "doc-offline-iso.parts")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cache not cleaned after success: %v", err)
	}
}

func TestNarrateOfflineCancelResumes(t *testing.T) {
	dir := t.TempDir()
	d := narrateDoc("first", "second")
	ctx, cancel := context.WithCancel(t.Context())
	calls := map[string]int{}
	synth := func(c context.Context, text string) ([]int16, error) {
		calls[text]++
		if text == "second" && calls[text] == 1 {
			cancel()
			return nil, c.Err()
		}
		if err := c.Err(); err != nil {
			return nil, err
		}
		return []int16{1, 2, 3, 4}, nil
	}
	if _, err := NarrateOffline(ctx, dir, "doc-offline-cancel", d, "voice-a", synth, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "doc-offline-cancel.wav")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("canceled run published output: %v", err)
	}
	ep, err := NarrateOffline(t.Context(), dir, "doc-offline-cancel", d, "voice-a", synth, nil)
	if err != nil {
		t.Fatal(err)
	}
	if calls["first"] != 1 {
		t.Fatalf("first sentence resynthesized after cancel: %v", calls)
	}
	if calls["second"] != 2 {
		t.Fatalf("second sentence calls = %v", calls)
	}
	const rate = 24000.0
	testNear(t, "second start", ep.Segments[1].Start, 4/rate)
	testNear(t, "second end", ep.Segments[1].End, 8/rate)
}

func TestNarrateOfflineRepairsCorruptCacheAndRejectsEmpty(t *testing.T) {
	dir := t.TempDir()
	d := narrateDoc("alpha", "beta")
	fail := true
	calls := map[string]int{}
	synth := func(ctx context.Context, text string) ([]int16, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		calls[text]++
		if text == "beta" && fail {
			return nil, errors.New("offline stop")
		}
		return []int16{1, 2, 3}, nil
	}
	if _, err := NarrateOffline(t.Context(), dir, "doc-offline-corrupt", d, "voice-a", synth, nil); err == nil {
		t.Fatal("expected first run to fail")
	}
	cachePath := filepath.Join(dir, "doc-offline-corrupt.parts", OfflinePartKey("voice-a", "alpha")+".part")
	if err := os.WriteFile(cachePath, []byte("broken cache"), 0o600); err != nil {
		t.Fatal(err)
	}
	fail = false
	ep, err := NarrateOffline(t.Context(), dir, "doc-offline-corrupt", d, "voice-a", synth, nil)
	if err != nil {
		t.Fatal(err)
	}
	if calls["alpha"] != 2 {
		t.Fatalf("corrupt cache was reused: %v", calls)
	}
	if len(ep.Segments) != 2 {
		t.Fatalf("segments = %+v", ep.Segments)
	}

	emptyDir := t.TempDir()
	emptyDoc := narrateDoc("empty")
	emptySynth := func(ctx context.Context, text string) ([]int16, error) {
		return nil, nil
	}
	if _, err := NarrateOffline(t.Context(), emptyDir, "doc-offline-empty", emptyDoc, "voice-a", emptySynth, nil); err == nil {
		t.Fatal("empty PCM was accepted")
	}
	if _, err := os.Stat(filepath.Join(emptyDir, "doc-offline-empty.wav")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("empty PCM published output: %v", err)
	}
	if files := testPartFiles(t, filepath.Join(emptyDir, "doc-offline-empty.parts")); len(files) != 0 {
		t.Fatalf("empty PCM was cached: %v", files)
	}
	if _, err := NarrateOffline(t.Context(), emptyDir, "doc-offline-nil", emptyDoc, "voice-a", nil, nil); err == nil {
		t.Fatal("nil offline synth was accepted")
	}
}

// TestNarrateOfflineDoesNotReuseLegacyCache plants a part written by the
// retired online narration, under the offline key but with the old cache
// magic, and checks that it is discarded instead of decoded as PCM. A
// learner upgrading from that version keeps such parts on disk until the
// next successful narration removes the cache.
func TestNarrateOfflineDoesNotReuseLegacyCache(t *testing.T) {
	dir := t.TempDir()
	d := narrateDoc("alpha", "beta")
	partsDir := filepath.Join(dir, "doc-offline-legacy.parts")
	if err := os.MkdirAll(partsDir, 0o700); err != nil {
		t.Fatal(err)
	}
	legacy := filepath.Join(partsDir, OfflinePartKey("voice-a", "alpha")+".part")
	if err := writeNarrationPartWithMagic(legacy, "earloop-narrate-v1\n", []byte("legacy online audio")); err != nil {
		t.Fatal(err)
	}
	calls := map[string]int{}
	synth := func(ctx context.Context, text string) ([]int16, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		calls[text]++
		return []int16{1, 2, 3}, nil
	}
	ep, err := NarrateOffline(t.Context(), dir, "doc-offline-legacy", d, "voice-a", synth, nil)
	if err != nil {
		t.Fatal(err)
	}
	if calls["alpha"] != 1 || calls["beta"] != 1 {
		t.Fatalf("offline run reused the legacy cache: %v", calls)
	}
	if len(ep.Segments) != 2 {
		t.Fatalf("segments = %+v", ep.Segments)
	}
	if _, err := os.Stat(partsDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("legacy cache not cleaned after success: %v", err)
	}
}
