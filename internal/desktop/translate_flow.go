package desktop

import (
	"context"
	"errors"
	"fmt"

	"earloop/internal/assistant"
	"earloop/internal/providers"
	"earloop/internal/study"
	"earloop/internal/transcribe"
	"earloop/internal/translate"
)

// translateBatch is how many sentences go to the translator at once.
const translateBatch = 20

// translation is the state of the background translation of episodes.
type translation struct {
	queue    []string
	running  bool
	episode  string
	done     int
	total    int
	cancel   context.CancelFunc
	provider string
	// again says the episode grew while it was being translated, so it needs
	// another pass once this one ends.
	again bool
}

// needsTranslation reports whether a sentence still lacks its Chinese. A
// sentence that is already Chinese has nothing to translate.
func needsTranslation(s study.Segment) bool {
	return s.Translation == "" && s.Text != "" && !transcribe.HasHan(s.Text)
}

// untranslated counts the sentences of an episode that have no Chinese yet.
func untranslated(ep study.Episode) int {
	n := 0
	for _, s := range ep.Segments {
		if needsTranslation(s) {
			n++
		}
	}
	return n
}

// translatorFor picks the model the user chose for translation and falls back
// to the free web service when none is set up. label names it for messages.
func (a *app) translatorFor() (tr translate.Translator, label string) {
	if a.fakeTranslator != nil {
		return a.fakeTranslator, "测试翻译"
	}
	provider, model, err := a.prov.settings.Resolve(providers.TaskTranslate)
	if err != nil {
		return translate.Google{}, "免费翻译服务"
	}
	llm := translate.LLM{
		Client: assistant.Client{Config: assistant.Config{BaseURL: provider.BaseURL, Model: model}, Key: a.providerKey(provider.ID)},
		OnUsage: func(u assistant.Usage) {
			a.post(func() { a.recordUsage(provider, model, providers.TaskTranslate, u.Prompt, u.Completion) })
		},
	}
	return llm, provider.Name + " · " + model
}

// queueTranslation adds an episode to the translation queue unless it is
// there already or has no sentences left to translate.
func (a *app) queueTranslation(episodeID string) {
	for _, queued := range a.tr.queue {
		if queued == episodeID {
			return
		}
	}
	if a.tr.running && a.tr.episode == episodeID {
		a.tr.again = true
		return
	}
	a.tr.queue = append(a.tr.queue, episodeID)
	a.translateNext()
}

// translateNext starts the next queued episode when none is running.
func (a *app) translateNext() {
	for !a.tr.running && len(a.tr.queue) > 0 && !a.closed {
		id := a.tr.queue[0]
		a.tr.queue = a.tr.queue[1:]
		a.translateEpisode(id)
	}
}

// translateEpisode translates the sentences of one episode in the background
// and stores each batch as it arrives, so a closed app keeps what was done.
func (a *app) translateEpisode(id string) {
	item, _ := a.itemByID(id)
	ep := item.Episode
	var lines, ids []string
	for _, s := range ep.Segments {
		if needsTranslation(s) {
			lines, ids = append(lines, s.Text), append(ids, s.ID)
		}
	}
	if len(lines) == 0 {
		return
	}
	translator, label := a.translatorFor()
	ctx, cancel := context.WithCancel(context.Background())
	a.tr = translation{queue: a.tr.queue, running: true, episode: id, total: len(lines), cancel: cancel, provider: label}
	version := ep.TranscriptVersion
	var err error
	a.background(func() {
		defer cancel()
		err = translate.Run(ctx, translator, lines, translateBatch, func(start int, out []string) {
			a.post(func() {
				a.applyTranslations(id, version, ids[start:start+len(out)], out)
				a.tr.done += len(out)
			})
		})
	}, func() {
		again := a.tr.again && err == nil
		a.tr.running, a.tr.cancel, a.tr.again = false, nil, false
		if err != nil && !errors.Is(err, context.Canceled) {
			a.reportError(fmt.Sprintf("中文翻译中断（%s）：%s", label, err.Error()))
		}
		if again {
			a.queueTranslation(id)
		}
		a.translateNext()
	})
}

// applyTranslations stores translated sentences into the episode they were
// asked for. A sentence that already has Chinese, such as one from a bilingual
// subtitle file, is left as it is.
func (a *app) applyTranslations(episodeID, version string, ids, texts []string) {
	for i := range a.items {
		ep := &a.items[i].Episode
		if ep.ID != episodeID || ep.TranscriptVersion != version {
			continue
		}
		byID := make(map[string]string, len(ids))
		for j, id := range ids {
			byID[id] = texts[j]
		}
		for j := range ep.Segments {
			if text, ok := byID[ep.Segments[j].ID]; ok && ep.Segments[j].Translation == "" {
				ep.Segments[j].Translation = text
			}
		}
		if i == a.current && a.practiceActive() {
			a.refreshFocusTranslations(byID)
		}
		if err := a.store.SaveEpisode(*ep); err != nil {
			a.reportError("译文未保存：" + err.Error())
		}
		return
	}
}

// cancelTranslation stops the running translation and empties the queue.
func (a *app) cancelTranslation() {
	a.tr.queue = nil
	if a.tr.cancel != nil {
		a.tr.cancel()
	}
}

// translating reports whether episodeID is being translated or waits for it.
func (a *app) translating(episodeID string) bool {
	if a.tr.running && a.tr.episode == episodeID {
		return true
	}
	for _, id := range a.tr.queue {
		if id == episodeID {
			return true
		}
	}
	return false
}
