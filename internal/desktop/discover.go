package desktop

import (
	"context"
	"earloop/internal/library"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"earloop/internal/source"
	"github.com/egoist/mygo/ui"
)

// recommendation is a show offered on the recommendations page. The list lives
// in recommend.json, so a feed whose address changes is fixed in data, not in
// the views. What is shown about a show's latest episode is read from its feed.
type recommendation struct {
	Name string `json:"name"`
	Link string `json:"link"`
	// Region is where the show is offered; empty means everywhere.
	Region string `json:"region"`
	Group  string `json:"group"`
	// BBCLearning identifies BBC courses mirrored outside BBC's own feeds.
	BBCLearning  bool   `json:"bbcLearning"`
	About        string `json:"about"`
	CEFR         string `json:"cefr"`
	ListeningTip string `json:"listeningTip"`
	// Cover is the picture of the show, given here at the size its card
	// shows it, so the page draws it without waiting for the show's feed to
	// be read; a subscription keeps it too. Empty would wait for the feed,
	// so every entry of the list carries one.
	Cover string `json:"cover"`
	// Default shows are subscribed to on the first launch of their region.
	Default bool `json:"default"`
}

//go:embed recommend.json
var recommendJSON []byte

// recommendGroups are the sections of the page, in order. Groups are an
// editorial choice, not a measure: how fresh a show is comes from its feed.
var recommendGroups = []struct{ key, name string }{
	{"news", "实时新闻"},
	{"podcast", "实时播客"},
	{"learning", "学习类"},
}

// recommendations is the active list (embedded initially, optionally replaced
// by a cached or remotely fetched catalog).
var recommendations = mustLoadRecommendations(recommendJSON)

// setRecommendationList replaces the recommendation list and returns the
// previous one. Production calls it only with validated remote or cached data;
// tests also swap the list directly.
func setRecommendationList(list []recommendation) []recommendation {
	recommendationsMu.Lock()
	defer recommendationsMu.Unlock()
	previous := recommendations
	recommendations = list
	return previous
}

// recommendationsMu guards recommendations, which a background subscription
// reads while a test swaps the list.
var recommendationsMu sync.RWMutex

// recommendationList returns the current list of recommendations.
func recommendationList() []recommendation {
	recommendationsMu.RLock()
	defer recommendationsMu.RUnlock()
	return recommendations
}

func mustLoadRecommendations(data []byte) []recommendation {
	list, err := parseRecommendations(data)
	if err != nil {
		panic(err)
	}
	return list
}

// parseRecommendations reads a list and checks every entry can be shown.
func parseRecommendations(data []byte) ([]recommendation, error) {
	var list []recommendation
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, fmt.Errorf("recommend.json: %w", err)
	}
	seen := map[string]bool{}
	for _, r := range list {
		switch {
		case r.Name == "" || !strings.HasPrefix(r.Link, "http"):
			return nil, fmt.Errorf("recommend.json: %q needs a name and a link", r.Name)
		case seen[r.Link]:
			return nil, fmt.Errorf("recommend.json: %s is listed twice", r.Link)
		case r.Region != "" && r.Region != regionChina && r.Region != regionGlobal:
			return nil, fmt.Errorf("recommend.json: %q has an unknown region %q", r.Name, r.Region)
		case r.Cover != "" && !strings.HasPrefix(r.Cover, "https://"):
			return nil, fmt.Errorf("recommend.json: %q needs an https cover", r.Name)
		case r.Default && r.Region == "":
			return nil, fmt.Errorf("recommend.json: default %q needs a region", r.Name)
		case groupName(r.Group) == "":
			return nil, fmt.Errorf("recommend.json: %q has an unknown group %q", r.Name, r.Group)
		}
		switch r.CEFR {
		case "A1", "A2", "B1", "B2", "C1", "C2":
		default:
			return nil, fmt.Errorf("recommend.json: %q has an invalid CEFR level %q", r.Name, r.CEFR)
		}
		if strings.TrimSpace(r.ListeningTip) == "" {
			return nil, fmt.Errorf("recommend.json: %q needs a listening tip", r.Name)
		}
		seen[r.Link] = true
	}
	return list, nil
}

func groupName(key string) string {
	for _, g := range recommendGroups {
		if g.key == key {
			return g.name
		}
	}
	return ""
}

// discoverConcurrency is how many feeds are read at the same time; a slow one
// holds a place for a long while.
const discoverConcurrency = 8

