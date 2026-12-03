package source

import (
	_ "embed"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
)

// NCEFeedURL names the built-in 新概念英语 course. It is not fetched: the
// course is a fixed catalogue, so it is listed even without a network and in
// every region.
const NCEFeedURL = "https://github.com/iChochy/NCE"

// nceRoot is where the course's audio and LRC subtitles are hosted, one folder
// per book.
const nceRoot = "https://nce.mleo.site/"

//go:embed nce.json
var nceJSON []byte

// nceBook is one book of the course as nce.json lists it: the file name of
// every lesson, which is also the name of its .mp3 and .lrc.
type nceBook struct {
	Key      string   `json:"key"`
	Name     string   `json:"name"`
	Subtitle string   `json:"subtitle"`
	Units    []string `json:"units"`
}

var nceBooks = mustLoadNCE(nceJSON)

func mustLoadNCE(data []byte) []nceBook {
	var books []nceBook
	if err := json.Unmarshal(data, &books); err != nil {
		panic("nce.json: " + err.Error())
	}
	return books
}

// NCEFeed lists the four books of 新概念英语 as one show, in study order.
// Each lesson carries its audio and its subtitles, which are LRC files with
// the English sentence and its Chinese translation on one line.
func NCEFeed() Feed {
	feed := Feed{
		Title:  "新概念英语",
		Author: "Louis G. Alexander",
		Cover:  nceRoot + "NCE1/NCE1.jpg",
	}
	for _, book := range nceBooks {
		bookCover := nceRoot + book.Key + "/" + book.Key + ".jpg"
		for _, unit := range book.Units {
			cover := bookCover
			if lesson, ok := nceLessonOf(book.Key, unit); ok && lesson.Cover != "" {
				cover = nceImageURL(book.Key, unitNumber(unit), lesson.Cover)
			}
			base := nceRoot + book.Key + "/" + url.PathEscape(unit)
			feed.Items = append(feed.Items, FeedItem{
				GUID:          "nce:" + book.Key + ":" + unit,
				Title:         nceTitle(book.Name, unit),
				Description:   book.Subtitle,
				AudioURL:      base + ".mp3",
				TranscriptURL: base + ".lrc",
				Thumb:         cover,
			})
		}
	}
	return feed
}

// nceTitle names a lesson from its file name, "001&002.Excuse Me" becoming
// "第一册 第1、2课 · Excuse Me". Book one pairs its lessons, so a file can
// hold two.
func nceTitle(book, unit string) string {
	numbers, name, ok := strings.Cut(unit, ".")
	if !ok {
		return book + " · " + unit
	}
	var lessons []string
	for _, n := range strings.Split(numbers, "&") {
		if v, err := strconv.Atoi(n); err == nil {
			lessons = append(lessons, strconv.Itoa(v))
		}
	}
	if len(lessons) == 0 {
		return book + " · " + unit
	}
	return book + " 第" + strings.Join(lessons, "、") + "课 · " + name
}

// NCEBookNames names the four books, in order.
func NCEBookNames() []string {
	names := make([]string, len(nceBooks))
	for i, book := range nceBooks {
		names[i] = book.Name
	}
	return names
}

// NCEBookOf says which book a lesson of NCEFeed belongs to, as an index into
// NCEBookNames. It reports false for anything else.
func NCEBookOf(guid string) (int, bool) {
	rest, ok := strings.CutPrefix(guid, "nce:")
	if !ok {
		return 0, false
	}
	key, _, _ := strings.Cut(rest, ":")
	for i, book := range nceBooks {
		if book.Key == key {
			return i, true
		}
	}
	return 0, false
}

// Each lesson has illustrations, drawn for the visual-nce project
// (https://github.com/xiao2shiqi/visual-nce, MIT License): a cover, and
// scenes that follow the story as the audio plays. They are fetched from a
// CDN copy of that repository, pinned to one commit so that a file moved
// there later does not break the lessons.

//go:embed nce_scenes.json
var nceScenesJSON []byte

// nceImageHost serves the illustrations; the commit is appended.
const nceImageHost = "https://cdn.jsdelivr.net/gh/xiao2shiqi/visual-nce@"

// IsNCEImage says that a picture address belongs to the course: a book's cover
// or a lesson's illustration.
func IsNCEImage(url string) bool {
	return strings.HasPrefix(url, nceImageHost) || strings.HasPrefix(url, nceRoot)
}

// nceLesson lists what is drawn for one lesson. Cover and the scenes' images
// are file names without the .webp.
type nceLesson struct {
	Cover  string `json:"cover"`
	Scenes []struct {
		At    float64 `json:"at"`
		Image string  `json:"image"`
	} `json:"scenes"`
}

// nceArt is nce_scenes.json: lessons by book key, then by number.
var nceArt = mustLoadNCEArt(nceScenesJSON)

type nceArtFile struct {
	Commit string                          `json:"commit"`
	Books  map[string]map[string]nceLesson `json:"books"`
}

func mustLoadNCEArt(data []byte) nceArtFile {
	var art nceArtFile
	if err := json.Unmarshal(data, &art); err != nil {
		panic("nce_scenes.json: " + err.Error())
	}
	return art
}

// imageURL is the address of one picture of a lesson.
func nceImageURL(book string, number int, name string) string {
	return nceImageHost + nceArt.Commit + "/public/images/" + strings.ToLower(book) + "/l" + strconv.Itoa(number) + "/" + name + ".webp"
}

// unitNumber is the number of the first lesson a unit file holds, "001&002.x"
// being 1, which is how the illustrations are numbered.
func unitNumber(unit string) int {
	numbers, _, _ := strings.Cut(unit, ".")
	first, _, _ := strings.Cut(numbers, "&")
	n, _ := strconv.Atoi(first)
	return n
}

// nceLessonOf finds the illustrations of a unit of a book.
func nceLessonOf(book, unit string) (nceLesson, bool) {
	lesson, ok := nceArt.Books[book][strconv.Itoa(unitNumber(unit))]
	return lesson, ok
}

// NCEScene is a picture shown from a time of the lesson on, in seconds.
type NCEScene struct {
	At  float64
	URL string
}

// NCEScenes lists the illustrations of a lesson of NCEFeed, given its GUID, in
// time order, the first from the start. It is nil for any other episode.
func NCEScenes(guid string) []NCEScene {
	rest, ok := strings.CutPrefix(guid, "nce:")
	if !ok {
		return nil
	}
	book, unit, ok := strings.Cut(rest, ":")
	if !ok {
		return nil
	}
	lesson, ok := nceLessonOf(book, unit)
	if !ok {
		return nil
	}
	scenes := make([]NCEScene, len(lesson.Scenes))
	for i, s := range lesson.Scenes {
		scenes[i] = NCEScene{At: s.At, URL: nceImageURL(book, unitNumber(unit), s.Image)}
	}
	return scenes
}
