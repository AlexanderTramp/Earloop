// Package translate turns English subtitle lines into Chinese, a batch at a
// time, with a configured language model.
package translate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"earloop/internal/assistant"
)

// Translator turns English lines into Chinese, one result per line in the
// same order.
type Translator interface {
	Translate(ctx context.Context, lines []string) ([]string, error)
}

// Item is one target line with the read-only neighboring subtitle lines that
// help the model understand it. Before and After are empty when context is
// not supplied.
type Item struct {
	Text          string
	Before, After []string
}

// ItemTranslator is implemented by a translator that can use per-line context
// and episode terms. Translators without it only receive the target lines.
type ItemTranslator interface {
	TranslateItems(ctx context.Context, items []Item, terms []string) ([]string, error)
}

// RunStats counts the service requests of one run, including the smaller
// requests made when a batch was split.
type RunStats struct {
	Calls   int
	Retries int
}

// errCount means a service answered with another number of lines than it was
// given. Smaller batches usually get through.
var errCount = errors.New("译文数量与原句不一致")

// errEmpty means a service returned an empty translation for a line. The
// batch is rejected rather than written or retried in pieces.
var errEmpty = errors.New("模型返回了空译文")

// errFormat means a service did not return a flat JSON string array. The
// error deliberately carries no part of the model's reply.
var errFormat = errors.New("模型没有按要求返回 JSON 字符串数组")

// Run translates lines in batches of at most size, calling done with the
// index of the first line and the translations of each finished batch. A
// batch whose answer does not match its size is split in two and retried.
func Run(ctx context.Context, t Translator, lines []string, size int, done func(start int, out []string)) error {
	items := make([]Item, len(lines))
	for i, line := range lines {
		items[i] = Item{Text: line}
	}
	_, err := RunItems(ctx, t, items, nil, size, done)
	return err
}

// RunItems is Run with per-line context and episode terms. A translator that
// implements ItemTranslator receives the items and terms; any other receives
// only the target texts. A batch whose answer does not match its size is split
// in two and retried, and every request is counted in RunStats.
func RunItems(ctx context.Context, t Translator, items []Item, terms []string, size int, done func(start int, out []string)) (RunStats, error) {
	if size < 1 {
		size = 1
	}
	var stats RunStats
	var translate func(start, end int, retry bool) error
	translate = func(start, end int, retry bool) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		stats.Calls++
		if retry {
			stats.Retries++
		}
		var out []string
		var err error
		if it, ok := t.(ItemTranslator); ok {
			out, err = it.TranslateItems(ctx, items[start:end], terms)
		} else {
			lines := make([]string, end-start)
			for i := range lines {
				lines[i] = items[start+i].Text
			}
			out, err = t.Translate(ctx, lines)
		}
		if err == nil && len(out) != end-start {
			err = errCount
		}
		if err == nil {
			for _, line := range out {
				if strings.TrimSpace(line) == "" {
					err = errEmpty
					break
				}
			}
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if errors.Is(err, errCount) && end-start > 1 {
			mid := start + (end-start)/2
			if err := translate(start, mid, true); err != nil {
				return err
			}
			return translate(mid, end, true)
		}
		if err != nil {
			return err
		}
		done(start, out)
		return nil
	}
	for start := 0; start < len(items); start += size {
		if err := ctx.Err(); err != nil {
			return stats, err
		}
		if err := translate(start, min(start+size, len(items)), false); err != nil {
			return stats, err
		}
	}
	return stats, nil
}

// LLM translates with an OpenAI-compatible chat model.
type LLM struct {
	Client assistant.Client
	// Context asks the model to use the neighboring lines supplied with each
	// item. It is only set for the experimental online contextual translation.
	Context bool
	// OnUsage, when set, hears the tokens each request used, including a
	// request whose reply was rejected or interrupted.
	OnUsage func(assistant.Usage)
}

// Translate implements Translator.
func (l LLM) Translate(ctx context.Context, lines []string) ([]string, error) {
	items := make([]Item, len(lines))
	for i, line := range lines {
		items[i] = Item{Text: line}
	}
	return l.translate(ctx, items, nil, l.Context)
}

// TranslateItems implements ItemTranslator.
func (l LLM) TranslateItems(ctx context.Context, items []Item, terms []string) ([]string, error) {
	withContext := l.Context || len(terms) > 0
	for _, item := range items {
		if len(item.Before)+len(item.After) > 0 {
			withContext = true
			break
		}
	}
	return l.translate(ctx, items, terms, withContext)
}

func (l LLM) translate(ctx context.Context, items []Item, terms []string, withContext bool) ([]string, error) {
	if len(items) == 0 {
		return nil, fmt.Errorf("没有需要翻译的句子")
	}
	lines := make([]string, len(items))
	for i, item := range items {
		lines[i] = item.Text
	}
	request := assistant.Request{Kind: "translate_batch", Lines: lines}
	if withContext {
		request.Context = make([]assistant.LineContext, len(items))
		for i, item := range items {
			request.Context[i] = assistant.LineContext{Before: item.Before, After: item.After}
		}
		request.Terms = terms
	}
	result, err := l.Client.Generate(ctx, request, nil)
	if l.OnUsage != nil && (err == nil || result.Usage.Prompt+result.Usage.Completion > 0) {
		l.OnUsage(result.Usage)
	}
	if err != nil {
		return nil, err
	}
	out, err := parseLines(result.Text)
	if err != nil {
		return nil, err
	}
	if len(out) != len(items) {
		return nil, errCount
	}
	for i := range out {
		out[i] = strings.TrimSpace(out[i])
		if out[i] == "" {
			return nil, errEmpty
		}
	}
	return out, nil
}

// parseLines reads a whole JSON array of strings, optionally wrapped in one
// complete markdown json code fence. Any prose, null, nested value, empty
// string, non-string, or encoded JSON array is rejected.
func parseLines(text string) ([]string, error) {
	body := strings.TrimSpace(text)
	if strings.HasPrefix(body, "```") {
		var ok bool
		body, ok = unfence(body)
		if !ok {
			return nil, errFormat
		}
		body = strings.TrimSpace(body)
	}
	if len(body) < 2 || body[0] != '[' || body[len(body)-1] != ']' {
		return nil, errFormat
	}
	var raw []any
	if err := json.Unmarshal([]byte(body), &raw); err != nil {
		return nil, errFormat
	}
	out := make([]string, len(raw))
	for i, value := range raw {
		line, ok := value.(string)
		if !ok {
			return nil, errFormat
		}
		if strings.TrimSpace(line) == "" {
			return nil, errEmpty
		}
		if isEncodedJSONArray(line) {
			return nil, errFormat
		}
		out[i] = line
	}
	return out, nil
}

// unfence returns the contents of one complete markdown json code fence and
// nothing else.
func unfence(text string) (string, bool) {
	lines := strings.Split(text, "\n")
	if len(lines) < 3 {
		return "", false
	}
	open := strings.TrimSpace(lines[0])
	if !strings.HasPrefix(open, "```") {
		return "", false
	}
	if !strings.EqualFold(strings.TrimSpace(strings.TrimPrefix(open, "```")), "json") {
		return "", false
	}
	if strings.TrimSpace(lines[len(lines)-1]) != "```" {
		return "", false
	}
	return strings.Join(lines[1:len(lines)-1], "\n"), true
}

func isEncodedJSONArray(line string) bool {
	line = strings.TrimSpace(line)
	if len(line) < 2 || line[0] != '[' || line[len(line)-1] != ']' {
		return false
	}
	var nested []json.RawMessage
	return json.Unmarshal([]byte(line), &nested) == nil
}