// staleAfter is how long a news show may go without a new episode before the
// page says so instead of calling it daily.
const staleAfter = 14 * 24 * time.Hour

// latestEpisode is what a recommended show's feed says about its newest
// episode; err is why it could not be read.
type latestEpisode struct {
	title     string
	published int64
	// cover is the picture of the show, as its feed gives it.
	cover string
	err   string
}

// discoverState holds what the recommendations page has read so far.
type discoverState struct {
	// mu guards latest and loading while reads finish on other threads.
	mu      sync.Mutex
	latest  map[string]latestEpisode
	loading map[string]bool
	list    ui.ListState
	// details is the open state of each show's information popover.
	details map[string]*bool
	// Remote catalog refresh state (guarded by mu).
	refreshing bool
	fetchedAt  time.Time
}

// fetchLatest reads a show's newest episode; tests replace it.
type fetchLatest func(ctx context.Context, link string) (latestEpisode, error)

// resolveLatest is the real fetchLatest.
func resolveLatest(resolver source.Resolver) fetchLatest {
	return func(ctx context.Context, link string) (latestEpisode, error) {
		// Only the start of the feed is read: which episode came last is its
		// first line, and the rest can be megabytes.
		head, err := resolver.Head(ctx, link)
		if err != nil {
			return latestEpisode{}, err
		}
		item, ok := newestItem(showItems(head.Items))
		if !ok {
			return latestEpisode{}, fmt.Errorf("%s 没有节目", link)
		}
		return latestEpisode{title: item.Title, published: item.Published, cover: head.Cover}, nil
	}
}

func (a *app) discoverRegion() string {
	if a.prefs.Region != "" {
		return a.prefs.Region
	}
	return regionGlobal
}

func (a *app) offeredRecommendations() []recommendation {
	var offered []recommendation
	for _, r := range a.regionRecommendations() {
		if !a.subscribedTo(r) {
			offered = append(offered, r)
		}
	}
	return offered
}

// regionRecommendations lists every recommendation of the learner's region,
// subscribed or not, so the page can show what is already followed.
func (a *app) regionRecommendations() []recommendation {
	region := a.discoverRegion()
	var list []recommendation
	for _, r := range recommendationList() {
		if r.Region == "" || r.Region == region {
			list = append(list, r)
		}
	}
	return list
}

// subscribedTo reports whether the learner already follows a recommendation,
// whichever address it was subscribed through.
func (a *app) subscribedTo(r recommendation) bool {
	_, ok := a.subscribedDefault(r)
	return ok
}

// isRecommendation reports whether a subscription is the show a recommendation
// names. The address may differ (a YouTube channel is stored as its feed), and
// feeds name themselves slightly differently ("All Ears English Podcast"), so
// the names only need to contain one another, within the same channel.
func isRecommendation(show library.Show, r recommendation) bool {
	if show.ID == source.FeedID(r.Link) || show.FeedURL == r.Link {
		return true
	}
	want, have := strings.ToLower(r.Name), strings.ToLower(show.Title)
	return channelOf(show) == channelOf(library.Show{FeedURL: r.Link}) && (strings.Contains(have, want) || strings.Contains(want, have))
}

// groupOf names the group of a subscription: the one of the recommendation it
// follows, or "" for a show the learner added themselves.
func groupOf(show library.Show) string {
	for _, r := range recommendationList() {
		if isRecommendation(show, r) {
			return groupName(r.Group)
		}
	}
	return ""
}

// openDiscover shows the recommendations page and reads the newest episode of
// every show on it that has not been read.
func (a *app) openDiscover() {
	a.closeDiscoverDetails()
	a.page = pageDiscover
	a.refreshRecommendations(false)
	a.loadRecommendations()
}

