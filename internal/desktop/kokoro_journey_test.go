package desktop

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"earloop/internal/document"
	"earloop/internal/kokoro"
	"earloop/internal/speech"
	"earloop/internal/study"
	"earloop/internal/tools"
)

const (
	kokoroJourneyVoice   = "af_heart"
	kokoroJourneySpeaker = 3
)

func kokoroJourneyDocumentSamples(t *testing.T) []document.Document {
	t.Helper()
	raw := os.Getenv("EARLOOP_DOCUMENT_SAMPLES")
	if strings.TrimSpace(raw) == "" {
		t.Skip("EARLOOP_DOCUMENT_SAMPLES is not set")
	}
	var paths []string
	for _, line := range strings.Split(raw, "\n") {
		if path := strings.TrimSpace(line); path != "" {
			paths = append(paths, path)
		}
	}
	if len(paths) == 0 {
		t.Skip("EARLOOP_DOCUMENT_SAMPLES has no paths")
	}
	docs := make([]document.Document, 0, len(paths))
	for i, path := range paths {
		doc, err := document.Read(path)
		if err != nil {
			t.Fatalf("sample %d could not be parsed: %v", i+1, err)
		}
		if len(doc.Sentences) == 0 {
			t.Fatalf("sample %d has no sentences", i+1)
		}
		for j, sentence := range doc.Sentences {
			if strings.TrimSpace(sentence.Text) == "" {
				t.Fatalf("sample %d sentence %d is blank", i+1, j+1)
			}
		}
		docs = append(docs, doc)
	}
	return docs
}

func kokoroJourneyPart(doc document.Document, count int) document.Document {
	if count > len(doc.Sentences) {
		count = len(doc.Sentences)
	}
	out := doc
	out.Sentences = append([]document.Sentence(nil), doc.Sentences[:count]...)
	return out
}

func kokoroJourneyWAVDuration(t *testing.T, path string) float64 {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) < 44 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		t.Fatal("generated narration is not a RIFF WAVE file")
	}
	channels := int(binary.LittleEndian.Uint16(data[22:24]))
	sampleRate := int(binary.LittleEndian.Uint32(data[24:28]))
	bits := int(binary.LittleEndian.Uint16(data[34:36]))
	blockAlign := int(binary.LittleEndian.Uint16(data[32:34]))
	dataBytes := int(binary.LittleEndian.Uint32(data[40:44]))
	if channels != 2 || sampleRate != 24000 || bits != 16 || blockAlign != 4 {
		t.Fatalf("generated narration WAV format = channels %d, rate %d, bits %d, block %d",
			channels, sampleRate, bits, blockAlign)
	}
	if dataBytes <= 0 || dataBytes%blockAlign != 0 || dataBytes != len(data)-44 {
		t.Fatal("generated narration WAV header is invalid")
	}
	sound := false
	for i := 44; i+1 < len(data); i += 2 {
		if binary.LittleEndian.Uint16(data[i:i+2]) != 0 {
			sound = true
			break
		}
	}
	if !sound {
		t.Fatal("generated narration WAV is silent")
	}
	return float64(dataBytes/blockAlign) / float64(sampleRate)
}

func kokoroJourneyCheckEpisode(t *testing.T, id string, doc document.Document, ep study.Episode) {
	t.Helper()
	if ep.ID != id {
		t.Fatalf("episode ID = %q, want %q", ep.ID, id)
	}
	if len(ep.Segments) != len(doc.Sentences) {
		t.Fatalf("subtitle count = %d, want %d", len(ep.Segments), len(doc.Sentences))
	}
	previousEnd := 0.0
	for i, segment := range ep.Segments {
		want := doc.Sentences[i]
		if segment.ID != want.ID {
			t.Fatalf("subtitle %d ID = %q, want %q", i+1, segment.ID, want.ID)
		}
		if segment.Text != want.Text {
			t.Fatalf("subtitle %d text does not match the source sentence", i+1)
		}
		if math.IsNaN(segment.Start) || math.IsNaN(segment.End) || math.IsInf(segment.Start, 0) || math.IsInf(segment.End, 0) ||
			segment.Start < 0 || segment.End <= segment.Start {
			t.Fatalf("subtitle %d has invalid timing", i+1)
		}
		if i == 0 {
			if math.Abs(segment.Start) > 1e-9 {
				t.Fatalf("first subtitle starts at %.6f, want 0", segment.Start)
			}
		} else if math.Abs(segment.Start-previousEnd) > 1e-6 {
			t.Fatalf("subtitle %d starts at %.6f, previous ended at %.6f", i+1, segment.Start, previousEnd)
		}
		previousEnd = segment.End
	}
	duration := kokoroJourneyWAVDuration(t, ep.MediaPath)
	if math.Abs(duration-previousEnd) > 1e-6 {
		t.Fatalf("WAV duration %.6f does not match last subtitle end %.6f", duration, previousEnd)
	}
}

