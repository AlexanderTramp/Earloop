// Package outcome turns recorded learning events into the statistics of the
// 学习成果 page. Events carry the local day they happened on and deduplicate
// by day, material and practice unit; the package has no UI or database
// dependency.
package outcome

import (
	"math"
	"sort"
	"strings"
	"time"
)

// DayFormat writes a local civil day in the form events store it in.
const DayFormat = "2006-01-02"

// Event kinds. A word event records a word becoming mastered, a word review
// event records an answered word review, and all others record work on a
// sentence of an episode.
const (
	KindListen     = "listen"
	KindShadow     = "shadow"
	KindDictation  = "dictation"
	KindReview     = "review"
	KindWord       = "word"
	KindWordReview = "word-review"
)

// How an answer was given. Historical records that cannot prove whether the
// original was shown stay unknown instead of being counted as independent.
const (
	IndependenceIndependent = "independent"
	IndependenceAssisted    = "assisted"
	IndependenceUnknown     = "unknown"
)

// Event is one effective learning behavior. UnitID is the practice-unit ID
// for a sentence, or the saved word ID for a word mastery event. Independence
// and Correct are meaningful for sentence answers.
type Event struct {
	Day          string
	Kind         string
	EpisodeID    string
	Version      string
	UnitID       string
	EpisodeTitle string
	Independence string
	Correct      bool
	CreatedAt    int64
}

// DayOf writes the local civil day of t.
func DayOf(t time.Time) string {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Format(DayFormat)
}

// Accuracy is a correct count over its denominator. Has is false when the
// denominator is zero, which is shown as no data rather than as zero.
type Accuracy struct {
	Correct int
	Total   int
}

func (a Accuracy) Has() bool { return a.Total > 0 }

func (a Accuracy) Percent() int {
	if a.Total <= 0 {
		return 0
	}
	return int(math.Round(float64(a.Correct) * 100 / float64(a.Total)))
}

// Material is one related episode of a day, with the distinct sentence units
// practised in it that day.
type Material struct {
	EpisodeID string
	Title     string
	Units     int
	// Segments are the sentence IDs practised in it that day, sorted, so a
	// caller that holds the episode can add up their playing time.
	Segments []string
}

// Day is the daily detail of one local date.
type Day struct {
	Day           string
	Active        bool
	Units         int
	Dictation     int
	Listening     int
	Shadowing     int
	Review        int
	Words         int
	ReviewedWords int
	Accuracy      Accuracy
	Materials     []Material
}

// Period is a stretch of local dates, used for the month comparison.
type Period struct {
	From, To   string
	ActiveDays int
	Units      int
	Words      int
	Accuracy   Accuracy
}

// Summary is everything the page and the home row show.
type Summary struct {
	MasteredWords int
	LearningDays  int
	PracticeUnits int
	Accuracy      Accuracy
	ByDay         map[string]Day
	Trend         []Day // 30 days ending today, oldest first
	ThisMonth     Period
	LastMonth     Period
	// HasLastMonth says last month's same-date span has at least one
	// effective record, so a comparison is grounded rather than guessed.
	HasLastMonth bool
}

// DayOf returns the detail of a date, or an inactive day when none exists.
func (s Summary) DayOf(day string) Day {
	if d, ok := s.ByDay[day]; ok {
		return d
	}
	return Day{Day: day}
}