func (a *app) loadRecommendations() {
	offered := a.regionRecommendations()
	a.discover.mu.Lock()
	if a.discover.latest == nil {
		a.discover.latest = map[string]latestEpisode{}
	}
	if a.discover.loading == nil {
		a.discover.loading = map[string]bool{}
	}
	// The other region may still be loading. Deduplicate by feed across switches.
	latestByLink, loading := a.discover.latest, a.discover.loading
	var wanted []string
	for _, r := range offered {
		if got, ok := latestByLink[r.Link]; !loading[r.Link] && (!ok || got.err != "") {
			loading[r.Link] = true
			wanted = append(wanted, r.Link)
		}
	}
	a.discover.mu.Unlock()
	if len(wanted) == 0 {
		return
	}
	fetch := a.fetchLatest
	if fetch == nil {
		fetch = resolveLatest(a.resolver)
	}
	// Each show is shown as soon as its own feed has been read: one of them,
	// The Intelligence, has two thousand episodes and takes many seconds, and
	// the others must not wait for it.
	publish := func(link string, latest latestEpisode) {
		a.post(func() {
			a.discover.mu.Lock()
			defer a.discover.mu.Unlock()
			latestByLink[link] = latest
			delete(loading, link)
		})
	}
	a.background(func() {
		parallel(discoverConcurrency, len(wanted), func(i int) {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			latest, err := fetch(ctx, wanted[i])
			if err != nil {
				latest = latestEpisode{err: err.Error()}
			}
			publish(wanted[i], latest)
		})
	}, func() {})
}

// freshness says how recent a show's newest episode is, in words.
func freshness(l latestEpisode, now time.Time) string {
	switch {
	case l.err != "":
		return "暂时读不到最新一集"
	case l.published == 0:
		return "发布时间未知"
	}
	at := time.Unix(l.published, 0)
	days := int(now.Sub(at).Hours() / 24)
	switch {
	case now.Sub(at) > staleAfter:
		return "最近没有更新"
	case days <= 0:
		return "今天有新的一集"
	case days == 1:
		return "昨天更新"
	}
	return fmt.Sprintf("%d 天前更新", days)
}

const (
	// discoverCoverSize is the square picture of a show row.
	discoverCoverSize float32 = 96
	discoverColumns           = 2
)

func (a *app) discoverPage(c *ui.Context) {
	layout := listPageColumn
	cols, gap := discoverColumns, float32(space5)
	if vibrantOn {
		cols, gap = 4, 20
		layout = func(c *ui.Context, key string, body func()) {
			ui.Column(c.Key(key)).FillWidth().Grow(1).Gap(space2).Children(body)
		}
	}
	layout(c, "discover-page", func() {
		if !vibrantOn {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(space3).Margin(0, 0, space2, 0).Children(func() {
				ui.Text(c, "推荐订阅").FontSize(fontHeading).LetterSpacing(trackingFor(fontHeading, "推荐订阅")).Bold().Grow(1).SingleLine()
			})
		}
		offered := a.regionRecommendations()
		if len(offered) == 0 {
			note(c, "这个地区暂时没有推荐的节目。")
			return
		}
		var rows []discoverRow
		if vibrantOn && a.courseShow(nceShowID).ID != "" {
			rows = append(rows, discoverRow{nceShowcase: true})
		}
		if vibrantOn && a.courseShow(voaLLEShowID).ID != "" {
			rows = append(rows, discoverRow{voaShowcase: true})
		}
		for _, g := range recommendGroups {
			var group []recommendation
			for _, r := range offered {
				if r.Group == g.key {
					group = append(group, r)
				}
			}
			if len(group) == 0 {
				continue
			}
			rows = append(rows, discoverRow{heading: g.name})
			for _, span := range cardRows(len(group), cols) {
				rows = append(rows, discoverRow{cards: group[span[0]:span[1]]})
			}
		}
		list := ghostListState(&a.discover.list)
		if list != nil {
			a.discover.list.Key = func(i int) any { return rows[i].key() }
		}
		ui.List(c.Key("discover-list-"+a.discoverRegion()), list, len(rows), func(i int) {
			row := rows[i]
			if row.nceShowcase {
				a.vibrantNCEShowcase(c)
				return
			}
			if row.voaShowcase {
				a.vibrantVOAShowcase(c)
				return
			}
			if row.heading != "" {
				ui.Row(c.Key(row.key())).FillWidth().AlignItems(ui.Center).Padding(space5, 0, space5, 0).Children(func() {
					ui.Text(c, row.heading).FontSize(fontBody).Bold().SingleLine()
				})
				return
			}
			ui.Grid(c.Key(row.key())).Columns(cols).Gap(gap).
				FillWidth().Margin(0, 0, space4, 0).Children(func() {
				for _, r := range row.cards {
					a.discoverRow(c, r)
				}
			})
		}).Grow(1).FillWidth()
	})
}

// discoverRow is a line of the page: a group's heading, or a line of show rows.
type discoverRow struct {
	nceShowcase bool
	voaShowcase bool
	heading     string
	cards       []recommendation
}