func TestKokoroJourneyRealSamples(t *testing.T) {
	libraryPath := strings.TrimSpace(os.Getenv("EARLOOP_KOKORO_LIB"))
	modelPath := strings.TrimSpace(os.Getenv("EARLOOP_KOKORO_MODEL"))
	if libraryPath == "" || modelPath == "" {
		t.Skip("EARLOOP_KOKORO_LIB and EARLOOP_KOKORO_MODEL are not set")
	}
	docs := kokoroJourneyDocumentSamples(t)

	engine, err := kokoro.New(libraryPath, modelPath)
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	synth := func(ctx context.Context, text string) ([]int16, error) {
		return engine.Synthesize(ctx, text, kokoroJourneySpeaker)
	}

	dir := t.TempDir()
	for i, doc := range docs {
		t.Run(fmt.Sprintf("sample-%d", i+1), func(t *testing.T) {
			id := fmt.Sprintf("kokoro-sample-%d", i+1)
			part := kokoroJourneyPart(doc, 2)
			ep, err := speech.NarrateOffline(context.Background(), dir, id, part, kokoroJourneyVoice, synth, nil)
			if err != nil {
				t.Fatal(err)
			}
			kokoroJourneyCheckEpisode(t, id, part, ep)
		})
	}

	if strings.TrimSpace(os.Getenv("EARLOOP_KOKORO_FULL")) == "1" {
		doc := docs[0]
		if len(doc.Sentences) != 559 {
			t.Fatalf("first sample has %d sentences, want 559", len(doc.Sentences))
		}
		started := time.Now()
		progress := func(done, total int) {
			if done > 0 && done%100 == 0 {
				t.Logf("kokoro full progress: %d/%d sentences", done, total)
			}
		}
		ep, err := speech.NarrateOffline(context.Background(), dir, "kokoro-full", doc, kokoroJourneyVoice, synth, progress)
		if err != nil {
			t.Fatal(err)
		}
		kokoroJourneyCheckEpisode(t, "kokoro-full", doc, ep)
		t.Logf("kokoro full finished: %d sentences, %.2f seconds audio, %.2f seconds elapsed",
			len(ep.Segments), ep.Segments[len(ep.Segments)-1].End, time.Since(started).Seconds())
	}

	t.Run("cancel-resume", func(t *testing.T) {
		part := kokoroJourneyPart(docs[0], 2)
		resumeDir := t.TempDir()
		const id = "kokoro-cancel-resume"
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		firstRun := true
		firstChunk := ""
		firstCalls := 0
		resumedCalls := map[string]int{}
		chooseSynth := func(c context.Context, text string) ([]int16, error) {
			if firstRun {
				if firstCalls > 0 {
					cancel()
					return nil, c.Err()
				}
				firstCalls++
				firstChunk = text
				return synth(c, text)
			}
			resumedCalls[text]++
			return synth(c, text)
		}
		if _, err := speech.NarrateOffline(ctx, resumeDir, id, part, kokoroJourneyVoice, chooseSynth, nil); !errors.Is(err, context.Canceled) {
			t.Fatalf("cancel error = %v, want context.Canceled", err)
		}
		if firstCalls != 1 {
			t.Fatalf("first run synthesized %d chunks before cancel, want 1", firstCalls)
		}
		if _, err := os.Stat(filepath.Join(resumeDir, id+".wav")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("canceled run published output: %v", err)
		}
		firstRun = false
		ep, err := speech.NarrateOffline(context.Background(), resumeDir, id, part, kokoroJourneyVoice, chooseSynth, nil)
		if err != nil {
			t.Fatal(err)
		}
		if firstChunk == "" {
			t.Fatal("first chunk was not synthesized before cancel")
		}
		if resumedCalls[firstChunk] != 0 {
			t.Fatal("resumed run resynthesized the cached first chunk")
		}
		if len(resumedCalls) == 0 {
			t.Fatal("resumed run synthesized no remaining chunks")
		}
		kokoroJourneyCheckEpisode(t, id, part, ep)
		if _, err := os.Stat(filepath.Join(resumeDir, id+".parts")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("parts cache was not cleaned after success: %v", err)
		}
	})
}

type kokoroTestTransport func(*http.Request) (*http.Response, error)

