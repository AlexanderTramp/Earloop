package desktop

import (
	"fmt"
	"strings"

	"earloop/internal/library"
	"github.com/egoist/mygo/ui"
)

// materialUngrouped is the group filter's choice for materials without a group.
const materialUngrouped = "__ungrouped__"

// kindDocument is the source heading of reading documents in the library.
const kindDocument = "文档"

var materialKindOrder = append(append([]string{}, kindOrder...), kindDocument)

// materialGroupState is the library's grouping controls: whether groups are
// being managed, the group editor's state, the source/group view and the
// group filter. Its zero value shows materials by source, unfiltered.
type materialGroupState struct {
	manage  bool
	editor  groupEditorState
	byGroup bool
	filter  string
}

// materialItem is one entry of the library: an episode or a reading document,
// with indices back into the app's lists for drawing and opening it.
type materialItem struct {
	id              string
	title           string
	kind            string
	doc             bool
	synthesized     bool
	media, document int
}

// materials lists the library's episodes and documents together, in storage
// order. It performs no I/O.
func (a *app) materials() []materialItem {
	docIDs := make(map[string]bool, len(a.documents))
	for _, d := range a.documents {
		docIDs[d.ID] = true
	}
	episodeIDs := make(map[string]bool, len(a.items))
	for _, item := range a.items {
		episodeIDs[item.Episode.ID] = true
	}
	items := make([]materialItem, 0, len(a.items)+len(a.documents))
	for i, item := range a.items {
		ep := item.Episode
		if docIDs[ep.ID] {
			// A narrated document shares its reading document's ID; its card
			// remains the document card and opens the reader.
			continue
		}
		items = append(items, materialItem{
			id: ep.ID, title: ep.Title, kind: kindOf(ep), media: i, document: -1,
		})
	}
	for i, d := range a.documents {
		items = append(items, materialItem{
			id: d.ID, title: d.Title, kind: kindDocument, doc: true,
			synthesized: episodeIDs[d.ID], media: -1, document: i,
		})
	}
	return items
}

// materialGroupName is the name of a group filter choice, or empty when the
// filter is all groups or names a group that no longer exists.
func materialGroupName(groups []library.Group, filter string) string {
	switch filter {
	case "":
		return ""
	case materialUngrouped:
		return "未分组"
	}
	for _, g := range groups {
		if g.ID == filter {
			return g.Name
		}
	}
	return ""
}

// materialFilterGroup returns the group filter that applies, dropping a filter
// for a group that no longer exists.
func materialFilterGroup(groups []library.Group, filter string) string {
	if filter == "" || filter == materialUngrouped {
		return filter
	}
	for _, g := range groups {
		if g.ID == filter {
			return filter
		}
	}
	return ""
}

// syncGroupFilter puts the group filter back on all groups when the group it
// named is no longer there, so the page and its menu agree after a deletion.
func (a *app) syncGroupFilter() {
	if a.groupUI.filter == "" || a.groupUI.filter == materialUngrouped {
		return
	}
	if materialGroupName(a.groups, a.groupUI.filter) == "" {
		a.groupUI.filter = ""
	}
}

// materialMatches reports whether a material has the search text in its title
// and belongs to the selected group filter.
func materialMatches(m materialItem, query, filter string, memberships map[string]string, groups []library.Group) bool {
	if query != "" && !strings.Contains(strings.ToLower(m.title), strings.ToLower(query)) {
		return false
	}
	switch filter {
	case "":
		return true
	case materialUngrouped:
		return memberships[m.id] == ""
	default:
		return memberships[m.id] == filter
	}
}

// materialRow is one line of the library list: a heading that starts a section
// of materials, or a material by its index in the material list.
type materialRow struct {
	heading string
	section string
	count   int
	index   int
}

func (r materialRow) key(materials []materialItem) any {
	if r.heading != "" {
		return "section:" + r.section
	}
	return "material:" + materials[r.index].id
}

// materialRows lays out the library's materials, filtered by the search text
// and group, either by source or by the selected material group. Sections
// without matching materials are left out.
func materialRows(materials []materialItem, query, filter string, memberships map[string]string, groups []library.Group, byGroup bool) []materialRow {
	filter = materialFilterGroup(groups, filter)
	if byGroup {
		return materialGroupRows(materials, query, filter, memberships, groups)
	}
	return materialSourceRows(materials, query, filter, memberships, groups)
}

func materialSourceRows(materials []materialItem, query, filter string, memberships map[string]string, groups []library.Group) []materialRow {
	sections := map[string][]int{}
	for i, m := range materials {
		if materialMatches(m, query, filter, memberships, groups) {
			sections[m.kind] = append(sections[m.kind], i)
		}
	}
	var rows []materialRow
	for _, kind := range materialKindOrder {
		indices := sections[kind]
		if len(indices) == 0 {
			continue
		}
		rows = append(rows, materialRow{heading: kind, section: kind, count: len(indices)})
		for _, i := range indices {
			rows = append(rows, materialRow{index: i})
		}
	}
	return rows
}