func (r discoverRow) key() string {
	if r.nceShowcase {
		return "discover-nce-showcase"
	}
	if r.voaShowcase {
		return "discover-voa-showcase"
	}
	if r.heading != "" {
		return "discover-heading-" + r.heading
	}
	return "discover-cards-" + r.cards[0].Link
}

var nceShowcaseCovers = sync.OnceValue(func() [4]string {
	var covers [4]string
	feed := source.NCEFeed()
	seen := [4]bool{}
	for _, it := range feed.Items {
		for i, prefix := range []string{"第一册", "第二册", "第三册", "第四册"} {
			if !seen[i] && strings.HasPrefix(it.Title, prefix) {
				covers[i] = it.Thumb
				seen[i] = true
			}
		}
	}
	return covers
})

var voaShowcaseCovers = sync.OnceValue(func() [2]string {
	var covers [2]string
	feed := source.VOALLEFeed()
	firstDesc := ""
	for _, it := range feed.Items {
		if covers[0] == "" {
			covers[0] = it.Thumb
			firstDesc = it.Description
			continue
		}
		if it.Description != firstDesc {
			covers[1] = it.Thumb
			break
		}
	}
	return covers
})

// vibrantNCEShowcase renders the 4 New Concept English book cards as clean
// elevated softCards with real cover artwork and subtle level pills.
func (a *app) vibrantNCEShowcase(c *ui.Context) {
	covers := nceShowcaseCovers()
	books := []struct {
		book        int
		level, name string
		sub         string
		tint        ui.Color
	}{
		{1, "A1 · 零基础", "新概念英语 1", "First Things First", ui.Hex("#059669")},
		{2, "A2-B1 · 进阶", "新概念英语 2", "Practice & Progress", ui.Hex("#0284C7")},
		{3, "B2 · 提升", "新概念英语 3", "Developing Skills", ui.Hex("#D97706")},
		{4, "C1 · 流利", "新概念英语 4", "Fluency in English", ui.Hex("#7C3AED")},
	}
	ui.Column(c.Key("discover-nce-showcase")).FillWidth().Gap(space3).Margin(space2, 0, space3, 0).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, "经典教材 · 新概念英语全四册").FontSize(fontTitle).Bold().SingleLine()
			ui.Box(c).Grow(1)
			homeTextLink(c, "discover-open-nce-all", "进入全部课程", "打开新概念英语", a.openNCE)
		})
		ui.Grid(c.Key("discover-nce-grid")).Columns(4).Gap(14).FillWidth().Children(func() {
			for i, bk := range books {
				bookNum := bk.book
				card := ui.ButtonBase(c.Key(fmt.Sprintf("discover-nce-book-%d", bookNum))).Label(bk.name).
					FillWidth().Padding(12).Radius(20).Justify(ui.Start).Transition(colorTransition)
				softCard(card)
				if card.Hovered() {
					border := mix(vibrantBorder(), bk.tint, .38)
					if appDark {
						border = withAlpha(ui.Hex("#FFFFFF"), .24)
					}
					card.Border(1, border)
				}
				pressFeedback(card, card.Pressed())
				if card.Children(func() {
					ui.Column(c).FillWidth().Gap(space2 + 2).AlignItems(ui.Start).Children(func() {
						ui.Box(c).FillWidth().Height(124).Radius(12).Clip().Background(well).Center().Children(func() {
							a.fillThumb(c, covers[i], "book")
						})
						ui.Row(c).Padding(3, 9).Radius(999).Background(withAlpha(bk.tint, .12)).Children(func() {
							fg := bk.tint
							if appDark {
								fg = mix(bk.tint, ui.Hex("#FFFFFF"), .42)
							}
							ui.Text(c, bk.level).FontSize(11).Bold().TextColor(fg).SingleLine()
						})
						ui.Column(c).FillWidth().Gap(2).Children(func() {
							ui.Text(c, bk.name).FontSize(fontBody).Bold().SingleLine().TextAlign(ui.Start)
							caption(c, bk.sub).SingleLine()
						})
					})
				}).Clicked() {
					a.openNCE()
					a.showFilter.book = bookNum - 1
				}
			}
		})
	})
}