func (f kokoroTestTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestKokoroStartupAndNarrate(t *testing.T) {
	kokoroArchive := strings.TrimSpace(os.Getenv("EARLOOP_KOKORO_ARCHIVE"))
	sherpaArchive := strings.TrimSpace(os.Getenv("EARLOOP_SHERPA_ARCHIVE"))
	if kokoroArchive == "" || sherpaArchive == "" {
		t.Skip("EARLOOP_KOKORO_ARCHIVE and EARLOOP_SHERPA_ARCHIVE are not set")
	}
	for i, path := range []string{kokoroArchive, sherpaArchive} {
		if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
			t.Fatalf("archive %d is not a readable file: %v", i+1, err)
		}
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/model.tar.bz2", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, kokoroArchive)
	})
	mux.HandleFunc("/lib.tar.bz2", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, sherpaArchive)
	})
	srv := httptest.NewServer(mux)
	var requests atomic.Int32
	var disabled atomic.Bool
	closed := false
	closeServer := func() {
		if closed {
			return
		}
		closed = true
		disabled.Store(true)
		srv.Close()
	}
	t.Cleanup(closeServer)
	base := srv.Client().Transport
	if base == nil {
		base = http.DefaultTransport
	}
	localHost := strings.TrimPrefix(srv.URL, "http://")
	client := srv.Client()
	client.Transport = kokoroTestTransport(func(req *http.Request) (*http.Response, error) {
		requests.Add(1)
		if disabled.Load() {
			return nil, errors.New("network disabled")
		}
		if req.URL.Scheme != "http" || req.URL.Host != localHost {
			return nil, errors.New("network denied")
		}
		return base.RoundTrip(req)
	})

	a, id, doc := newNarrationApp(t, "Kokoro startup narration", []string{
		"The first short sentence is read locally.",
		"The second short sentence closes it.",
	})
	a.prefs = defaultPreferences
	if narrationVoiceChoice(a.prefs.NarrationVoice) == "edge" {
		t.Fatal("default preferences must not select the online voice")
	}
	a.tools = tools.NewManager(t.TempDir())
	a.tools.HTTP = client
	kokoroAsset, ok := a.tools.Assets[tools.KokoroModel]
	if !ok {
		t.Fatal("Kokoro asset is missing")
	}
	sherpaAsset, ok := a.tools.Assets[tools.SherpaRuntime]
	if !ok {
		t.Skip("sherpa runtime asset is not available on this platform")
	}
	kokoroAsset.URLs = []string{srv.URL + "/model.tar.bz2"}
	sherpaAsset.URLs = []string{srv.URL + "/lib.tar.bz2"}
	a.tools.Assets = map[string]tools.Asset{
		tools.KokoroModel:   kokoroAsset,
		tools.SherpaRuntime: sherpaAsset,
	}

	a.prepareStartupComponents()
	if a.components.busy {
		t.Fatal("startup component preparation did not finish")
	}
	for _, step := range a.components.steps {
		if !step.ready || step.err != nil {
			t.Fatalf("startup component %s is not ready: %+v", step.name, step)
		}
	}
	modelPath, ok := a.tools.Find(tools.KokoroModel)
	if !ok || !a.tools.Managed(tools.KokoroModel) {
		t.Fatalf("Kokoro model was not installed under the temporary tools directory: %q %v", modelPath, ok)
	}
	libraryPath, ok := a.tools.Find(tools.SherpaRuntime)
	if !ok || !a.tools.Managed(tools.SherpaRuntime) {
		t.Fatalf("sherpa runtime was not installed under the temporary tools directory: %q %v", libraryPath, ok)
	}
	installedRequests := requests.Load()
	if installedRequests < 2 {
		t.Fatalf("installation requests = %d, want both archives", installedRequests)
	}

	closeServer()
	a.components = componentSetup{}
	a.prepareStartupComponents()
	if a.components.busy || requests.Load() != installedRequests {
		t.Fatalf("second initialization downloaded again: busy=%v requests=%d want %d",
			a.components.busy, requests.Load(), installedRequests)
	}
	for _, step := range a.components.steps {
		if !step.ready || step.err != nil {
			t.Fatalf("second initialization did not find %s ready: %+v", step.name, step)
		}
	}

	edgeCalls := 0
	a.narration.narrate = func(context.Context, string, string, document.Document, func(context.Context, string) ([]byte, error), func(int, int)) (study.Episode, error) {
		edgeCalls++
		return study.Episode{}, errors.New("online narration must not run")
	}
	a.startNarration(id, doc)
	if edgeCalls != 0 {
		t.Fatalf("local narration fell back to the online path %d times", edgeCalls)
	}
	if requests.Load() != installedRequests {
		t.Fatalf("narration used the network: requests=%d want %d", requests.Load(), installedRequests)
	}
	if _, _, running, failure := a.narrationStatus(id); running || failure != "" {
		t.Fatalf("narration did not finish cleanly: running=%v failure=%q", running, failure)
	}
	if a.taskCount() != 0 {
		t.Fatalf("finished narration left %d tasks", a.taskCount())
	}
	item, ok := a.itemByID(id)
	if !ok || item.Episode.ID != id || item.Episode.Source != "文档 · 合成朗读" {
		t.Fatalf("narration result is missing from the app queue: ok=%v item=%+v", ok, item.Episode)
	}
	wantMedia := filepath.Join(a.dataDir, "media", id+".wav")
	if item.Episode.MediaPath != wantMedia {
		t.Fatalf("narration media path = %q, want %q", item.Episode.MediaPath, wantMedia)
	}
	kokoroJourneyCheckEpisode(t, id, doc, item.Episode)

	saved, ok, err := a.store.Episode(id)
	if err != nil {
		t.Fatal(err)
	}
	if !ok || saved.ID != id || saved.MediaPath != wantMedia {
		t.Fatalf("saved episode = ok %v, %+v", ok, saved)
	}
	kokoroJourneyCheckEpisode(t, id, doc, saved)
}
