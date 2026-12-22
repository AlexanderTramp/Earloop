package desktop

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"earloop/internal/progress"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// segmentationBasis snapshots the whole transcript a correction was requested
// against, so a result is applied only while that transcript is still open.
type segmentationBasis struct {
	episode, version string
	source           []study.Segment
}

// segmentationState is the subtitle correction dialog's state.
type segmentationState struct {
	// undo restores the transcript before the last applied correction.
	undo    *episodeSegmentationUndo
	message string
	speech  *speechResegment
}

func (a *app) cancelSegmentation() {
	a.cancelSpeechResegment()
}

func (a *app) resetSegmentation() {
	a.cancelSegmentation()
	a.cancelRetranscription()
	a.retr = retranscribeState{}
	a.segEdit = sentenceEditState{}
	a.segmentation = segmentationState{}
}

// segmentationStopped reports whether nothing is playing, recording or
// speaking, so the transcript can be rewritten safely.
func (a *app) segmentationStopped() bool {
	return !a.playWhenReady && (a.player == nil || !a.player.Playing()) && (a.shadow.stage == shadowIdle || a.shadow.stage == shadowDone) && a.shadow.rec == nil && a.shadow.play == nil && a.lookup.audio == nil
}

// subtitleFixModal is the playback page's whole-episode subtitle correction.
func (a *app) subtitleFixModal(c *ui.Context) {
	if !a.subtitleFixOpen {
		return
	}
	appDialog(c.Key("subtitle-fix"), &a.subtitleFixOpen, func() {
		ui.Column(c).Width(820).Gap(space3).Children(func() {
			ui.Text(c, "纠正整集字幕断句").FontSize(fontHeading).Bold()
			a.speechResegmentSection(c)
		})
	}).Label("纠正整集字幕断句")
	if !a.subtitleFixOpen {
		a.cancelSegmentation()
	}
}

// episodeSegmentationUndo keeps everything an applied whole-episode correction
// replaced, so undo can put the old transcript and learning state back.
type episodeSegmentationUndo struct {
	episode    study.Episode
	session    study.Session
	bookmarks  map[string]bool
	record     progress.Record
	reviews    []study.SentenceReview
	newVersion string
}

// episodeSegmentationBasis snapshots the whole transcript for one correction.
func (a *app) episodeSegmentationBasis() (*segmentationBasis, error) {
	item := a.item()
	if item == nil || len(item.Episode.Segments) == 0 {
		return nil, fmt.Errorf("当前集没有可纠正的字幕")
	}
	return &segmentationBasis{
		episode: item.Episode.ID, version: item.Episode.TranscriptVersion,
		source: slices.Clone(item.Episode.Segments),
	}, nil
}

// episodeSegmentationMatches accepts a result only while the transcript it was
// requested against is still the one open.
func (a *app) episodeSegmentationMatches(b *segmentationBasis) bool {
	item := a.item()
	if b == nil || item == nil || item.Episode.ID != b.episode || item.Episode.TranscriptVersion != b.version || len(item.Episode.Segments) != len(b.source) {
		return false
	}
	for i := range b.source {
		left, right := item.Episode.Segments[i], b.source[i]
		if left.ID != right.ID || left.Text != right.Text || left.Start != right.Start || left.End != right.End || left.Speaker != right.Speaker || len(left.SourceCues) != len(right.SourceCues) {
			return false
		}
		for j := range left.SourceCues {
			cue, original := left.SourceCues[j], right.SourceCues[j]
			cue.Translation, original.Translation = "", ""
			if cue != original {
				return false
			}
		}
	}
	return true
}

// commitTranscriptRewrite persists merged segments and their old-to-new ID
// mapping, carrying the session, bookmarks, learning record and reviews over.
// A nil mapping maps each merged ID to itself.
func (a *app) commitTranscriptRewrite(merged []study.Segment, oldToNew map[string]string, message string) bool {
	return a.commitTranscriptRewriteAs(merged, oldToNew, message, "")
}

