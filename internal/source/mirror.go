package source

import (
	"context"
	"errors"
	"strings"
	"unicode"
)

// FoldTitle reduces a title to its letters and digits in lower case, so that
// the same episode is recognised under two catalogues' spelling.
func FoldTitle(title string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(title) {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// PodcastMirror finds the RSS feed of a show in Apple Podcasts by its name.
// 小宇宙 pages list only a show's newest episodes and have no public feed, but
// most of its shows are also published as podcasts, with every episode. The
// show must have the same name; a result by the same author wins over one that
// merely has the same name.
func (r Resolver) PodcastMirror(ctx context.Context, title, author string) (string, error) {
	found, err := r.searchPodcasts(ctx, title)
	if err != nil {
		return "", err
	}
	want, by := FoldTitle(title), FoldTitle(author)
	best := ""
	for _, result := range found {
		if FoldTitle(result.Title) != want {
			continue
		}
		artist := FoldTitle(result.Author)
		if by != "" && artist != "" && (strings.Contains(artist, by) || strings.Contains(by, artist)) {
			return result.Link, nil
		}
		if best == "" {
			best = result.Link
		}
	}
	if best == "" {
		return "", errors.New("没有在 Apple Podcasts 里找到同名节目，无法获取更早的单集")
	}
	return best, nil
}
