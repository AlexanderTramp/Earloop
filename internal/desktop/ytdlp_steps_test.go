package desktop

import "testing"

func TestExtractionProgressNamesTheStepAndOnlyRises(t *testing.T) {
	var got []string
	report := extractionReporter(func(text string) { got = append(got, text) })
	for _, line := range []string{
		"[youtube] Extracting URL: https://www.youtube.com/watch?v=x",
		"[youtube] x: Downloading webpage",
		"[youtube] Sleeping 0.75 seconds ...",
		"[youtube] x: Downloading tv samsung player API JSON",
		"[youtube] [jsc:deno] Solving JS challenges using deno",
		"[youtube] x: Downloading web player API JSON",
		"[info] x: Downloading subtitles: en",
		"[info] Writing video metadata as JSON to: /m/x.info.json",
	} {
		report(line)
	}
	want := []string{
		"正在读取视频信息 1/6 · 正在打开视频页面",
		"正在读取视频信息 2/6 · 正在读取播放信息",
		"正在读取视频信息 3/6 · 正在解析视频地址",
		"正在读取视频信息 3/6 · 正在读取播放信息",
		"正在读取视频信息 5/6 · 正在下载字幕",
		"正在读取视频信息 6/6 · 正在连接音频服务器",
	}
	if len(got) != len(want) {
		t.Fatalf("got %q", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%d: got %q, want %q", i, got[i], want[i])
		}
	}
}
