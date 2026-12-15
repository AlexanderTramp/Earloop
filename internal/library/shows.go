package library

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/sqlite"
)

type BiliList struct {
	Title, URL, Cover string
	Total             int
	Items             []ShowItem `json:"items,omitempty"`
}

// Show is a subscribed podcast. Unsubscribing never removes imported episodes
// or their learning records.
type Show struct {
	BiliFilled   bool       `json:"biliFilled,omitempty"`
	BiliOrdered  bool       `json:"biliOrdered,omitempty"`
	BiliDirReady bool       `json:"biliDirReady,omitempty"`
	BiliLists    []BiliList `json:"biliLists"`
	Partial      bool       `json:"partial,omitempty"`
	ID           string     `json:"id"`
	FeedURL      string     `json:"feedUrl"`
	Title        string     `json:"title"`
	Author       string     `json:"author,omitempty"`
	Cover        string     `json:"cover,omitempty"`
	CheckedAt    int64      `json:"checkedAt,omitempty"`
	// Banner, Handle, About and Stats describe a YouTube channel.
	Banner string `json:"banner,omitempty"`
	Handle string `json:"handle,omitempty"`
	About  string `json:"about,omitempty"`
	Stats  string `json:"stats,omitempty"`
	// Loaded counts the playlist positions read so far when a YouTube
	// subscription was asked for older videos; Complete says the playlist has
	// no more.
	Loaded int `json:"loaded,omitempty"`
	// Mirror is the podcast feed that older episodes of a 小宇宙 show are read
	// from, which the show's own pages do not list.
	Mirror   string `json:"mirror,omitempty"`
	Complete bool   `json:"complete,omitempty"`
	Error    string `json:"error,omitempty"`
	// Total and Imported are counted when shows are listed.
	Total    int `json:"-"`
	Imported int `json:"-"`
}

// ShowItem is an episode a feed lists. EpisodeID is set once it has been
// imported into the library.
type ShowItem struct {
	GUID          string `json:"guid"`
	Title         string `json:"title"`
	Description   string `json:"description,omitempty"`
	AudioURL      string `json:"audioUrl"`
	TranscriptURL string `json:"transcriptUrl,omitempty"`
	Thumb         string `json:"thumb,omitempty"`
	Published     int64  `json:"published,omitempty"`
	Views         int64  `json:"views,omitempty"`
	// Duration is the length in seconds when the listing says it.
	Duration float64 `json:"duration,omitempty"`
	// Position is the item's place in a creator's upload listing (1 is newest).
	Position  int    `json:"position,omitempty"`
	EpisodeID string `json:"-"`
}

// SaveShow inserts or updates a show and merges its episodes by GUID. It
// returns how many episodes were new. Import state is never overwritten.
func (s *Store) SaveShow(show Show, items []ShowItem) (int, error) {
	before, err := s.countItems(show.ID)
	if err != nil {
		return 0, err
	}
	doc, err := json.Marshal(show)
	if err != nil {
		return 0, err
	}
	statements := []sqlite.Statement{{SQL: `INSERT INTO shows(id,document,added_at) VALUES(?,?,?) ON CONFLICT(id) DO UPDATE SET document=excluded.document`, Args: []any{show.ID, string(doc), time.Now().Unix()}}}
	// Collections publish their full membership in display order. Replace only
	// the listing, never the underlying episodes or practice records.
	bili := strings.HasPrefix(show.FeedURL, "https://space.bilibili.com/")
	collection := bili && strings.Contains(show.FeedURL, "/lists/")
	added := 0
	if collection {
		old, err := s.ShowItems(show.ID)
		if err != nil {
			return 0, err
		}
		known := make(map[string]bool)
		for _, item := range old {
			known[item.GUID] = true
		}
		for _, item := range items {
			if !known[item.GUID] {
				added++
			}
		}
		statements = append(statements, sqlite.Statement{SQL: "DELETE FROM show_items WHERE show_id=?", Args: []any{show.ID}})
	} else if bili {
		// A detail fill carries no listing position; keep the one already saved.
		old, err := s.ShowItems(show.ID)
		if err != nil {
			return 0, err
		}
		positions := make(map[string]int, len(old))
		for _, item := range old {
			if item.Position > 0 {
				positions[item.GUID] = item.Position
			}
		}
		for i := range items {
			if items[i].Position == 0 {
				items[i].Position = positions[items[i].GUID]
			}
		}
	}
	for _, item := range items {
		b, err := json.Marshal(item)
		if err != nil {
			return 0, err
		}
		statements = append(statements, sqlite.Statement{SQL: `INSERT INTO show_items(show_id,guid,document,published) VALUES(?,?,?,?) ON CONFLICT(show_id,guid) DO UPDATE SET document=excluded.document,published=excluded.published`, Args: []any{show.ID, item.GUID, string(b), item.Published}})
	}
	if bili {
		statements = append(statements, sqlite.Statement{SQL: `UPDATE show_items SET episode_id=coalesce((SELECT id FROM episodes WHERE json_extract(document,'$.sourceUrl')=json_extract(show_items.document,'$.audioUrl') LIMIT 1),'') WHERE show_id=? AND episode_id=''`, Args: []any{show.ID}})
	}
	if _, err = s.db.Transaction(context.Background(), statements); err != nil {
		return 0, err
	}
	if collection {
		return added, nil
	}
	after, err := s.countItems(show.ID)
	return after - before, err
}