func materialGroupRows(materials []materialItem, query, filter string, memberships map[string]string, groups []library.Group) []materialRow {
	known := make(map[string]bool, len(groups))
	for _, g := range groups {
		known[g.ID] = true
	}
	sections := map[string][]int{}
	for i, m := range materials {
		if !materialMatches(m, query, filter, memberships, groups) {
			continue
		}
		id := memberships[m.id]
		if !known[id] {
			id = materialUngrouped
		}
		sections[id] = append(sections[id], i)
	}
	var rows []materialRow
	for _, g := range groups {
		indices := sections[g.ID]
		if len(indices) == 0 {
			continue
		}
		rows = append(rows, materialRow{heading: g.Name, section: g.ID, count: len(indices)})
		for _, i := range indices {
			rows = append(rows, materialRow{index: i})
		}
	}
	if indices := sections[materialUngrouped]; len(indices) > 0 {
		rows = append(rows, materialRow{heading: "未分组", section: materialUngrouped, count: len(indices)})
		for _, i := range indices {
			rows = append(rows, materialRow{index: i})
		}
	}
	return rows
}

// materialGridRow is a line of the library grid: a section heading, or up to a
// row of materials by index in the material list.
type materialGridRow struct {
	heading materialRow
	cards   []int
}

func (r materialGridRow) key(materials []materialItem) any {
	if r.heading.heading != "" {
		return r.heading.key(materials)
	}
	return "cards:" + materials[r.cards[0]].id
}

func materialGridRows(rows []materialRow, cols int) []materialGridRow {
	var grid []materialGridRow
	for _, row := range rows {
		switch {
		case row.heading != "":
			grid = append(grid, materialGridRow{heading: row})
		case len(grid) > 0 && len(grid[len(grid)-1].cards) > 0 && len(grid[len(grid)-1].cards) < cols:
			last := &grid[len(grid)-1]
			last.cards = append(last.cards, row.index)
		default:
			grid = append(grid, materialGridRow{cards: []int{row.index}})
		}
	}
	return grid
}

// materialVisibleIDs lists the IDs of the materials the rows show.
func materialVisibleIDs(rows []materialRow, materials []materialItem) []string {
	var ids []string
	for _, row := range rows {
		if row.heading == "" {
			ids = append(ids, materials[row.index].id)
		}
	}
	return ids
}

// materialHeading draws the heading of one section of the library, with how
// many materials it holds.
func materialHeading(c *ui.Context, row materialRow) {
	ui.Row(c.Key("library-group-"+row.section)).FillWidth().Gap(space2).AlignItems(ui.Center).Padding(space4, space1, space2, space1).Children(func() {
		ui.Text(c, row.heading).FontSize(fontBody).Bold()
		caption(c, fmt.Sprint(row.count))
	})
}

// hasMaterialEpisode reports whether the library holds an episode with this
// ID, including a document's synthesized narration.
func (a *app) hasMaterialEpisode(id string) bool {
	for _, item := range a.items {
		if item.Episode.ID == id {
			return true
		}
	}
	return false
}

// documentMaterialOf returns the material item of a document ID.
func (a *app) documentMaterialOf(id string) (library.DocumentInfo, bool) {
	for _, d := range a.documents {
		if d.ID == id {
			return d, true
		}
	}
	return library.DocumentInfo{}, false
}

// dropDocument deletes a plain reading document that has no synthetic episode.
// The caller reloads the material state once after its deletions. A document
// with a same-ID episode goes through dropEpisode's transaction instead.
func (a *app) dropDocument(id string) (gone library.DocumentInfo, ok bool) {
	gone, found := a.documentMaterialOf(id)
	if !found {
		return gone, false
	}
	a.cancelNarration(id)
	if err := a.store.DeleteDocument(id); err != nil {
		a.reportError("删除失败：" + err.Error())
		return gone, false
	}
	return gone, true
}

// clearDocumentDerived cancels narration and clears its safe WAV cache for a
// deleted document. The original file the learner imported is never touched.
func (a *app) clearDocumentDerived(id string) {
	a.cancelNarration(id)
	a.removeNarrationCache(id)
}

// moveMaterials moves the selected materials to a group, or to ungrouped when
// group is empty, and reloads the library's material state.
func (a *app) moveMaterials(ids []string, group string) error {
	if err := a.store.MoveMaterials(ids, group); err != nil {
		return err
	}
	return a.reloadMaterials()
}
