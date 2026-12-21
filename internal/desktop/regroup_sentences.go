package desktop

import (
	"fmt"
	"strings"

	"earloop/internal/study"
)

// regroupCache remembers whether regrouping would change the open transcript,
// so the subtitle panel does not recompute it every frame.
type regroupCache struct {
	key       string
	available bool
}

// regroupPlan joins the cues of the episode into units again with the rules of
// its source, which can be newer than the rules it was imported with. ok is
// false when the transcript does not come from a subtitle file, and when
// nothing would change. An earlier correction does not stop it: the cues it
// kept are joined again, and the result can be undone.
func regroupPlan(ep study.Episode) (merged []study.Segment, oldToNew map[string]string, ok bool) {
	if len(ep.Segments) == 0 || ep.Pending != nil || strings.HasPrefix(ep.SubtitleSource, subtitleTranscript) {
		return nil, nil, false
	}
	var raw []study.Segment
	for _, seg := range ep.Segments {
		if len(seg.SourceCues) == 0 {
			raw = append(raw, seg)
			continue
		}
		for _, cue := range seg.SourceCues {
			raw = append(raw, study.Segment{ID: cue.ID, Start: cue.Start, End: cue.End, Text: cue.Text, Translation: cue.Translation, Speaker: cue.Speaker})
		}
	}
	group, _ := subtitleGrouping(ep.Source, ep.SubtitleSource, raw)
	merged, oldToNew = study.Regroup(ep.Segments, group)
	if slicesEqualSegments(merged, ep.Segments) {
		return nil, nil, false
	}
	return merged, oldToNew, true
}

// canRegroup reports whether the "按整句重新分句" action has anything to do.
func (a *app) canRegroup() bool {
	item := a.item()
	if item == nil {
		return false
	}
	key := fmt.Sprintf("%s|%s|%d", item.Episode.ID, item.Episode.TranscriptVersion, len(item.Episode.Segments))
	if a.regroup.key != key {
		_, _, ok := regroupPlan(item.Episode)
		a.regroup = regroupCache{key: key, available: ok}
	}
	return a.regroup.available
}

// regroupSentences rewrites the open transcript with the regrouped units. The
// new version carries the learning state over and can be undone. Units whose
// boundaries changed lose their translation, which is then written again for
// the new sentences.
func (a *app) regroupSentences() {
	item := a.item()
	if item == nil {
		return
	}
	merged, mapping, ok := regroupPlan(item.Episode)
	if !ok {
		return
	}
	before := len(item.Episode.Segments)
	translated := false
	for _, segment := range item.Episode.Segments {
		translated = translated || segment.Translation != ""
	}
	message := fmt.Sprintf("已按整句重新分句：%d 句 → %d 句，可在字幕面板撤销。", before, len(merged))
	if !a.commitTranscriptRewrite(merged, mapping, message) {
		a.notice = a.segmentation.message
		return
	}
	a.notice = message
	if translated && untranslated(item.Episode) > 0 {
		a.queueTranslation(item.Episode.ID)
	}
}