// Summarize groups events and computes the page's metrics for now. mastered is
// the current number of mastered saved words, which may include words
// mastered before mastery dates were recorded.
func Summarize(events []Event, now time.Time, mastered int) Summary {
	cleaned := uniqueEvents(events)
	sort.SliceStable(cleaned, func(i, j int) bool {
		if cleaned[i].CreatedAt != cleaned[j].CreatedAt {
			return cleaned[i].CreatedAt < cleaned[j].CreatedAt
		}
		if cleaned[i].Day != cleaned[j].Day {
			return cleaned[i].Day < cleaned[j].Day
		}
		if cleaned[i].Kind != cleaned[j].Kind {
			return cleaned[i].Kind < cleaned[j].Kind
		}
		return unitKey(cleaned[i]) < unitKey(cleaned[j])
	})

	type dayAccum struct {
		active                          bool
		units                           map[string]bool
		listen, shadow, dictate, review map[string]bool
		words, reviewed                 map[string]bool
		materials                       map[string]map[string]bool
		segments                        map[string]map[string]bool
		titles                          map[string]string
	}
	acc := map[string]*dayAccum{}
	get := func(day string) *dayAccum {
		d := acc[day]
		if d == nil {
			d = &dayAccum{
				units: map[string]bool{}, listen: map[string]bool{}, shadow: map[string]bool{},
				dictate: map[string]bool{}, review: map[string]bool{}, words: map[string]bool{},
				reviewed:  map[string]bool{},
				materials: map[string]map[string]bool{}, segments: map[string]map[string]bool{},
				titles: map[string]string{},
			}
			acc[day] = d
		}
		return d
	}
	addMaterial := func(d *dayAccum, e Event, unit string, sentence bool) {
		if e.EpisodeID == "" {
			return
		}
		if _, ok := d.materials[e.EpisodeID]; !ok {
			d.materials[e.EpisodeID] = map[string]bool{}
		}
		if sentence && unit != "" {
			d.materials[e.EpisodeID][unit] = true
		}
		if sentence && e.UnitID != "" {
			if _, ok := d.segments[e.EpisodeID]; !ok {
				d.segments[e.EpisodeID] = map[string]bool{}
			}
			d.segments[e.EpisodeID][e.UnitID] = true
		}
		if e.EpisodeTitle != "" {
			if _, ok := d.titles[e.EpisodeID]; !ok {
				d.titles[e.EpisodeID] = e.EpisodeTitle
			}
		}
	}

	answerFirst := map[string]Event{}
	for _, e := range cleaned {
		if e.Day == "" {
			continue
		}
		d := get(e.Day)
		switch e.Kind {
		case KindWord:
			if e.UnitID == "" {
				continue
			}
			d.words[e.UnitID] = true
			d.active = true
			addMaterial(d, e, "", false)
		case KindWordReview:
			if e.UnitID == "" {
				continue
			}
			d.reviewed[e.UnitID] = true
			d.active = true
			addMaterial(d, e, "", false)
		case KindListen, KindShadow, KindDictation, KindReview:
			if e.UnitID == "" {
				continue
			}
			key := unitKey(e)
			d.units[key] = true
			d.active = true
			switch e.Kind {
			case KindListen:
				d.listen[key] = true
			case KindShadow:
				d.shadow[key] = true
			case KindDictation:
				d.dictate[key] = true
			case KindReview:
				d.review[key] = true
			}
			addMaterial(d, e, key, true)
			if e.Kind == KindDictation || e.Kind == KindReview {
				answerKey := e.Day + "\x00" + key
				if _, ok := answerFirst[answerKey]; !ok {
					answerFirst[answerKey] = e
				}
			}
		}
	}

	byDay := make(map[string]Day, len(acc))
	answerByDay := map[string]*Accuracy{}
	for key, e := range answerFirst {
		day := key
		if i := strings.IndexByte(key, 0); i >= 0 {
			day = key[:i]
		}
		if e.Independence != IndependenceIndependent {
			continue
		}
		a := answerByDay[day]
		if a == nil {
			a = &Accuracy{}
			answerByDay[day] = a
		}
		a.Total++
		if e.Correct {
			a.Correct++
		}
	}

	var totalUnits, totalDays, totalCorrect, totalIndependent int
	for day, d := range acc {
		stats := Day{
			Day: day, Active: d.active, Units: len(d.units),
			Dictation: len(d.dictate), Listening: len(d.listen), Shadowing: len(d.shadow),
			Review: len(d.review), Words: len(d.words), ReviewedWords: len(d.reviewed),
		}
		if a := answerByDay[day]; a != nil {
			stats.Accuracy = *a
			totalCorrect += a.Correct
			totalIndependent += a.Total
		}
		for id, units := range d.materials {
			title := d.titles[id]
			if title == "" {
				title = id
			}
			segments := make([]string, 0, len(d.segments[id]))
			for seg := range d.segments[id] {
				segments = append(segments, seg)
			}
			sort.Strings(segments)
			stats.Materials = append(stats.Materials, Material{EpisodeID: id, Title: title, Units: len(units), Segments: segments})
		}
		sort.Slice(stats.Materials, func(i, j int) bool {
			if stats.Materials[i].Units != stats.Materials[j].Units {
				return stats.Materials[i].Units > stats.Materials[j].Units
			}
			if stats.Materials[i].Title != stats.Materials[j].Title {
				return stats.Materials[i].Title < stats.Materials[j].Title
			}
			return stats.Materials[i].EpisodeID < stats.Materials[j].EpisodeID
		})
		byDay[day] = stats
		if stats.Active {
			totalDays++
		}
		totalUnits += stats.Units
	}

	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	trend := make([]Day, 0, 30)
	for i := 29; i >= 0; i-- {
		day := DayOf(today.AddDate(0, 0, -i))
		if d, ok := byDay[day]; ok {
			trend = append(trend, d)
		} else {
			trend = append(trend, Day{Day: day})
		}
	}

	thisMonthStart := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, today.Location())
	lastMonthStart := thisMonthStart.AddDate(0, -1, 0)
	thisMonth := periodOf(byDay, DayOf(thisMonthStart), DayOf(today))
	lastFrom := DayOf(lastMonthStart)
	lastEndDay := min(today.Day(), daysInMonth(lastMonthStart))
	lastTo := DayOf(time.Date(lastMonthStart.Year(), lastMonthStart.Month(), lastEndDay, 0, 0, 0, 0, today.Location()))
	lastMonth := periodOf(byDay, lastFrom, lastTo)
	hasLast := lastMonth.ActiveDays > 0 || lastMonth.Units > 0 || lastMonth.Words > 0

	return Summary{
		MasteredWords: mastered,
		LearningDays:  totalDays,
		PracticeUnits: totalUnits,
		Accuracy:      Accuracy{Correct: totalCorrect, Total: totalIndependent},
		ByDay:         byDay,
		Trend:         trend,
		ThisMonth:     thisMonth,
		LastMonth:     lastMonth,
		HasLastMonth:  hasLast,
	}
}

