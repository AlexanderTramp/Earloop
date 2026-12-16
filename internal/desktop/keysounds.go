package desktop

import (
	"embed"
	"path"
	"sync"
	"sync/atomic"

	"github.com/egoist/mygo/audio"
	_ "github.com/egoist/mygo/audio/mp3"
)

// keySounds holds the recorded key presses, taken from the kbsim profiles
// that Battuta (https://github.com/wormforce/battuta) bundles; see
// THIRD_PARTY_NOTICES.md. Each switch has five presses for the rows of a
// keyboard (GENERIC_R0…R4) and, if recorded, one for the space bar.
//
//go:embed keysounds
var keySounds embed.FS

// keySwitch is one keyboard switch the typing sound imitates.
type keySwitch struct {
	id, name, family string
}

const (
	keySwitchOff     = "off"
	keySwitchDefault = "mxbrown"
)

// keySwitches are the choices in the settings, grouped by family.
var keySwitches = []keySwitch{
	{"holypanda", "Holy Panda", "段落"},
	{"mxbrown", "Cherry MX Brown", "段落"},
	{"mxblue", "Cherry MX Blue", "点击"},
	{"boxnavy", "Kailh BOX Navy", "点击"},
	{"bluealps", "SKCM Blue Alps", "点击"},
	{"cream", "NovelKeys Cream", "线性"},
	{"alpaca", "Alpaca", "线性"},
	{"blackink", "Gateron Black Ink", "线性"},
	{"redink", "Gateron Red Ink", "线性"},
	{"mxblack", "Cherry MX Black", "线性"},
	{"turquoise", "Turquoise Tealios", "线性"},
	{"topre", "Topre", "静电容"},
	{"buckling", "IBM Buckling Spring", "屈曲弹簧"},
}

// keySwitchChoice is the switch the learner picked: the default one while the
// preference is empty, keySwitchOff for none.
func (a *app) keySwitchChoice() string {
	if a.prefs.KeySwitch == "" {
		return keySwitchDefault
	}
	return a.prefs.KeySwitch
}

// keySwitchName is the name of a switch in the settings.
func keySwitchName(id string) string {
	for _, sw := range keySwitches {
		if sw.id == id {
			return sw.name
		}
	}
	return "关闭"
}

// typingClick is the sound of a key in the chosen switch, if there is one.
func (a *app) typingClick(space bool) {
	if id := a.keySwitchChoice(); id != keySwitchOff {
		playKeySound(id, space)
	}
}

// keyRow cycles the presses of a switch in turn, as the rows of a keyboard
// sound a little different from one another.
var keyRow atomic.Uint32

// playKeySound plays the press of a switch; tests replace it.
var playKeySound = func(id string, space bool) {
	set := loadKeySwitch(id)
	if set == nil {
		return
	}
	if space && set.space != nil {
		set.space.Play()
		return
	}
	set.rows[int(keyRow.Add(1))%len(set.rows)].Play()
}

// keySet is the decoded presses of one switch.
type keySet struct {
	rows  []*audio.Sound
	space *audio.Sound
}

var keySets sync.Map // id -> *keySet, loaded on first use

// loadKeySwitch decodes the recordings of a switch once. It returns nil if
// the recordings cannot be read.
func loadKeySwitch(id string) *keySet {
	if v, ok := keySets.Load(id); ok {
		return v.(*keySet)
	}
	decode := func(name string) *audio.Sound {
		data, err := keySounds.ReadFile(path.Join("keysounds", id, name+".mp3"))
		if err != nil {
			return nil
		}
		s, err := audio.DecodeSound(data)
		if err != nil {
			return nil
		}
		return s
	}
	set := &keySet{space: decode("SPACE")}
	for _, row := range []string{"GENERIC_R0", "GENERIC_R1", "GENERIC_R2", "GENERIC_R3", "GENERIC_R4"} {
		if s := decode(row); s != nil {
			set.rows = append(set.rows, s)
		}
	}
	if len(set.rows) == 0 {
		return nil
	}
	keySets.Store(id, set)
	return set
}
