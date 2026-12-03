// Package wordbook keeps the words a learner saved from subtitles, each with
// the sentence it came from, and the words they said they already know.
package wordbook

import (
	"encoding/json"
	"sort"
	"time"
)

// Word is one saved word.
type Word struct {
	// ID is the headword, lowercase.
	ID string `json:"id"`
	// Word is as it appeared in the sentence.
	Word    string `json:"word"`
	IPA     string `json:"ipa,omitempty"`
	Meaning string `json:"meaning,omitempty"`
	// Context is what the word means in the sentence it was saved from.
	Context string `json:"ctx,omitempty"`
	// Tag is the easiest exam list the word is on.
	Tag          string  `json:"tag,omitempty"`
	Sentence     string  `json:"sentence"`
	SentenceZh   string  `json:"sentenceZh,omitempty"`
	EpisodeID    string  `json:"episodeId,omitempty"`
	EpisodeTitle string  `json:"episodeTitle,omitempty"`
	Start        float64 `json:"start"`
	End          float64 `json:"end"`
	Added        int64   `json:"added"`
	// Step, Due and Mastered are the review schedule (review.go). A word saved
	// before reviews existed has none and is scheduled from the day it was added.
	Step     int  `json:"step,omitempty"`
	Due      int  `json:"due,omitempty"`
	Mastered bool `json:"mastered,omitempty"`
}

// Book is the saved words and the known words, keyed by headword.
type Book struct {
	Words map[string]Word  `json:"words"`
	Known map[string]int64 `json:"known"`
}

// New returns an empty book.
func New() *Book { return &Book{Words: map[string]Word{}, Known: map[string]int64{}} }

// Decode reads a book saved by Encode; an empty string is an empty book.
func Decode(saved string) (*Book, error) {
	b := New()
	if saved == "" {
		return b, nil
	}
	if err := json.Unmarshal([]byte(saved), b); err != nil {
		return New(), err
	}
	if b.Words == nil {
		b.Words = map[string]Word{}
	}
	if b.Known == nil {
		b.Known = map[string]int64{}
	}
	return b, nil
}

// Encode is the book as text for storage.
func (b *Book) Encode() (string, error) {
	out, err := json.Marshal(b)
	return string(out), err
}

// Save adds a word, stamping the time; a word already saved is kept as it
// is. It also stops the word counting as known.
func (b *Book) Save(w Word, now time.Time) {
	if _, ok := b.Words[w.ID]; ok {
		return
	}
	w.Added = now.Unix()
	b.Words[w.ID] = w
	delete(b.Known, w.ID)
}

// HasWord reports whether the word is saved.
func (b *Book) HasWord(id string) bool { _, ok := b.Words[id]; return ok }

// SetContext records what a saved word means in its sentence.
func (b *Book) SetContext(id, text string) {
	if w, ok := b.Words[id]; ok {
		w.Context = text
		b.Words[id] = w
	}
}

// Remove drops a saved word.
func (b *Book) Remove(id string) { delete(b.Words, id) }

// Know marks a word as known: it stops being marked as new in subtitles.
func (b *Book) Know(id string, now time.Time) { b.Known[id] = now.Unix() }

// Unknow takes a word back from the known ones.
func (b *Book) Unknow(id string) { delete(b.Known, id) }

// Newest lists the saved words, the latest first.
func (b *Book) Newest() []Word {
	out := make([]Word, 0, len(b.Words))
	for _, w := range b.Words {
		out = append(out, w)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Added != out[j].Added {
			return out[i].Added > out[j].Added
		}
		return out[i].ID < out[j].ID
	})
	return out
}
