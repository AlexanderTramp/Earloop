package desktop

import (
	"os"
	"strings"
	"time"

	"earloop/internal/study"
	"earloop/internal/wordbook"
)

// maybeInjectMockReviews populates realistic in-memory review cards and due
// words derived from the user's real loaded episodes when EARLOOP_MOCK_REVIEW=1
// is set, without modifying the local database.
func (a *app) maybeInjectMockReviews() {
	if os.Getenv("EARLOOP_MOCK_REVIEW") != "1" {
		return
	}
	today := study.ReviewDay(time.Now())
	now := time.Now().Unix()

	// Pick real English segments from loaded episodes so audio, video and covers work natively.
	type candidate struct {
		ep  study.Episode
		seg study.Segment
	}
	var pool []candidate
	for _, item := range a.items {
		ep := item.Episode
		if !isEnglish(ep) || len(ep.Segments) == 0 {
			continue
		}
		for _, seg := range ep.Segments {
			if len(strings.Fields(seg.Text)) >= 5 && seg.End > seg.Start {
				pool = append(pool, candidate{ep: ep, seg: seg})
				if len(pool) >= 12 {
					break
				}
			}
		}
		if len(pool) >= 12 {
			break
		}
	}

	makeCard := func(c candidate, status study.ReviewStatus, due, stuck int, missFirst bool) study.SentenceReview {
		var base *study.Grade
		if missFirst {
			words := strings.Fields(c.seg.Text)
			if len(words) >= 3 {
				base = &study.Grade{
					Changes: []study.WordChange{
						{Kind: "missing", Text: words[len(words)/2]},
						{Kind: "missing", Text: words[len(words)-1]},
					},
				}
			}
		}
		return study.SentenceReview{
			ReviewKey: study.ReviewKey{
				EpisodeID: c.ep.ID,
				Version:   c.ep.TranscriptVersion,
				SegmentID: c.seg.ID,
			},
			Prompt:    c.seg,
			Baseline:  base,
			Status:    status,
			Due:       due,
			StuckDays: stuck,
			Manual:    true,
			Activity:  now,
		}
	}

	var mocks []study.SentenceReview
	for i, c := range pool {
		switch {
		case i < 3:
			mocks = append(mocks, makeCard(c, study.ReviewPending, today, 0, true))
		case i < 5:
			mocks = append(mocks, makeCard(c, study.ReviewHard, today, 3, true))
		case i < 7:
			mocks = append(mocks, makeCard(c, study.ReviewPending, today+2, 0, true))
		case i < 10:
			mocks = append(mocks, makeCard(c, study.ReviewDone, today, 0, false))
		}
	}
	if len(mocks) > 0 {
		a.review.cards = append(a.review.cards, mocks...)
	}

	// Inject 3 due words + 1 mastered word in memory so both word review and status pills are previewable.
	book := a.words()
	sampleWords := []wordbook.Word{
		{
			ID:         "sparkling",
			Word:       "sparkling",
			IPA:        "ˈspɑːr.klɪŋ",
			Context:    "adj. 闪耀的；充满活力的",
			Sentence:   "There are so many sparkling stars up there.",
			SentenceZh: "那里有无数闪闪发光的星辰。",
			Step:       1,
			Due:        today,
			Added:      now,
		},
		{
			ID:         "subtle",
			Word:       "subtle",
			IPA:        "ˈsʌt.əl",
			Context:    "adj. 微妙的，不易察觉的",
			Sentence:   "Hear the subtle rhythm of everyday speech.",
			SentenceZh: "聆听日常口语中微妙的节奏。",
			Step:       2,
			Due:        today,
			Added:      now - 10,
		},
		{
			ID:         "mystery",
			Word:       "mystery",
			IPA:        "ˈmɪs.tər.i",
			Context:    "n. 神秘事物，奥秘",
			Sentence:   "Space is full of mystery and wonder.",
			SentenceZh: "宇宙充满了神秘与奇观。",
			Step:       3,
			Due:        today,
			Added:      now - 20,
		},
		{
			ID:         "genuine",
			Word:       "genuine",
			IPA:        "ˈdʒen.ju.ɪn",
			Context:    "adj. 真诚的；真正的",
			Sentence:   "She showed genuine interest in our story.",
			SentenceZh: "她对我们的故事表现出了真诚的兴趣。",
			Step:       5,
			Due:        today + 14,
			Mastered:   true,
			Added:      now - 30,
		},
	}
	if book.Words == nil {
		book.Words = map[string]wordbook.Word{}
	}
	for _, w := range sampleWords {
		if _, exists := book.Words[w.ID]; !exists {
			book.Words[w.ID] = w
		}
	}
}