// vibrantVOAShowcase renders the 2 level cards for VOA Let's Learn English
// as clean elevated softCards with real video thumbnails and compact pills.
func (a *app) vibrantVOAShowcase(c *ui.Context) {
	covers := voaShowcaseCovers()
	levels := []struct {
		index       int
		level, name string
		sub         string
		tint        ui.Color
	}{
		{0, "A1-A2 · 52 课", "VOA 日常英语 · 第一级", "", ui.Hex("#0284C7")},
		{1, "A2-B1 · 30 课", "VOA 日常英语 · 第二级", "", ui.Hex("#E11D48")},
	}
	ui.Column(c.Key("discover-voa-showcase")).FillWidth().Gap(space3).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, "日常情景 · VOA Let's Learn English").FontSize(fontTitle).Bold().SingleLine()
			ui.Box(c).Grow(1)
			homeTextLink(c, "discover-open-voa-all", "进入全部课程", "打开 VOA 日常英语", func() { a.openCourse(voaLLEShowID) })
		})
		ui.Grid(c.Key("discover-voa-grid")).Columns(2).Gap(14).FillWidth().Children(func() {
			for i, lv := range levels {
				idx := lv.index
				card := ui.ButtonBase(c.Key(fmt.Sprintf("discover-voa-level-%d", idx+1))).Label(lv.name).
					FillWidth().Padding(12).Radius(20).Justify(ui.Start).Transition(colorTransition)
				softCard(card)
				if card.Hovered() {
					border := mix(vibrantBorder(), lv.tint, .38)
					if appDark {
						border = withAlpha(ui.Hex("#FFFFFF"), .24)
					}
					card.Border(1, border)
				}
				pressFeedback(card, card.Pressed())
				if card.Children(func() {
					ui.Row(c).FillWidth().Gap(space3 + 2).AlignItems(ui.Center).Children(func() {
						ui.Box(c).Size(136, 82).Radius(12).Clip().Shrink(0).Background(well).Center().Children(func() {
							a.fillThumb(c, covers[i], "play")
						})
						ui.Column(c).Grow(1).MinWidth(0).Gap(space1 + 2).AlignItems(ui.Start).Children(func() {
							ui.Row(c).Padding(3, 9).Radius(999).Background(withAlpha(lv.tint, .12)).Children(func() {
								fg := lv.tint
								if appDark {
									fg = mix(lv.tint, ui.Hex("#FFFFFF"), .42)
								}
								ui.Text(c, lv.level).FontSize(11).Bold().TextColor(fg).SingleLine()
							})
							ui.Text(c, lv.name).FontSize(16).Bold().SingleLine().TextAlign(ui.Start)
							if lv.sub != "" {
								caption(c, lv.sub).SingleLine()
							}
						})
					})
				}).Clicked() {
					a.openCourse(voaLLEShowID)
					a.showFilter.book = idx
				}
			}
		})
	})
}

// discoverDetails returns the stable open flag of a show's information
// popover, creating it the first time it is asked for.
func (a *app) discoverDetails(link string) *bool {
	if a.discover.details == nil {
		a.discover.details = map[string]*bool{}
	}
	open := a.discover.details[link]
	if open == nil {
		open = new(bool)
		a.discover.details[link] = open
	}
	return open
}

func (a *app) closeDiscoverDetails() {
	for _, open := range a.discover.details {
		*open = false
	}
}

