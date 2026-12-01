package progress

// Rank is a total of stars written the way QQ writes its levels: 4 stars make
// a moon, 4 moons a sun and 4 suns a golden loop, the learner's last prize.
type Rank struct {
	Loops, Suns, Moons, Stars int
}

const (
	starsPerMoon = 4
	starsPerSun  = 4 * starsPerMoon
	starsPerLoop = 4 * starsPerSun
	// LoopLevel is the level at which the Golden Loop is won.
	LoopLevel = starsPerLoop
)

// RankOf breaks a total of stars into loops, suns, moons and stars.
func RankOf(total int) Rank {
	total = max(total, 0)
	r := Rank{Loops: total / starsPerLoop}
	total %= starsPerLoop
	r.Suns = total / starsPerSun
	total %= starsPerSun
	r.Moons, r.Stars = total/starsPerMoon, total%starsPerMoon
	return r
}

// Level is the level of a total of stars: one level per star.
func Level(total int) int { return max(total, 0) }
