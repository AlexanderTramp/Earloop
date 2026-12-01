package transcribe

import "unicode"

// Language guesses the spoken language of an episode from the texts that
// describe it, such as its title and the name of its show. It returns "zh"
// when they are mostly Chinese and "en" otherwise, which is the app's
// default: Whisper's English-only models cannot recognise Chinese.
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