// commitTranscriptRewriteAs is commitTranscriptRewrite with a new subtitle
// source, for a transcript that speech recognition made again.
func (a *app) commitTranscriptRewriteAs(merged []study.Segment, oldToNew map[string]string, message, subtitleSource string) bool {
	s := &a.segmentation
	item := a.item()
	if item == nil || len(merged) == 0 {
		s.message = "字幕结果为空，当前字幕保持不变。"
		return false
	}
	if !a.segmentationStopped() {
		s.message = "请先停止播放、跟读和录音，再应用字幕纠正。"
		return false
	}
	if oldToNew == nil {
		oldToNew = make(map[string]string)
		for _, segment := range merged {
			oldToNew[segment.ID] = segment.ID
		}
	}
	bookmarks, err := a.store.Bookmarks(item.Episode)
	if err != nil {
		s.message = "无法读取收藏：" + err.Error()
		return false
	}
	record, err := a.store.Record(item.Episode.ID)
	if err != nil {
		s.message = "无法读取学习记录：" + err.Error()
		return false
	}
	a.saveDraft()
	old := episodeSegmentationUndo{
		episode: item.Episode, session: item.Session, bookmarks: bookmarks, record: record,
	}
	for _, card := range a.review.cards {
		if card.EpisodeID == item.Episode.ID && card.Version == item.Episode.TranscriptVersion {
			old.reviews = append(old.reviews, card)
		}
	}

	newIndex := make(map[string]int, len(merged))
	for i, segment := range merged {
		newIndex[segment.ID] = i
	}
	newEpisode := old.episode
	newEpisode.Segments = merged
	if subtitleSource != "" {
		newEpisode.SubtitleSource = subtitleSource
	}
	ids := make([]string, len(merged))
	for i, segment := range merged {
		ids[i] = segment.ID
	}
	newEpisode.TranscriptVersion = "split-" + study.Digest([]byte(old.episode.TranscriptVersion + "|" + strings.Join(ids, ",")))[:12]

	session := remapSession(old.session, oldToNew, newIndex, merged)
	newBookmarks := remapBookmarks(old.bookmarks, oldToNew)
	newRecord := remapRecord(old.record, oldToNew)
	newReviews := remapReviews(old.reviews, item.Episode, newEpisode, oldToNew, newIndex, merged)

	if err := a.store.SaveEpisode(newEpisode); err != nil {
		s.message = "字幕纠正未保存：" + err.Error()
		return false
	}
	a.invalidateSentenceRequests(old.episode.ID)
	if err := a.store.SaveSession(newEpisode.ID, session); err != nil {
		a.reportError("字幕纠正后学习进度未保存：" + err.Error())
	}
	for id := range newBookmarks {
		if err := a.store.Bookmark(newEpisode, id, true); err != nil {
			a.reportError("字幕纠正后收藏未保存：" + err.Error())
			break
		}
	}
	if err := a.store.SaveRecord(newEpisode.ID, newRecord); err != nil {
		a.reportError("字幕纠正后学习记录未保存：" + err.Error())
	}
	if err := a.store.SaveReviews(newReviews, nil); err != nil {
		a.reportError("字幕纠正后复习记录未保存：" + err.Error())
	}

	item.Episode, item.Session = newEpisode, session
	a.bookmarks = newBookmarks
	a.learn = learning{episodeID: newEpisode.ID, record: newRecord}
	keptCards := dropReviewVersion(slices.Clone(a.review.cards), old.episode.ID, old.episode.TranscriptVersion)
	a.review.cards = mergeReviewCards(old.reviews, append(keptCards, newReviews...))
	old.newVersion = newEpisode.TranscriptVersion
	s.undo = &old
	a.loadDraft()
	a.grade, a.revealed = nil, false
	if a.player != nil {
		a.player.Pause()
		start := session.Position
		a.pendingSeek = &start
		a.seekSettles = time.Now().Add(180 * time.Millisecond)
	}
	s.message = message
	return true
}

// undoSegmentation puts back the transcript and learning state the last
// applied correction replaced.
func (a *app) undoSegmentation() {
	s := &a.segmentation
	old := s.undo
	if old == nil {
		return
	}
	item := a.item()
	if item == nil || item.Episode.ID != old.episode.ID || item.Episode.TranscriptVersion != old.newVersion {
		s.message = "当前字幕已变化，无法撤销此次纠正。"
		return
	}
	if !a.segmentationStopped() {
		s.message = "请先停止播放、跟读和录音，再撤销字幕纠正。"
		return
	}
	a.saveDraft()
	if err := a.store.SaveEpisode(old.episode); err != nil {
		s.message = "撤销未保存：" + err.Error()
		return
	}
	if err := a.store.SaveSession(old.episode.ID, old.session); err != nil {
		a.reportError("撤销后学习进度未保存：" + err.Error())
	}
	for id, on := range old.bookmarks {
		if err := a.store.Bookmark(old.episode, id, on); err != nil {
			a.reportError("撤销后收藏未保存：" + err.Error())
			break
		}
	}
	if err := a.store.SaveRecord(old.episode.ID, old.record); err != nil {
		a.reportError("撤销后学习记录未保存：" + err.Error())
	}
	if err := a.store.SaveReviews(old.reviews, nil); err != nil {
		a.reportError("撤销后复习记录未保存：" + err.Error())
	}

	newCards := item.Episode.TranscriptVersion
	item.Episode, item.Session = old.episode, old.session
	a.bookmarks = old.bookmarks
	a.learn = learning{episodeID: old.episode.ID, record: old.record}
	keptCards := dropReviewVersion(slices.Clone(a.review.cards), old.episode.ID, newCards)
	a.review.cards = mergeReviewCards(old.reviews, append(keptCards, old.reviews...))
	s.undo = nil
	a.loadDraft()
	a.grade, a.revealed = nil, false
	if a.player != nil {
		a.player.Pause()
		start := old.session.Position
		a.pendingSeek = &start
		a.seekSettles = time.Now().Add(180 * time.Millisecond)
	}
	s.message = "已撤销字幕纠正，恢复原始字幕与学习记录。"
}