// discoverRow is one recommended show: a crisp vibrant card in the vibrant
// theme, or a clean unboxed row in classic themes.
func (a *app) discoverRow(c *ui.Context, r recommendation) {
	latest, read := a.discover.latest[r.Link]
	cover := r.Cover
	if cover == "" {
		cover = latest.cover
	}
	subscribed := a.subscribedTo(r)
	info := func() {
		open := a.discoverDetails(r.Link)
		info := iconAction(c, "discover-info-"+r.Link, "节目详情 "+r.Name, "info")
		if info.Clicked() {
			was := *open
			a.closeDiscoverDetails()
			*open = !was
		}
		ui.PopoverBase(c.Key("discover-details-"+r.Link), info, open, func(panel ui.Element) {
			panel.Width(320).Padding(space4).Margin(space2, 0, 0, 0).
				Background(canvas).Border(1, line).Radius(radiusCard).Shadow(0, 8, 24, 0, shadowOf(.12))
			a.discoverInfo(c, r, latest, read)
		})
	}
	subscribe := func() {
		if subscribed {
			badge := ui.Row(c.Key("discover-subscribed-"+r.Link)).Height(heightLarge).MinWidth(76).Shrink(0).
				Padding(0, 12).Gap(space1).AlignItems(ui.Center).Justify(ui.Center).Label("已订阅 " + r.Name)
			if vibrantOn {
				bg, fg := ui.Hex("#ECFDF5"), ui.Hex("#047857")
				if appDark {
					bg, fg = withAlpha(vibrantMint, .16), vibrantMint
				}
				badge.FillWidth().Radius(999).Background(bg).TextColor(fg)
				badge.Children(func() {
					ui.Icon(c, icons["check"]).Size(14, 14).TextColor(fg)
					ui.Text(c, "已订阅").FontSize(fontSmall).Bold().TextColor(fg).SingleLine()
				})
				return
			}
			badge.Children(func() {
				ui.Icon(c, icons["check"]).Size(15, 15).TextColor(accentFg)
				ui.Text(c, "已订阅").FontSize(fontSmall).Bold().SingleLine()
			})
			return
		}
		btnStyle := secondaryButton
		if vibrantOn {
			btnStyle = primaryButton
		}
		btn := button(c, "discover-subscribe-"+r.Link, "订阅", "", btnStyle).
			Height(heightLarge).MinWidth(74).Shrink(0).Disabled(a.importing).OnClick(func() { a.subscribe(r.Link) })
		if vibrantOn {
			btn.FillWidth()
		}
	}
	key := c.Key("discover-row-" + r.Link)
	if vibrantOn {
		softCard(ui.Column(key).FillWidth().Height(152).Padding(18).Gap(10).Radius(22)).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Box(c).Size(28, 28).Radius(8).Clip().Shrink(0).Children(func() { a.thumb(c, cover, "rss", 28, 28) })
				if r.CEFR != "" {
					ui.Text(c, r.CEFR).FontSize(11).Bold().TextColor(accentText())
				}
				caption(c, recommendationSource(r)).Grow(1).MinWidth(0).SingleLine()
				info()
			})
			ui.Text(c, r.Name).FontSize(fontTitle).Bold().MaxLines(2)
			ui.Box(c).Grow(1)
			subscribe()
		})
		return
	}
	ui.Row(key).FillWidth().Gap(space4).AlignItems(ui.Center).Children(func() {
		a.thumb(c, cover, "rss", discoverCoverSize, discoverCoverSize)
		ui.Column(c).Grow(1).MinWidth(0).Gap(space1).Children(func() {
			ui.Text(c, r.Name).FontSize(fontTitle).Bold().LineHeight(lineHeight).MaxLines(2).TextAlign(ui.Start)
			caption(c, recommendationSource(r)).SingleLine().TextAlign(ui.Start)
		})
		info()
		subscribe()
	})
}

// discoverInfo is the on-demand detail of a recommended show: its newest
// episode, freshness, description and listening level.
func (a *app) discoverInfo(c *ui.Context, r recommendation, latest latestEpisode, read bool) {
	ui.Column(c).FillWidth().Gap(space2).Children(func() {
		ui.Text(c, r.Name).FontSize(fontBody).Bold().SingleLine()
		switch {
		case !read:
			caption(c, "正在读取最新一集…")
		case latest.err != "":
			caption(c, freshness(latest, c.Now()))
		default:
			if latest.title != "" {
				note(c, "最新一集："+latest.title)
			}
			caption(c, freshness(latest, c.Now()))
		}
		if r.About != "" {
			note(c, r.About)
		}
		listeningGuide(c, r)
	})
}

// Match by source only. A similar title alone cannot establish a listening level.
func recommendationForFeed(feedURL string) recommendation {
	channel := source.YouTubeChannelURL(feedURL)
	for _, r := range recommendationList() {
		if r.Link == feedURL || (channel != "" && r.Link == channel) {
			return r
		}
	}
	return recommendation{}
}

func listeningGuide(c *ui.Context, r recommendation) {
	if r.CEFR == "" {
		return
	}
	ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "CEFR "+r.CEFR).FontSize(fontSmall).Bold().SingleLine().Shrink(0).Label("CEFR 听力参考 " + r.CEFR)
		ui.Text(c, r.ListeningTip).FontSize(fontSmall).Grow(1).MinWidth(0)
	})
}

// coverOf is the fixed cover the list gives a feed, if any.
func coverOf(feedURL string) string {
	for _, r := range recommendationList() {
		if r.Link == feedURL {
			return r.Cover
		}
	}
	return ""
}
