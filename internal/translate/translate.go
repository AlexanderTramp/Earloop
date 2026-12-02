// Package translate turns English subtitle lines into Chinese, a batch at a
// time, with either a language model the user configured or a free web
// service that needs no key.
package translate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"earloop/internal/assistant"
	"earloop/internal/netx"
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

// Google translates with the free endpoint the Chrome dictionary extension
// uses. It needs no key but is not a supported API: it may refuse a client
// that asks too much, so a model of the user's own is the better choice.
type Google struct {
	HTTP *http.Client
	// Endpoint defaults to the public service; tests point it elsewhere.
	Endpoint string
}

const googleEndpoint = "https://clients5.google.com/translate_a/t"

// Share the transport so separate batches can reuse an existing TLS connection.
var googleHTTP = func() *http.Client {
	client := netx.NewClient()
	client.Timeout = 30 * time.Second
	return client
}()

// Translate implements Translator.
func (g Google) Translate(ctx context.Context, lines []string) ([]string, error) {
	endpoint := g.Endpoint
	if endpoint == "" {
		endpoint = googleEndpoint
	}
	client := g.HTTP
	if client == nil {
		client = googleHTTP
	}
	form := url.Values{"client": {"dict-chrome-ex"}, "sl": {"en"}, "tl": {"zh-CN"}, "q": lines}
	// The service answers a GET; it refuses a POST of the same form.
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"?"+form.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Safari/537.36")
	resp, err := client.Do(req)
	// A transient handshake timeout can clear on a fresh connection. Retry
	// this read-only batch once, while still respecting caller cancellation.
	if requestTimedOut(err) && ctx.Err() == nil {
		resp, err = client.Do(req.Clone(ctx))
	}
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		// http.Client's URL error includes the subtitles in the query string.
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err
		}
		if requestTimedOut(err) {
			return nil, fmt.Errorf("连接免费翻译服务超时（%w）。请检查网络后点击「翻译成中文」继续，或在「设置 → AI 服务」配置翻译模型", err)
		}
		return nil, fmt.Errorf("无法连接免费翻译服务：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("免费翻译服务返回 HTTP %d，请稍后重试，或在「设置 → AI 服务」添加自己的模型", resp.StatusCode)
	}
	var raw json.RawMessage
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, fmt.Errorf("免费翻译服务返回了无法识别的内容：%w", err)
	}
	return parseGoogle(raw, len(lines))
}

func requestTimedOut(err error) bool {
	var networkErr net.Error
	return errors.As(err, &networkErr) && networkErr.Timeout()
}

// parseGoogle reads the answer, a list of strings, or of [text, language]
// pairs when the service detects the language itself.
func parseGoogle(raw json.RawMessage, want int) ([]string, error) {
	var plain []string
	if json.Unmarshal(raw, &plain) != nil {
		plain = nil
		var pairs [][]string
		if err := json.Unmarshal(raw, &pairs); err != nil {
			return nil, errors.New("免费翻译服务返回了无法识别的内容")
		}
		for _, p := range pairs {
			if len(p) == 0 {
				return nil, errCount
			}
			plain = append(plain, p[0])
		}
	}
	if len(plain) != want {
		return nil, errCount
	}
	return plain, nil
}
