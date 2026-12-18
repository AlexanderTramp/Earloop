package desktop

import (
	"context"
	"fmt"
	"strings"

	"earloop/internal/library"
	"earloop/internal/source"
	"github.com/egoist/mygo/ui"
)

type douyinImportDraft struct {
	rawURL        string
	videoURL      string
	videoID       string
	title         string
	thumb         string
	duration      int
	resolution    string
	author        string
	authorURL     string
	authorWorks   int
	subscribeAlso bool
}

type studyAfterImport struct {
	show library.Show
	item library.ShowItem
}

func newDouyinImportDraft(rawInput string, resolved source.Resolved) *douyinImportDraft {
	p := resolved.Douyin
	if p == nil {
		p = &source.DouyinPreview{
			VideoID:   resolved.VideoID,
			VideoURL:  resolved.URL,
			Title:     resolved.Title,
			AuthorURL: resolved.Show,
		}
	}
	title := strings.TrimSpace(p.Title)
	if title == "" {
		title = "抖音视频 " + p.VideoID
	}
	author := strings.TrimSpace(p.Author)
	if author == "" && p.AuthorURL != "" {
		author = "该抖音博主"
	}
	return &douyinImportDraft{
		rawURL:        strings.TrimSpace(rawInput),
		videoURL:      p.VideoURL,
		videoID:       p.VideoID,
		title:         title,
		thumb:         p.Thumb,
		duration:      p.Duration,
		resolution:    p.Resolution,
		author:        author,
		authorURL:     p.AuthorURL,
		authorWorks:   p.AuthorWorks,
		subscribeAlso: p.AuthorURL != "",
	}
}

// douyinImportPreview renders the inline confirmation panel under the link
// input when a single Douyin video URL is recognized, allowing the learner to
// subscribe to the creator in the same step and download via the subscription.
func (a *app) douyinImportPreview(c *ui.Context) {
	d := a.douyinDraft
	if d == nil {
		return
	}
	settingsItem(c, func() {
		ui.Column(c.Key("douyin-import-preview")).FillWidth().Gap(space3).Padding(space4).Radius(12).Background(canvas).Children(func() {
			// Media summary row
			ui.Row(c).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
				a.douyinPreviewThumb(c, d.thumb, durationText(float64(d.duration)))
				ui.Column(c).Grow(1).MinWidth(0).Gap(space1).Children(func() {
					ui.Row(c).Gap(space2).AlignItems(ui.Center).Children(func() {
						episodeTagPill(c, "抖音视频")
						if meta := douyinDraftAuthorMeta(d); meta != "" {
							caption(c, meta)
						}
					})
					ui.Text(c, d.title).FontSize(fontTitle).Bold().LineHeight(lineHeight).MaxLines(2)
					if spec := douyinDraftMediaSpec(d); spec != "" {
						caption(c, spec)
					}
				})
			})

			// Optional one-click creator subscription row
			if d.authorURL != "" {
				rowBg := well
				if d.subscribeAlso {
					rowBg = accentSoft
				}
				ui.Row(c.Key("douyin-subscribe-row")).FillWidth().Gap(space2).Padding(space2, space3).Radius(radiusControl).Background(rowBg).AlignItems(ui.Center).Children(func() {
					label := fmt.Sprintf("同时订阅「%s」", d.author)
					ui.Checkbox(c.Key("douyin-subscribe-also"), &d.subscribeAlso, label)
					caption(c, "直接归入订阅下载")
				})
			}

			// Action row
			ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
				ui.Spacer(c)
				if button(c, "douyin-import-cancel", "取消", "", secondaryButton).Height(heightLarge).Disabled(a.importing).Clicked() {
					a.douyinDraft = nil
				}
				cta := "导入并开始学习"
				if d.subscribeAlso && d.authorURL != "" {
					cta = "订阅并开始学习"
				}
				if button(c, "douyin-import-confirm", cta, "", primaryButton).Height(heightLarge).Disabled(a.importing).Clicked() {
					a.confirmDouyinImport()
				}
			})
		})
	})
}

