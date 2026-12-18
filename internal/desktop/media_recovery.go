package desktop

import (
	"context"
	"path/filepath"

	"earloop/internal/source"
	"earloop/internal/study"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// mediaState says whether the media file of the open episode can be played.
type mediaState int

const (
	mediaUsable   mediaState = iota
	mediaMissing             // moved, deleted, or on a drive that is not there
	mediaReplaced            // a file with another size or date stands in its place
)

// mediaRelink points an episode at a media file again. The transcript, the
// progress, the answers and the bookmarks stay as they were.
type mediaRelink struct {
	episodeID string
	file      fingerprint
}

// mediaProblemCard takes the place of the video when the episode's media
// cannot be played, and offers the ways out.
func (a *app) mediaProblemCard(c *ui.Context) {
	ep := a.item().Episode
	heading, text := "找不到这一集的媒体文件", "文件被移动或删除了。字幕、学习进度和收藏都还在，重新找回文件就能接着学。"
	if a.media == mediaReplaced {
		heading, text = "媒体文件已被替换", "同一位置的文件和添加时不同，字幕时间可能对不上。确认没问题可以继续使用。"
	}
	ui.Box(c).Fill().Center().Children(func() {
		panel(c).Width(380).Padding(space4).Gap(space3).Children(func() {
			ui.Icon(c, icons["info"]).Size(22, 22)
			ui.Text(c, heading).FontSize(fontTitle).Bold()
			note(c, text)
			caption(c, filepath.Base(ep.MediaPath)).SingleLine()
			ui.Row(c).Gap(space2).Children(func() {
				a.mediaActions(c, ep)
			})
		})
	})
}

func (a *app) mediaActions(c *ui.Context, ep study.Episode) {
	pick := secondaryButton
	switch {
	case a.media == mediaReplaced:
		if button(c, "keep-media", "继续使用这个文件", "check", primaryButton).Clicked() {
			a.keepMedia(ep)
		}
	case a.mediaURL(ep) != "":
		if button(c, "redownload-media", "重新下载", "download", primaryButton).Clicked() {
			a.redownloadMedia(ep)
		}
	default:
		pick = primaryButton
	}
	if button(c, "pick-media", "选择文件…", "folder", pick).Clicked() {
		a.pickMedia(ep)
	}
}

// mediaURL is where an episode's media can be downloaded again, or "".
func (a *app) mediaURL(ep study.Episode) string {
	if ep.SourceURL != "" {
		return ep.SourceURL
	}
	return a.imported[ep.ID].Item.AudioURL
}

// keepMedia accepts the file that replaced the original.
func (a *app) keepMedia(ep study.Episode) {
	file, err := fingerprintOf(ep.MediaPath)
	if err != nil {
		a.reportError(err.Error())
		return
	}
	a.applyOutcome(outcome{relink: &mediaRelink{ep.ID, file}})
}

// redownloadMedia downloads the media of an episode again.
func (a *app) redownloadMedia(ep study.Episode) {
	url := a.mediaURL(ep)
	a.runImport("正在重新下载《"+ep.Title+"》…", func(ctx context.Context, report func(string)) (outcome, error) {
		path, err := a.downloadMedia(ctx, report, url, ep.Title)
		if err != nil {
			return outcome{}, err
		}
		file, err := fingerprintOf(path)
		if err != nil {
			return outcome{}, err
		}
		return outcome{relink: &mediaRelink{ep.ID, file}}, nil
	})
}

// downloadMedia saves the media behind a link into the app's media folder.
func (a *app) downloadMedia(ctx context.Context, report func(string), url, title string) (string, error) {
	if video, ok := source.VideoOf(url); ok {
		downloaded, err := a.downloadVideo(ctx, report, video)
		if err == nil || video.IsYouTube() || video.IsBilibili() || video.IsDouyin() || ctx.Err() != nil {
			return downloaded.MediaPath, err
		}
		// A page of a publisher's own site may have no video, only audio.
	}
	return a.downloadDirectMedia(ctx, report, url, title, "recovery", "正在下载媒体")
}

// pickMedia lets the user point at the media file themselves. A file whose
// content differs from the original is accepted with a warning.
func (a *app) pickMedia(ep study.Episode) {
	a.runImport("等待选择文件…", func(ctx context.Context, report func(string)) (outcome, error) {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Title: "选择《" + ep.Title + "》的媒体文件",
			Filters: []mygo.FileFilter{{Name: "媒体", Extensions: []string{"mp4", "m4v", "mov", "mp3", "m4a", "wav", "aac"}}}})
		if err != nil {
			return outcome{}, err
		}
		if len(paths) == 0 {
			return outcome{}, errNoSelection
		}
		report("正在核对文件…")
		file, err := fingerprintOf(paths[0])
		if err != nil {
			return outcome{}, err
		}
		out := outcome{relink: &mediaRelink{ep.ID, file}}
		if file.id != ep.ID {
			out.message = "所选文件与原来的内容不同，字幕可能对不上"
		}
		return out, nil
	})
}

// relinkMedia stores the new place of an episode's media.
func (a *app) relinkMedia(r mediaRelink) error {
	for i := range a.items {
		ep := &a.items[i].Episode
		if ep.ID != r.episodeID {
			continue
		}
		ep.MediaPath, ep.MediaSize, ep.MediaModified = r.file.path, r.file.size, r.file.modified
		return a.store.SaveEpisode(*ep)
	}
	return nil
}
