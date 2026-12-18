package desktop

import (
	"context"
	"path/filepath"

	"earloop/internal/ocr"
	"earloop/internal/tools"
)

// extractHardSubtitles runs cross-platform RapidOCR over sampled bottom-band
// frames to extract burned-in English subtitles (and matched Chinese lines)
// from Douyin short videos.
func (a *app) extractHardSubtitles(ctx context.Context, report func(string), media string) (subtitles, error) {
	if _, ok := a.toolbox().Assets[tools.RapidOCR]; !ok {
		return subtitles{}, ocr.ErrNoHardSubtitles
	}
	ffmpeg, err := a.ensureTool(ctx, report, tools.FFmpeg)
	if err != nil {
		return subtitles{}, err
	}
	rapidOCR, err := a.ensureTool(ctx, report, tools.RapidOCR)
	if err != nil {
		return subtitles{}, err
	}
	var modelsDir string
	for _, asset := range []string{tools.RapidOCRDet, tools.RapidOCRRec, tools.RapidOCRCls, tools.RapidOCRKeys} {
		p, err := a.ensureTool(ctx, report, asset)
		if err != nil {
			return subtitles{}, err
		}
		if modelsDir == "" {
			modelsDir = filepath.Dir(p)
		}
	}
	res, err := (ocr.Engine{
		FFmpeg:    ffmpeg,
		RapidOCR:  rapidOCR,
		ModelsDir: modelsDir,
		FPS:       2,
	}).Extract(ctx, media, report)
	if err != nil {
		return subtitles{}, err
	}
	return subtitles{
		data:         res.SRT,
		origin:       subtitleHardOCR,
		translations: res.Translations,
		highlights:   res.Highlights,
	}, nil
}