// countItems counts the episodes a show lists.
func (s *Store) countItems(showID string) (int, error) {
	r, err := s.db.Query(context.Background(), `SELECT COUNT(*) FROM show_items WHERE show_id=?`, showID)
	if err != nil {
		return 0, err
	}
	return int(r.Values[0][0].(int64)), nil
}

// RecentGUIDs names the episodes a show already lists, newest first, at most
// limit of them: a re-read of its feed stops when it reaches one.
func (s *Store) RecentGUIDs(showID string, limit int) (map[string]bool, error) {
	r, err := s.db.Query(context.Background(), `SELECT guid FROM show_items WHERE show_id=? ORDER BY published DESC, rowid LIMIT ?`, showID, limit)
	if err != nil {
		return nil, err
	}
	guids := make(map[string]bool, len(r.Values))
	for _, row := range r.Values {
		guids[row[0].(string)] = true
	}
	return guids, nil
}

// Shows lists subscriptions by title with episode and import counts.
func (s *Store) Shows() ([]Show, error) {
	r, err := s.db.Query(context.Background(), `SELECT shows.document,
		(SELECT COUNT(*) FROM show_items WHERE show_id=shows.id),
		(SELECT COUNT(*) FROM show_items WHERE show_id=shows.id AND episode_id<>'')
		FROM shows ORDER BY added_at DESC, id`)
	if err != nil {
		return nil, err
	}
	shows := make([]Show, 0, len(r.Values))
	for _, row := range r.Values {
		var show Show
		if err = json.Unmarshal([]byte(row[0].(string)), &show); err != nil {
			return nil, fmt.Errorf("订阅数据无法读取：%w", err)
		}
		show.Total, show.Imported = int(row[1].(int64)), int(row[2].(int64))
		shows = append(shows, show)
	}
	return shows, nil
}

// ShowItems lists a show's episodes, newest first. A Bilibili space keeps the
// creator's upload order even for items whose metadata has not arrived, and a
// collection keeps its publisher order.
func (s *Store) ShowItems(showID string) ([]ShowItem, error) {
	order := `published DESC, rowid`
	if r, e := s.db.Query(context.Background(), `SELECT json_extract(document,'$.feedUrl') FROM shows WHERE id=?`, showID); e == nil && len(r.Values) > 0 && r.Values[0][0] != nil {
		feedURL, _ := r.Values[0][0].(string)
		switch {
		case strings.HasPrefix(feedURL, "https://space.bilibili.com/") && strings.Contains(feedURL, "/lists/"):
			order = `rowid`
		case strings.HasPrefix(feedURL, "https://space.bilibili.com/") && strings.HasSuffix(feedURL, "/video"):
			order = `CASE WHEN COALESCE(json_extract(document,'$.position'),0)>0 THEN json_extract(document,'$.position') ELSE 2147483647 END, published DESC, rowid`
		}
	}
	r, err := s.db.Query(context.Background(), `SELECT document,episode_id FROM show_items WHERE show_id=? ORDER BY `+order, showID)
	if err != nil {
		return nil, err
	}
	items := make([]ShowItem, 0, len(r.Values))
	for _, row := range r.Values {
		var item ShowItem
		if err = json.Unmarshal([]byte(row[0].(string)), &item); err != nil {
			return nil, fmt.Errorf("订阅单集无法读取：%w", err)
		}
		item.EpisodeID = row[1].(string)
		items = append(items, item)
	}
	return items, nil
}

