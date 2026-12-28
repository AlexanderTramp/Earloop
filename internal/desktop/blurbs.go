package desktop

import (
	"strings"

	"earloop/internal/assistant"
	"earloop/internal/library"
	"earloop/internal/providers"
)

// Many channels begin every description with the same sign-up pitch, which
// tells nothing about the episode. Where a show does that, the list shows a
// one-line AI summary of the episode instead.

const (
	openingWords   = 4    // words that decide whether two descriptions open alike
	minRepeats     = 3    // episodes that must open alike to call it a pitch
	blurbSlots     = 2    // summaries generated at the same time
	blurbSourceMax = 1500 // characters of a description sent to the model
)

// blurbs holds the summaries of the episodes of the show being browsed.
// Everything here is touched on the UI thread only; generating runs in the
// background.
type blurbs struct {
	showID   string
	count    int
	opening  []string          // words every repeated opening shares; empty when none repeat
	summary  map[string]string // key of an episode to its finished summary
	asked    map[string]bool   // generation started; a failure is not retried
	inFlight chan struct{}
}

// repeatedOpening finds the pitch a show opens its descriptions with: the
// words shared by the descriptions that start alike, provided at least
// minRepeats of them do and they are at least half of those with a text. It
// is nil for a show whose descriptions differ, such as one that writes a
// real blurb for every episode.
func repeatedOpening(descriptions []string) []string {
	groups := map[string][][]string{}
	texts := 0
	for _, d := range descriptions {
		words := strings.Fields(d)
		if len(words) == 0 {
			continue
		}
		texts++
		if len(words) >= openingWords {
			key := strings.ToLower(strings.Join(words[:openingWords], " "))
			groups[key] = append(groups[key], words)
		}
	}
	var best [][]string
	for _, g := range groups {
		if len(g) > len(best) {
			best = g
		}
	}
	if len(best) < minRepeats || len(best)*2 < texts {
		return nil
	}
	common := best[0]
	for _, words := range best[1:] {
		n := 0
		for n < len(common) && n < len(words) && strings.EqualFold(common[n], words[n]) {
			n++
		}
		common = common[:n]
	}
	return append([]string(nil), common...)
}

// withoutOpening drops the shared pitch from the start of a description.
func withoutOpening(description string, opening []string) string {
	words := strings.Fields(description)
	if len(opening) == 0 || len(words) < len(opening) {
		return description
	}
	for i, w := range opening {
		if !strings.EqualFold(words[i], w) {
			return description
		}
	}
	return strings.Join(words[len(opening):], " ")
}

// prepareBlurbs studies the descriptions of the episodes now listed, once
// for each list.
func (a *app) prepareBlurbs(showID string, items []library.ShowItem) {
	b := &a.blurbs
	if b.summary == nil {
		b.summary, b.asked, b.inFlight = map[string]string{}, map[string]bool{}, make(chan struct{}, blurbSlots)
	}
	if b.showID == showID && b.count == len(items) {
		return
	}
	descriptions := make([]string, len(items))
	for i, item := range items {
		descriptions[i] = item.Description
	}
	b.showID, b.count, b.opening = showID, len(items), repeatedOpening(descriptions)
}

// itemBlurb is the text to show under an episode's title. aiMade tells that
// it is a summary written by the model. For a show with a repeated pitch that
// is the summary once it is ready (and it is asked for as the row appears);
// until then, or without a model, the description with the pitch cut off.
func (a *app) itemBlurb(show library.Show, item library.ShowItem) (text string, aiMade bool) {
	b := &a.blurbs
	if len(b.opening) == 0 {
		return item.Description, false
	}
	key := show.ID + "\x00" + item.GUID
	if s, ok := b.summary[key]; ok {
		return s, true
	}
	a.requestBlurb(key, item)
	return withoutOpening(item.Description, b.opening), false
}

// requestBlurb has the model summarise an episode in the background, unless
// it was asked before or no model is chosen for the task.
func (a *app) requestBlurb(key string, item library.ShowItem) {
	b := &a.blurbs
	if b.asked[key] || strings.TrimSpace(item.Description) == "" {
		return
	}
	provider, model, err := a.prov.settings.Resolve(providers.TaskAsk)
	if err != nil {
		return
	}
	b.asked[key] = true
	description := item.Description
	if r := []rune(description); len(r) > blurbSourceMax {
		description = string(r[:blurbSourceMax])
	}
	request := assistant.Request{Kind: "blurb", Title: item.Title, Description: description}
	var result assistant.Result
	a.background(func() {
		b.inFlight <- struct{}{}
		defer func() { <-b.inFlight }()
		result, err = a.generateTextWithDiag(diagAISourceBlurb, provider, model, request, strings.TrimSpace)
	}, func() {
		if err != nil || result.Text == "" {
			return
		}
		b.summary[key] = result.Text
		if u := result.Usage; u.Prompt+u.Completion > 0 {
			a.recordUsage(provider, model, providers.TaskAsk, u.Prompt, u.Completion)
		}
	})
}
