package desktop

import (
	"earloop/internal/library"
	"earloop/internal/source"
	"github.com/egoist/mygo/ui"
)

// builtinCourse describes one built-in course stored alongside subscriptions
// so importing, progress and browsing share the subscription machinery, while
// remaining always listed, un-refreshable and excluded from subscription
// updates.
type builtinCourse struct {
	id         string
	feedURL    string
	navKey     string
	railKey    string
	navLabel   string
	railLabel  string
	railIcon   string
	railColor  string
	about      string
	unitNoun   string
	switchKey  string
	feed       func() source.Feed
	unitGroups func() []string
	unitGroup  func(guid string) (int, bool)
}

var voaLLEShowID = source.FeedID(source.VOALLEFeedURL)

const voaLLEAbout = "美国之音（VOA Learning English）出品《Let's Learn English》两级共 82 节真人美语情景课，覆盖租房、购物、社交、职场等日常对话。内容属美国联邦政府公有领域作品。"

// builtinCourses lists every built-in course in display order.
var builtinCourses = []builtinCourse{
	{
		id:         nceShowID,
		feedURL:    source.NCEFeedURL,
		navKey:     "open-nce",
		railKey:    "rail-nce",
		navLabel:   "新概念英语",
		railLabel:  "新概念英语全四册",
		railIcon:   "book",
		railColor:  "#059669",
		about:      nceAbout,
		unitNoun:   "篇课文",
		switchKey:  "nce-book",
		feed:       source.NCEFeed,
		unitGroups: source.NCEBookNames,
		unitGroup:  source.NCEBookOf,
	},
	{
		id:         voaLLEShowID,
		feedURL:    source.VOALLEFeedURL,
		navKey:     "open-voa-lle",
		railKey:    "rail-voa-lle",
		navLabel:   "VOA 日常英语",
		railLabel:  "VOA 日常英语",
		railIcon:   "video",
		railColor:  "#0284C7",
		about:      voaLLEAbout,
		unitNoun:   "节情景课",
		switchKey:  "voa-level",
		feed:       source.VOALLEFeed,
		unitGroups: source.VOALLELevelNames,
		unitGroup:  source.VOALLELevelOf,
	},
}

func builtinCourseByID(id string) (builtinCourse, bool) {
	for _, bc := range builtinCourses {
		if bc.id == id {
			return bc, true
		}
	}
	return builtinCourse{}, false
}

// isBuiltinCourse reports whether show is one of the app's built-in courses.
func isBuiltinCourse(show library.Show) bool {
	_, ok := builtinCourseByID(show.ID)
	return ok
}

// builtinCourseIDs returns every built-in course show ID so callers can
// exclude built-in courses from subscription update queries.
func builtinCourseIDs() []string {
	ids := make([]string, len(builtinCourses))
	for i, bc := range builtinCourses {
		ids[i] = bc.id
	}
	return ids
}

// courseUnitGroup reports which book/level index a built-in course lesson
// belongs to, or false for items without grouped units.
func courseUnitGroup(guid string) (int, bool) {
	for _, bc := range builtinCourses {
		if bc.unitGroup == nil {
			continue
		}
		if idx, ok := bc.unitGroup(guid); ok {
			return idx, true
		}
	}
	return 0, false
}

// splitCourses separates built-in courses from the learner's subscriptions.
// The returned nce show mirrors courses[nceShowID] for backwards compatibility.
func splitCourses(stored []library.Show) (subscriptions []library.Show, courses map[string]library.Show, nce library.Show) {
	courses = make(map[string]library.Show, len(builtinCourses))
	for _, show := range stored {
		if isBuiltinCourse(show) {
			courses[show.ID] = show
			if isNCE(show) {
				nce = show
			}
		} else {
			subscriptions = append(subscriptions, show)
		}
	}
	return subscriptions, courses, nce
}

// seedCourses stores every built-in course catalogue without forgetting
// lessons that were already imported.
func (a *app) seedCourses() {
	for _, bc := range builtinCourses {
		a.seedCourse(bc)
	}
}

func (a *app) seedCourse(bc builtinCourse) {
	feed := bc.feed()
	feed.Profile.About = bc.about
	show, items := newShow(bc.feedURL, feed)
	if _, err := a.store.SaveShow(show, items); err != nil {
		a.reportError(bc.navLabel + "未能载入：" + err.Error())
	}
}

func (a *app) courseShow(id string) library.Show {
	if s, ok := a.courses[id]; ok {
		return s
	}
	if id == nceShowID {
		return a.course
	}
	return library.Show{}
}

func (a *app) openCourse(id string) { a.openShow(id) }

func (a *app) courseOpen(id string) bool { return a.page == pageShows && a.showID == id }

func (a *app) currentBuiltinCourse() (builtinCourse, bool) {
	if a.page != pageShows {
		return builtinCourse{}, false
	}
	return builtinCourseByID(a.showID)
}

func (a *app) courseUnitSwitch(c *ui.Context, bc builtinCourse) {
	if bc.unitGroups == nil {
		return
	}
	names := bc.unitGroups()
	if len(names) < 2 {
		return
	}
	if i := segmented(c, bc.switchKey, names, a.showFilter.book); i >= 0 && i != a.showFilter.book {
		a.showFilter.book = i
		a.showList = &ui.ListState{}
	}
}
