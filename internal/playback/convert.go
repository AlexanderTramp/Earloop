package playback

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"earloop/internal/subprocess"
)

// streamed lists the extensions Open plays with the app's own audio decoders,
// which decode AAC-LC but not HE-AAC (AAC with SBR, as many podcasts use).
var streamed = map[string]bool{".wav": true, ".mp3": true, ".m4a": true, ".aac": true}

// Streamed reports whether Open plays the file with the app's own audio
// decoders, as opposed to the system's video framework.
func Streamed(path string) bool { return streamed[strings.ToLower(filepath.Ext(path))] }

// ConvertAudio rewrites the sound of src as AAC-LC in an .m4a file at dst,
// which Open always plays: HE-AAC and other codecs the decoders lack become
// plain AAC. The sentence times stay valid, as the length does not change. A
// failed or cancelled conversion leaves nothing at dst.
func ConvertAudio(ctx context.Context, ffmpeg, src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(dst), ".audio-*.m4a")
	if err != nil {
		return err
	}
	part := temp.Name()
	defer os.Remove(part)
	if err := temp.Close(); err != nil {
		return err
	}
	out, err := subprocess.CommandContext(ctx, ffmpeg, "-y", "-loglevel", "error", "-i", src,
		"-vn", "-c:a", "aac", "-b:a", "96k", "-movflags", "+faststart", part).CombinedOutput()
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("ffmpeg 转换音频失败：" + lastLine(string(out)))
	}
	return os.Rename(part, dst)
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return lines[len(lines)-1]
}
