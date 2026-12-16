package transcribe

import "unicode"

// Auto asks the recogniser to detect the spoken language from the audio.
const Auto = "auto"

// Language guesses the spoken language of an episode from its transcript.
// It returns "zh" when the text is mostly Chinese and "en" otherwise. Titles
// never choose the recognition language: the audio does.
func Language(texts ...string) string {
	han, latin := 0, 0
	for _, text := range texts {
		for _, r := range text {
			switch {
			case unicode.Is(unicode.Han, r):
				han++
			case r < unicode.MaxASCII && unicode.IsLetter(r):
				latin++
			}
		}
	}
	if han >= 2 && han*2 >= latin {
		return "zh"
	}
	return "en"
}

// HasHan reports whether text contains Chinese characters.
func HasHan(text string) bool {
	for _, r := range text {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}