func daysInMonth(t time.Time) int {
	return time.Date(t.Year(), t.Month()+1, 0, 0, 0, 0, 0, t.Location()).Day()
}

func periodOf(byDay map[string]Day, from, to string) Period {
	p := Period{From: from, To: to}
	for day, d := range byDay {
		if day < from || day > to {
			continue
		}
		if d.Active {
			p.ActiveDays++
		}
		p.Units += d.Units
		p.Words += d.Words
		p.Accuracy.Correct += d.Accuracy.Correct
		p.Accuracy.Total += d.Accuracy.Total
	}
	return p
}

func unitKey(e Event) string {
	return e.EpisodeID + "\x00" + e.Version + "\x00" + e.UnitID
}

// eventUnitKey identifies a word by its saved word ID alone, so the same word
// reviewed or mastered twice on one day counts once regardless of material.
func eventUnitKey(e Event) string {
	if e.Kind == KindWord || e.Kind == KindWordReview {
		return e.UnitID
	}
	return unitKey(e)
}

func uniqueEvents(events []Event) []Event {
	seen := map[string]int{}
	out := make([]Event, 0, len(events))
	for _, e := range events {
		key := e.Day + "\x00" + e.Kind + "\x00" + eventUnitKey(e)
		if i, ok := seen[key]; ok {
			if e.CreatedAt < out[i].CreatedAt {
				out[i] = e
			}
			continue
		}
		seen[key] = len(out)
		out = append(out, e)
	}
	return out
}