// MarkImported records which library episode an item became.
func (s *Store) MarkImported(showID, guid, episodeID string) error {
	_, err := s.db.Execute(context.Background(), `UPDATE show_items SET episode_id=? WHERE show_id=? AND guid=?`, episodeID, showID, guid)
	return err
}

// SetShowError records the last refresh outcome; an empty message clears it.
func (s *Store) SetShowError(showID, message string) error {
	r, err := s.db.Query(context.Background(), `SELECT document FROM shows WHERE id=?`, showID)
	if err != nil || len(r.Values) == 0 {
		return err
	}
	var show Show
	if err = json.Unmarshal([]byte(r.Values[0][0].(string)), &show); err != nil {
		return err
	}
	show.Error = message
	show.CheckedAt = time.Now().Unix()
	b, err := json.Marshal(show)
	if err != nil {
		return err
	}
	_, err = s.db.Execute(context.Background(), `UPDATE shows SET document=? WHERE id=?`, string(b), showID)
	return err
}

// DeleteShow unsubscribes. It leaves the imported episodes alone; deleting
// those is up to the caller.
func (s *Store) DeleteShow(showID string) error {
	_, err := s.db.Transaction(context.Background(), []sqlite.Statement{
		{SQL: `DELETE FROM show_items WHERE show_id=?`, Args: []any{showID}},
		{SQL: `DELETE FROM shows WHERE id=?`, Args: []any{showID}},
	})
	return err
}

// ImportedItems maps each library episode that came from a subscription to
// the listing it was imported from, which knows its picture.
func (s *Store) ImportedItems() (map[string]RecentItem, error) {
	r, err := s.db.Query(context.Background(), `SELECT episode_id,show_id,document FROM show_items WHERE episode_id<>''`)
	if err != nil {
		return nil, err
	}
	imported := make(map[string]RecentItem, len(r.Values))
	for _, row := range r.Values {
		item := RecentItem{ShowID: row[1].(string)}
		if err = json.Unmarshal([]byte(row[2].(string)), &item.Item); err != nil {
			return nil, fmt.Errorf("订阅单集无法读取：%w", err)
		}
		imported[row[0].(string)] = item
	}
	return imported, nil
}

// RecentItem is an episode a subscription lists that has not been imported.
type RecentItem struct {
	ShowID string
	Item   ShowItem
}

// RecentShowItems lists the newest episodes across all subscriptions that are
// not in the library yet, leaving out the shows named in skip.
func (s *Store) RecentShowItems(limit int, skip ...string) ([]RecentItem, error) {
	query := `SELECT show_id,document FROM show_items WHERE episode_id=''`
	var args []any
	for _, id := range skip {
		query += ` AND show_id<>?`
		args = append(args, id)
	}
	r, err := s.db.Query(context.Background(), query+` ORDER BY published DESC, rowid LIMIT ?`, append(args, limit)...)
	if err != nil {
		return nil, err
	}
	items := make([]RecentItem, 0, len(r.Values))
	for _, row := range r.Values {
		recent := RecentItem{ShowID: row[0].(string)}
		if err = json.Unmarshal([]byte(row[1].(string)), &recent.Item); err != nil {
			return nil, fmt.Errorf("订阅单集无法读取：%w", err)
		}
		items = append(items, recent)
	}
	return items, nil
}

// MarkVideoImported connects matching listings across channels and collections.
func (s *Store) MarkVideoImported(link, id string) error {
	_, err := s.db.Execute(context.Background(), `UPDATE show_items SET episode_id=? WHERE json_extract(document,'$.audioUrl')=?`, id, link)
	return err
}
