package translate

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"earloop/internal/assistant"
	"earloop/internal/subprocess"
)

// Bundled holds the installed model and its platform-specific inference engine.
type Bundled struct {
	model  string
	server string
}

func FindBundled(resources string) (Bundled, bool) {
	dir, err := filepath.Abs(filepath.Join(resources, "offline-translation"))
	if err != nil {
		return Bundled{}, false
	}
	b := Bundled{
		model:  filepath.Join(dir, "model.gguf"),
		server: filepath.Join(dir, "runtime", "llama-server"),
	}
	if runtime.GOOS == "windows" {
		b.server += ".exe"
	}
	for _, path := range []string{b.model, b.server} {
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() {
			return Bundled{}, false
		}
	}
	return b, true
}

// Start loads the model once for an episode. Canceling ctx stops the engine.
func (b Bundled) Start(ctx context.Context) (Translator, func(), error) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, nil, err
	}
	port := fmt.Sprint(listener.Addr().(*net.TCPAddr).Port)
	listener.Close()

	var secret [32]byte
	rand.Read(secret[:])
	key := hex.EncodeToString(secret[:])
	ctx, cancel := context.WithCancel(ctx)
	cmd := subprocess.CommandContext(ctx, b.server, "--model", b.model, "--alias", "earloop-offline",
		"--host", "127.0.0.1", "--port", port, "--api-key", key, "--ctx-size", "4096", "--parallel", "1", "--no-webui")
	cmd.Dir = filepath.Dir(b.server)
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, nil, fmt.Errorf("无法启动离线翻译引擎：%w", err)
	}
	done := make(chan struct{})
	var processErr error
	go func() {
		processErr = cmd.Wait()
		close(done)
	}()
	stop := func() {
		cancel()
		<-done
	}
	base := "http://127.0.0.1:" + port
	transport := &http.Transport{}
	client := &http.Client{Transport: transport}
	health := &http.Client{Transport: transport, Timeout: time.Second}
	ready, timeout := context.WithTimeout(ctx, 2*time.Minute)
	defer timeout()
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			stop()
			transport.CloseIdleConnections()
			return nil, nil, fmt.Errorf("离线翻译引擎启动失败：%v", processErr)
		case <-ready.Done():
			stop()
			transport.CloseIdleConnections()
			return nil, nil, fmt.Errorf("无法载入离线翻译模型：%w", ready.Err())
		case <-ticker.C:
			req, _ := http.NewRequestWithContext(ready, http.MethodGet, base+"/health", nil)
			resp, err := health.Do(req)
			if err != nil {
				continue
			}
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return bundledTranslator{client: assistant.Client{
					Config: assistant.Config{BaseURL: base + "/v1", Model: "earloop-offline"},
					Key:    key, HTTP: client,
				}}, func() {
					stop()
					transport.CloseIdleConnections()
				}, nil
			}
		}
	}
}

// Hy-MT is prompted with one subtitle at a time and returns plain text.
// Earloop keeps the subtitle order without asking the model to generate JSON.
type bundledTranslator struct {
	client assistant.Client
}

func (b bundledTranslator) Translate(ctx context.Context, lines []string) ([]string, error) {
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		result, err := b.client.Generate(ctx, assistant.Request{Kind: "translate_subtitle", Lines: []string{line}}, nil)
		if err != nil {
			return nil, err
		}
		out = append(out, strings.TrimSpace(result.Text))
	}
	return out, nil
}
