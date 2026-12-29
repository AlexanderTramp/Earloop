package desktop

import (
	"context"
	"strings"

	"earloop/internal/netx"
	"earloop/internal/source"
)

// search looks the query up in podcast and YouTube catalogues off the UI
// thread and publishes the results.
func (a *app) search() {
	query := strings.TrimSpace(a.searchQuery)
	if query == "" {
		a.reportError("请输入要搜索的节目名称。")
		return
	}
	if a.searching {
		return
	}
	a.searching, a.searched, a.searchError, a.searchResults = true, false, "", nil
	resolver := a.resolver
	opts := source.SearchOptions{SkipYouTube: a.prefs.Region == regionChina && !netx.HasProxy()}
	go func() {
		results, err := resolver.SearchWithOptions(context.Background(), query, opts)
		a.post(func() { a.finishSearch(results, err) })
	}()
}

// dropStaleSearch forgets the last search once its query has been cleared,
// so the page does not keep showing results nobody is looking for.
func (a *app) dropStaleSearch() {
	if strings.TrimSpace(a.searchQuery) == "" {
		a.searched, a.searchError, a.searchResults = false, "", nil
	}
}

// finishSearch shows the outcome of a search on the UI thread. If the query
// was cleared while it ran, the next render drops the outcome.
func (a *app) finishSearch(results []source.SearchResult, err error) {
	a.searching, a.searched = false, true
	if err != nil {
		a.searchError = err.Error()
		recordError(a.dataDir, "搜索节目失败："+err.Error())
		return
	}
	a.searchResults = results
}

// subscribe adds a search result as a subscription, through the same path as
// a pasted link.
func (a *app) subscribe(link string) {
	a.runImport("正在订阅…", func(ctx context.Context, report func(string)) (outcome, error) {
		return a.workLink(ctx, report, link)
	})
}
