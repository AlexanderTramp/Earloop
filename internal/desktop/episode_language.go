package desktop

import (
	"earloop/internal/study"
	"earloop/internal/transcribe"
)

// languageSample is how many sentences tell the language of an episode.
const languageSample = 40

// isEnglish reports whether the episode is spoken in English, from the first
// sentences of its transcript. An episode without sentences yet, such as one
// still being recognised, counts as English, the app's default. Dictation,
// shadowing and the grammar analysis are for English only.
func isEnglish(ep study.Episode) bool {
	texts := make([]string, 0, languageSample)
	for _, s := range ep.Segments {
		if len(texts) == languageSample {
			break
		}
		texts = append(texts, s.Text)
	}
	return transcribe.Language(texts...) == "en"
}
