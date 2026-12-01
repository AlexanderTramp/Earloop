package playback

import (
	"bytes"
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAudioIsReadyWithoutVideoFrames(t *testing.T) {
	// One second of silent PCM exercises the actual streamed decoder without
	// opening an output device or recording the user's microphone.
	var b bytes.Buffer
	b.WriteString("RIFF")
	binary.Write(&b, binary.LittleEndian, uint32(36+16000))
	b.WriteString("WAVEfmt ")
	for _, v := range []any{uint32(16), uint16(1), uint16(1), uint32(8000), uint32(16000), uint16(2), uint16(16)} {
		binary.Write(&b, binary.LittleEndian, v)
	}
	b.WriteString("data")
	binary.Write(&b, binary.LittleEndian, uint32(16000))
	b.Write(make([]byte, 16000))
	path := filepath.Join(t.TempDir(), "speech.wav")
	if err := os.WriteFile(path, b.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	p, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if !p.Ready() || p.Video() != nil || p.Duration() != time.Second || p.Playing() {
		t.Fatal("invalid audio transport")
	}
	p.SetRate(.75)
	if !p.sound.PreservesPitch() || p.sound.Speed() != .75 {
		t.Fatal("speed changed pitch semantics")
	}
	p.Seek(500 * time.Millisecond)
	if got := p.Position(); got < 450*time.Millisecond || got > 550*time.Millisecond {
		t.Fatalf("seek: %v", got)
	}
}

func TestStreamedFormats(t *testing.T) {
	for path, want := range map[string]bool{"a.m4a": true, "a.MP3": true, "a.wav": true, "a.aac": true, "a.mp4": false, "a.mov": false} {
		if Streamed(path) != want {
			t.Errorf("Streamed(%q) = %v", path, !want)
		}
	}
}

func TestConvertAudioKeepsNothingOnFailure(t *testing.T) {
	dir := t.TempDir()
	ffmpeg := filepath.Join(dir, "ffmpeg")
	script := "#!/bin/sh\nfor last; do :; done\necho partial > \"$last\"\necho 'Invalid data found' >&2\nexit 1\n"
	if err := os.WriteFile(ffmpeg, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(dir, "out", "a.m4a")
	err := ConvertAudio(context.Background(), ffmpeg, "in.m4a", dst)
	if err == nil || !strings.Contains(err.Error(), "Invalid data found") {
		t.Fatalf("a failed conversion must say why: %v", err)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "out", "*")); len(left) != 0 {
		t.Fatalf("nothing may be left behind: %v", left)
	}
}

func TestConvertAudioWritesTheCopyOnSuccess(t *testing.T) {
	dir := t.TempDir()
	ffmpeg := filepath.Join(dir, "ffmpeg")
	script := "#!/bin/sh\nfor last; do :; done\necho converted > \"$last\"\n"
	if err := os.WriteFile(ffmpeg, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(dir, "out", "a.m4a")
	if err := ConvertAudio(context.Background(), ffmpeg, "in.m4a", dst); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(dst); err != nil || string(data) != "converted\n" {
		t.Fatalf("copy %q, %v", data, err)
	}
}