func (a *app) douyinPreviewThumb(c *ui.Context, thumbURL, length string) {
	ui.Box(c.Key("douyin-preview-thumb")).Size(66, 88).Radius(10).Background(well).Clip().Center().Shrink(0).Children(func() {
		if bmp := a.thumbImage(thumbURL); bmp != nil {
			ui.Image(c, bmp).Fill().Fit(ui.Cover)
		} else {
			ui.Icon(c, icons["douyin"]).Size(20, 20).TextColor(muted)
		}
		durationBadge(c, length)
	})
}

func douyinDraftAuthorMeta(d *douyinImportDraft) string {
	var parts []string
	if d.author != "" {
		parts = append(parts, d.author)
	}
	if d.authorWorks > 0 {
		parts = append(parts, fmt.Sprintf("%d 个作品", d.authorWorks))
	}
	return strings.Join(parts, " · ")
}

func douyinDraftMediaSpec(d *douyinImportDraft) string {
	var parts []string
	if dur := durationText(float64(d.duration)); dur != "" {
		parts = append(parts, dur)
	}
	if d.resolution != "" {
		parts = append(parts, d.resolution)
	}
	return strings.Join(parts, " · ")
}

func (a *app) confirmDouyinImport() {
	d := a.douyinDraft
	if d == nil {
		return
	}
	draft := *d
	a.douyinDraft = nil
	a.importURL = ""

	if draft.subscribeAlso && draft.authorURL != "" {
		a.runImport("正在订阅抖音博主…", func(ctx context.Context, report func(string)) (outcome, error) {
			return a.workDouyinSubscribeAndStudy(ctx, report, draft)
		})
		return
	}
	a.runImport("正在准备抖音视频…", func(ctx context.Context, report func(string)) (outcome, error) {
		video, ok := source.DouyinVideo(draft.videoURL)
		if !ok {
			return outcome{}, fmt.Errorf("无效的抖音视频链接")
		}
		ep, err := a.fetchVideo(ctx, report, video, true)
		if err != nil {
			return outcome{}, err
		}
		if ep.Title == "" && draft.title != "" {
			ep.Title = draft.title
		}
		return outcome{episodes: []importedEpisode{{episode: ep}}}, nil
	})
}

// workDouyinSubscribeAndStudy subscribes to the video's creator (reusing any
// existing subscription) and queues the chosen video through the subscription
// instead of creating a standalone import.
func (a *app) workDouyinSubscribeAndStudy(ctx context.Context, report func(string), draft douyinImportDraft) (outcome, error) {
	report("正在获取博主作品…")
	feed, err := a.resolver.FetchFeed(ctx, draft.authorURL)
	if err != nil {
		// If the creator is already subscribed locally, keep going with the local copy.
		if existing, ok := a.existingShowByFeed(draft.authorURL); ok {
			item := draft.asShowItem()
			return outcome{
				shows:      []fetchedShow{{show: existing, items: []library.ShowItem{item}}},
				studyAfter: &studyAfterImport{show: existing, item: item},
			}, nil
		}
		return outcome{}, err
	}
	show, items := newShow(draft.authorURL, feed)
	if existing, ok := a.existingShowByFeed(draft.authorURL); ok {
		keepKnown(&show, existing)
	}
	guid := "douyin-" + draft.videoID
	target, found := findShowItem(items, guid)
	if !found {
		for _, it := range items {
			if it.AudioURL == draft.videoURL {
				target, found = it, true
				break
			}
		}
	}
	if !found {
		target = draft.asShowItem()
		items = append([]library.ShowItem{target}, items...)
	}
	return outcome{
		shows:      []fetchedShow{{show: show, items: items}},
		studyAfter: &studyAfterImport{show: show, item: target},
	}, nil
}

func (d douyinImportDraft) asShowItem() library.ShowItem {
	return library.ShowItem{
		GUID:     "douyin-" + d.videoID,
		Title:    d.title,
		AudioURL: d.videoURL,
		Thumb:    d.thumb,
		Duration: float64(d.duration),
	}
}

func (a *app) existingShowByFeed(feedURL string) (library.Show, bool) {
	id := source.FeedID(feedURL)
	shows, err := a.store.Shows()
	if err != nil {
		return library.Show{}, false
	}
	for _, s := range shows {
		if s.ID == id {
			return s, true
		}
	}
	return library.Show{}, false
}
