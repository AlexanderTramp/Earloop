package desktop

import (
	"fmt"
	"strings"
	"sync"
)

// extractionSteps is how many of the steps below a video's details are read in.
const extractionSteps = 6

// extractionStep names what yt-dlp is doing for one line it printed while it
// reads a video's details, and which of extractionSteps that is; it returns
// "" for a line that is not a step. The learner hears these in place of a
// silent "getting video and subtitles" that lasts several seconds.
func extractionStep(line string) (text string, step int) {
	switch {
	case strings.Contains(line, "Downloading webpage"):
		return "正在打开视频页面", 1
	case strings.Contains(line, "player API JSON"), strings.Contains(line, "client config"), strings.Contains(line, "Downloading player "):
		return "正在读取播放信息", 2
	case strings.Contains(line, "Solving JS challenges"):
		return "正在解析视频地址", 3
	case strings.Contains(line, "m3u8 information"):
		return "正在读取格式列表", 4
	case strings.Contains(line, "Downloading subtitles"):
		return "正在下载字幕", 5
	case strings.Contains(line, "Writing video metadata"):
		// Saving the details takes no time; what follows is the wait for the
		// media server to start sending the audio.
		return "正在连接音频服务器", 6
	}
	return "", 0
}

// extractionReporter turns the lines yt-dlp prints into "正在读取视频信息 n/6 ·
// step" progress. A step never goes back, so the count only rises.
func extractionReporter(report func(string)) func(string) {
	var mu sync.Mutex // yt-dlp's output arrives from more than one goroutine
	reached := 0
	return func(line string) {
		text, step := extractionStep(line)
		if text == "" {
			return
		}
		mu.Lock()
		reached = max(reached, step)
		n := reached
		mu.Unlock()
		report(fmt.Sprintf("正在读取视频信息 %d/%d · %s", n, extractionSteps, text))
	}
}