func remapSession(session study.Session, oldToNew map[string]string, newIndex map[string]int, merged []study.Segment) study.Session {
	remapped := session
	if id, ok := oldToNew[session.SegmentID]; ok {
		remapped.SegmentID = id
		if i, ok := newIndex[id]; ok {
			segment := merged[i]
			if remapped.Position < segment.Start || remapped.Position > segment.End {
				remapped.Position = segment.Start
			}
		}
	} else {
		remapped.SegmentID = ""
		remapped.Position = 0
	}
	remapped.Drafts = remapDrafts(session.Drafts, oldToNew)
	remapped.FillAttempts = remapAttempts(session.FillAttempts, oldToNew)
	remapped.WordAttempts = remapAttempts(session.WordAttempts, oldToNew)
	return remapped
}

func remapDrafts(drafts map[string]string, oldToNew map[string]string) map[string]string {
	if drafts == nil {
		return nil
	}
	remapped := make(map[string]string, len(drafts))
	for id, draft := range drafts {
		target, ok := oldToNew[id]
		if !ok {
			continue
		}
		if current, exists := remapped[target]; exists && current != "" {
			continue
		}
		remapped[target] = draft
	}
	return remapped
}

func remapAttempts(attempts map[string]*study.FillAttempt, oldToNew map[string]string) map[string]*study.FillAttempt {
	if attempts == nil {
		return nil
	}
	remapped := make(map[string]*study.FillAttempt, len(attempts))
	for id, attempt := range attempts {
		if target, ok := oldToNew[id]; ok {
			if _, exists := remapped[target]; !exists {
				remapped[target] = attempt
			}
		}
	}
	return remapped
}

func remapBookmarks(bookmarks map[string]bool, oldToNew map[string]string) map[string]bool {
	remapped := make(map[string]bool, len(bookmarks))
	for id, on := range bookmarks {
		if !on {
			continue
		}
		if target, ok := oldToNew[id]; ok {
			remapped[target] = true
		}
	}
	return remapped
}

func remapRecord(record progress.Record, oldToNew map[string]string) progress.Record {
	remapped := record
	remapped.Shadowed = remapDone(record.Shadowed, oldToNew)
	remapped.Dictated = remapDone(record.Dictated, oldToNew)
	return remapped
}

func remapDone(done map[string]bool, oldToNew map[string]string) map[string]bool {
	if done == nil {
		return nil
	}
	remapped := make(map[string]bool, len(done))
	for id, ok := range done {
		if !ok {
			continue
		}
		if target, exists := oldToNew[id]; exists {
			remapped[target] = true
		}
	}
	return remapped
}

func remapReviews(reviews []study.SentenceReview, oldEpisode, newEpisode study.Episode, oldToNew map[string]string, newIndex map[string]int, merged []study.Segment) []study.SentenceReview {
	remapped := make([]study.SentenceReview, 0, len(reviews))
	for _, card := range reviews {
		target, ok := oldToNew[card.SegmentID]
		if !ok {
			continue
		}
		card.EpisodeID, card.Version, card.SegmentID = newEpisode.ID, newEpisode.TranscriptVersion, target
		card.SourceIDs = nil
		if i, ok := newIndex[target]; ok {
			card.Prompt = merged[i]
		}
		remapped = append(remapped, card)
	}
	return remapped
}

func mergeReviewCards(old, mapped []study.SentenceReview) []study.SentenceReview {
	kept := make([]study.SentenceReview, 0, len(mapped))
	for _, card := range mapped {
		index := slices.IndexFunc(kept, func(existing study.SentenceReview) bool { return existing.ReviewKey == card.ReviewKey })
		if index < 0 {
			kept = append(kept, card)
		}
	}
	return kept
}

func dropReviewVersion(cards []study.SentenceReview, episodeID, version string) []study.SentenceReview {
	kept := cards[:0]
	for _, card := range cards {
		if card.EpisodeID == episodeID && card.Version == version {
			continue
		}
		kept = append(kept, card)
	}
	return kept
}

func slicesEqualSegments(left, right []study.Segment) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i].ID != right[i].ID || left[i].Text != right[i].Text || left[i].Start != right[i].Start || left[i].End != right[i].End {
			return false
		}
	}
	return true
}
