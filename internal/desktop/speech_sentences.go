package desktop

import (
	"context"
	"strings"

	"earloop/internal/study"
	"earloop/internal/transcribe"
)

// recognizeSentences is Engine.Step for English that cuts sentences from the
// time each word was said at, not from the recogniser's own subtitle blocks,
// so a block never ends mid-sentence or holds several. Other languages keep the
// recogniser's blocks, as their words are not separated by spaces.
//
// A sentence still open at the end of a piece is left for the next piece: next
// is where that sentence began.
func recognizeSentences(ctx context.Context, engine transcribe.Engine, media string, from, window float64, progress func(string, int)) (srt []byte, next float64, done bool, err error) {
	srt, _, next, done, err = recognizeSentenceSegments(ctx, engine, media, from, window, progress)
	return srt, next, done, err
}

// recognizeSentenceSegments is recognizeSentences that also returns the
// word-timed sentences built from Whisper's word output, so word-level
// timestamps can be persisted on study.Segment.
func recognizeSentenceSegments(ctx context.Context, engine transcribe.Engine, media string, from, window float64, progress func(string, int)) (srt []byte, sentences []study.Segment, next float64, done bool, err error) {
	if engine.Language != "en" && engine.Language != transcribe.Auto {
		srt, next, done, err = engine.Step(ctx, media, from, window, progress)
		return srt, nil, next, done, err
	}
	engine.Words = true
	raw, next, done, err := engine.Step(ctx, media, from, window, progress)
	if err != nil || len(raw) == 0 {
		return raw, nil, next, done, err
	}
	cues, err := study.ParseChunk(raw, "words", 0)
	if err != nil {
		return nil, nil, 0, false, err
	}
	words := make([]study.TimedWord, len(cues))
	for i, cue := range cues {
		words[i] = study.TimedWord{Text: strings.TrimSpace(cue.Text), Start: cue.Start, End: cue.End}
	}
	sentences, restart, held := study.SentencesFromWords(words, done)
	if held {
		next = max(restart, from+1)
	}
	return study.FormatSRT(sentences), sentences, next, done, nil
}
