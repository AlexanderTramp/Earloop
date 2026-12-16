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

// recommendations is the embedded list.
var recommendations = mustLoadRecommendations(recommendJSON)

// recommendationsMu guards recommendations, which a background subscription
// reads while a test swaps the list.
var recommendationsMu sync.RWMutex

// recommendationList returns the current list of recommendations.
func recommendationList() []recommendation {
	recommendationsMu.RLock()
	defer recommendationsMu.RUnlock()
	return recommendations
}

// setRecommendationList replaces the list and returns the previous one.
func setRecommendationList(list []recommendation) []recommendation {
	recommendationsMu.Lock()
	defer recommendationsMu.Unlock()
	previous := recommendations
	recommendations = list
	return previous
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
	region  string // Session-only filter, independent of the initial subscriptions.
	list    ui.ListState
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
	if a.discover.region != "" {
		return a.discover.region
	}
	if a.prefs.Region != "" {
		return a.prefs.Region
	}
	return regionGlobal
}

func (a *app) offeredRecommendations() []recommendation {
	region := a.discoverRegion()
	var offered []recommendation
	for _, r := range recommendationList() {
		if (r.Region == "" || r.Region == region) && !a.subscribedTo(r) {
			offered = append(offered, r)
		}
	}
	return offered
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
	a.page = pageDiscover
	a.loadRecommendations()
}

func (a *app) loadRecommendations() {
	offered := a.offeredRecommendations()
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

// discoverCardMinWidth keeps a title, its description and a button readable.
const (
	discoverCardMinWidth float32 = 360
	// discoverCoverSize is the picture of a show on its card.
	discoverCoverSize float32 = 64
)

func (a *app) discoverPage(c *ui.Context) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(space3).Children(func() {
		ui.Text(c, "推荐订阅").FontSize(fontHeading).Bold().Grow(1)
		region := a.discoverRegion()
		names, selected := make([]string, len(regionChoices)), -1
		for i, choice := range regionChoices {
			names[i] = choice.name
			if choice.id == region {
				selected = i
			}
		}
		if i := segmented(c, "discover-region", names, selected); i >= 0 && i != selected {
			a.discover.region = regionChoices[i].id
			a.discover.list = ui.ListState{}
			a.loadRecommendations()
		}
	})
	offered := a.offeredRecommendations()
	if len(offered) == 0 {
		note(c, "推荐的节目都已经订阅了。")
		return
	}
	cols := a.cardColumns(c, discoverCardMinWidth, 3)
	var rows []discoverRow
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
		rows = append(rows, discoverRow{heading: g.name, count: len(group)})
		for _, span := range cardRows(len(group), cols) {
			rows = append(rows, discoverRow{cards: group[span[0]:span[1]]})
		}
	}
	a.discover.list.Key = func(i int) any { return rows[i].key() }
	ui.List(c.Key("discover-list-"+a.discoverRegion()), &a.discover.list, len(rows), func(i int) {
		row := rows[i]
		if row.heading != "" {
			ui.Row(c.Key(row.key())).FillWidth().Gap(space2).AlignItems(ui.Center).Padding(space2, 0, space3, space1).Children(func() {
				ui.Text(c, row.heading).FontSize(fontBody).Bold()
				caption(c, fmt.Sprint(row.count))
			})
			return
		}
		cardGrid(c, row.key(), cols).Children(func() {
			for _, r := range row.cards {
				a.discoverCard(c, r)
			}
		})
	}).Grow(1).FillWidth()
}

// discoverRow is a line of the page: a group's heading, or a line of cards.
type discoverRow struct {
	heading string
	count   int
	cards   []recommendation
}

func (r discoverRow) key() string {
	if r.heading != "" {
		return "discover-heading-" + r.heading
	}
	return "discover-cards-" + r.cards[0].Link
}

// discoverCard is one recommended show: what it is, how fresh its newest
// episode is, and the one action, subscribing.
func (a *app) discoverCard(c *ui.Context, r recommendation) {
	latest, read := a.discover.latest[r.Link]
	if r.Cover != "" {
		latest.cover = r.Cover
	}
	// Cover, text and the action share one row; the button keeps its place at
	// the end however long the text is.
	listCard(c, "discover-card-"+r.Link).Gap(space2).Children(func() {
		ui.Row(c).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
			a.thumb(c, latest.cover, "rss", discoverCoverSize, discoverCoverSize)
			ui.Column(c).Grow(1).MinWidth(0).Gap(space1).Children(func() {
				ui.Text(c, r.Name).FontSize(fontTitle).Bold().FillWidth().SingleLine()
				note(c, r.About).FillWidth().MaxLines(2)
				switch {
				case !read:
					caption(c, "正在读取最新一集…").FillWidth().SingleLine()
				default:
					if latest.err == "" && latest.title != "" {
						caption(c, "最新一集："+latest.title).FillWidth().SingleLine()
					}
					caption(c, freshness(latest, c.Now())).FillWidth().SingleLine()
				}
			})
			button(c, "discover-subscribe-"+r.Link, "订阅", "plus", secondaryButton).Height(heightLarge).Shrink(0).Disabled(a.importing).OnClick(func() { a.subscribe(r.Link) })
		})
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
