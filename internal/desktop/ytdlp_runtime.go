package desktop

import (
	"context"

	"earloop/internal/source"
	"earloop/internal/tools"
)

// youtubeRuntime returns the JavaScript engine yt-dlp needs for a YouTube video,
// downloading it the first time. YouTube hides the formats of a video until a
// script it sends is solved; a desktop app started from the Finder or the Start
// menu does not see the engine a developer installed in a shell, so the app
// brings its own. Other sites, and platforms without a build of the engine,
// need none: the result is empty.
func (a *app) youtubeRuntime(ctx context.Context, report func(string), video source.Video) (string, error) {
	if !video.IsYouTube() {
		return "", nil
	}
	if _, ok := a.toolbox().Assets[tools.Bun]; !ok {
		return "", nil
	}
	return a.ensureTool(ctx, report, tools.Bun)
}
