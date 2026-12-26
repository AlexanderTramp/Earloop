package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"earloop/internal/netx"
)

// maxReply bounds what is read from a service answering a probe.
const maxReply = 4 << 20

var defaultClient = func() *http.Client {
	c := netx.NewClient()
	c.Timeout = 30 * time.Second
	return c
}()

func httpClient(h *http.Client) *http.Client {
	if h != nil {
		return h
	}
	return defaultClient
}

// endpoint joins a path onto a base address without doubling slashes.
func endpoint(base, path string) (string, error) {
	u, err := url.Parse(strings.TrimRight(strings.TrimSpace(base), "/"))
	if err != nil || u.Host == "" {
		return "", fmt.Errorf("服务地址无效")
	}
	u.Path = strings.TrimSuffix(u.Path, "/chat/completions") + path
	return u.String(), nil
}

func authorize(req *http.Request, key string) {
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
}

// httpFailure turns a rejected status into advice that names the likely fix.
func httpFailure(status int, body []byte, key string) error {
	detail := errorMessage(body, key)
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		return fmt.Errorf("密钥被拒绝（HTTP %d），请检查 API Key%s", status, suffix(detail))
	case http.StatusNotFound:
		return fmt.Errorf("地址或模型不存在（HTTP 404），请检查服务地址%s", suffix(detail))
	case http.StatusTooManyRequests:
		return fmt.Errorf("请求过于频繁或额度用完（HTTP 429）%s", suffix(detail))
	}
	return fmt.Errorf("服务返回 HTTP %d%s", status, suffix(detail))
}

func suffix(detail string) string {
	if detail == "" {
		return ""
	}
	return "：" + detail
}

// errorMessage extracts {"error":{"message":…}} or {"error":"…"} from a body.
func errorMessage(body []byte, key string) string {
	var v struct {
		Error json.RawMessage `json:"error"`
	}
	if json.Unmarshal(body, &v) != nil || len(v.Error) == 0 {
		return ""
	}
	var nested struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(v.Error, &nested) != nil || nested.Message == "" {
		_ = json.Unmarshal(v.Error, &nested.Message)
	}
	if key != "" {
		nested.Message = strings.ReplaceAll(nested.Message, key, "[redacted]")
	}
	return truncate(nested.Message)
}

func truncate(s string) string {
	if r := []rune(s); len(r) > 120 {
		return string(r[:120]) + "…"
	}
	return s
}

// FetchModels asks the service which models it offers (GET /models) and
// returns their ids sorted.
func FetchModels(ctx context.Context, h *http.Client, baseURL, key string) ([]string, error) {
	target, err := endpoint(baseURL, "/models")
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	authorize(req, key)
	resp, err := httpClient(h).Do(req)
	if err != nil {
		return nil, fmt.Errorf("无法连接服务：%w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxReply))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, httpFailure(resp.StatusCode, body, key)
	}
	var list struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err = json.Unmarshal(body, &list); err != nil {
		return nil, fmt.Errorf("模型列表格式无法识别，这个服务可能不提供 /models，请手动输入模型名")
	}
	seen := map[string]bool{}
	var models []string
	for _, m := range list.Data {
		// Gemini prefixes ids with "models/".
		id := strings.TrimPrefix(m.ID, "models/")
		if id != "" && !seen[id] {
			seen[id] = true
			models = append(models, id)
		}
	}
	if len(models) == 0 {
		return nil, fmt.Errorf("服务没有返回任何模型")
	}
	return SortModels(models), nil
}

// Check sends one tiny request to model and reports how long it took, to
// prove address, key and model work together.
func Check(ctx context.Context, h *http.Client, baseURL, key, model string) (time.Duration, error) {
	target, err := endpoint(baseURL, "/chat/completions")
	if err != nil {
		return 0, err
	}
	body, _ := json.Marshal(map[string]any{"model": model, "max_tokens": 1, "messages": []map[string]string{{"role": "user", "content": "hi"}}})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	authorize(req, key)
	start := time.Now()
	resp, err := httpClient(h).Do(req)
	if err != nil {
		return 0, fmt.Errorf("无法连接服务：%w", err)
	}
	defer resp.Body.Close()
	reply, _ := io.ReadAll(io.LimitReader(resp.Body, maxReply))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return 0, httpFailure(resp.StatusCode, reply, key)
	}
	return time.Since(start), nil
}
