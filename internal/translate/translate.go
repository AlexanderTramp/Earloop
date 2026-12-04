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

// errCount means a service answered with another number of lines than it was
// given. Smaller batches usually get through.
var errCount = errors.New("译文数量与原句不一致")

// Run translates lines in batches of at most size, calling done with the
// index of the first line and the translations of each finished batch. A
// batch whose answer does not match its size is split in two and retried.
func Run(ctx context.Context, t Translator, lines []string, size int, done func(start int, out []string)) error {
	if size < 1 {
		size = 1
	}
	var translate func(start, end int) error
	translate = func(start, end int) error {
		out, err := t.Translate(ctx, lines[start:end])
		if errors.Is(err, errCount) && end-start > 1 {
			mid := start + (end-start)/2
			if err := translate(start, mid); err != nil {
				return err
			}
			return translate(mid, end)
		}
		if err != nil {
			return err
		}
		done(start, out)
		return nil
	}
	for start := 0; start < len(lines); start += size {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := translate(start, min(start+size, len(lines))); err != nil {
			return err
		}
	}
	return nil
}

// LLM translates with an OpenAI-compatible chat model.
type LLM struct {
	Client assistant.Client
	// OnUsage, when set, hears the tokens each batch used.
	OnUsage func(assistant.Usage)
}

// Translate implements Translator.
func (l LLM) Translate(ctx context.Context, lines []string) ([]string, error) {
	result, err := l.Client.Generate(ctx, assistant.Request{Kind: "translate_batch", Lines: lines}, nil)
	if err != nil {
		return nil, err
	}
	if l.OnUsage != nil {
		l.OnUsage(result.Usage)
	}
	out, err := parseLines(result.Text)
	if err != nil {
		return nil, err
	}
	if len(out) != len(lines) {
		return nil, errCount
	}
	return out, nil
}

// parseLines reads a JSON array of strings, which models sometimes wrap in a
// code fence.
func parseLines(text string) ([]string, error) {
	text = strings.TrimSpace(text)
	if start, end := strings.Index(text, "["), strings.LastIndex(text, "]"); start >= 0 && end > start {
		text = text[start : end+1]
	}
	var out []string
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		return nil, fmt.Errorf("模型没有按要求返回 JSON 数组：%w", err)
	}
	return out, nil
}
