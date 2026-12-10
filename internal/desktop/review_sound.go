package desktop

import (
	"math"
	"sync"

	"github.com/egoist/mygo/audio"
)

// resultSound is a short cue for the outcome of a reviewed sentence or round.
type resultSound int

const (
	// soundCorrect is a sentence written right that does not graduate.
	soundCorrect resultSound = iota
	// soundMastered is a sentence written right on its own and finished.
	soundMastered
	// soundMissed is a sentence that was not written right.
	soundMissed
	// soundRoundDone is a round that came to something.
	soundRoundDone
)

// cueNote is one note of a cue: a pitch in hertz and a length in seconds.
type cueNote struct{ hertz, seconds float64 }

const (
	cueRate = 44100
	// cueGain keeps every cue well under the recorded speech, which plays at
	// full volume, so a cue never covers the sentence being listened to.
	cueGain = 0.16
)

// cueNotes are the notes of every cue: a soft tick for right, a rising third
// for mastered, a low falling second for missed, and a rising arpeggio for a
// round. They are sine tones with a short attack and a smooth decay.
var cueNotes = map[resultSound][]cueNote{
	soundCorrect:   {{659.25, .11}},
	soundMastered:  {{523.25, .09}, {783.99, .20}},
	soundMissed:    {{329.63, .10}, {261.63, .18}},
	soundRoundDone: {{523.25, .09}, {659.25, .09}, {783.99, .09}, {1046.5, .26}},
}

// cueSamples renders the notes of a cue as mono samples.
func cueSamples(notes []cueNote) []float32 {
	var out []float32
	for _, n := range notes {
		frames := int(n.seconds * float64(cueRate))
		attack := cueRate * 8 / 1000
		for i := range frames {
			t := float64(i) / cueRate
			envelope := math.Exp(-5 * float64(i) / float64(frames))
			if i < attack {
				envelope *= float64(i) / float64(attack)
			}
			if tail := frames - i; tail < attack {
				envelope *= float64(tail) / float64(attack)
			}
			wave := math.Sin(2*math.Pi*n.hertz*t) + .22*math.Sin(4*math.Pi*n.hertz*t)
			out = append(out, float32(cueGain*envelope*wave/1.22))
		}
	}
	return out
}

var (
	cueSoundsOnce sync.Once
	cueSounds     map[resultSound]*audio.Sound
)

// playResultSound plays a cue; tests replace it.
var playResultSound = func(kind resultSound) {
	cueSoundsOnce.Do(func() {
		cueSounds = map[resultSound]*audio.Sound{}
		for kind, notes := range cueNotes {
			cueSounds[kind] = audio.NewSound(cueRate, 1, cueSamples(notes))
		}
	})
	if sound := cueSounds[kind]; sound != nil {
		sound.Play()
	}
}

// resultCue makes the cue of a result when the learner has not turned the
// sounds off. It is called where the result is saved, never from a view, so a
// redraw, a return to the page or a repeated click cannot sound it twice.
func (a *app) resultCue(kind resultSound) {
	if a.prefs.ReviewSounds {
		playResultSound(kind)
	}
}
