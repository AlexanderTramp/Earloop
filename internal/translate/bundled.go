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

// Bundled is the offline engine: the inference runtime that ships with the app
// and the model, which is downloaded on first use because of its size.
type Bundled struct {
	model  string
	server string
}

// bundledServer returns the inference runtime inside the app's resources.
func bundledServer(resources string) (string, bool) {
	dir, err := filepath.Abs(filepath.Join(resources, "offline-translation"))
	if err != nil {
		return "", false
	}
	server := filepath.Join(dir, "runtime", "llama-server")
	if runtime.GOOS == "windows" {
		server += ".exe"
	}
	return server, isRegular(server)
}

// HasRuntime reports whether this build ships the offline inference runtime.
// Without it there is nothing to download a model for.
func HasRuntime(resources string) bool {
	_, ok := bundledServer(resources)
	return ok
}

// BundledModel returns a model that an earlier version shipped inside the app,
// so that an installation that has one never downloads it again.
func BundledModel(resources string) (string, bool) {
	path := filepath.Join(resources, "offline-translation", "model.gguf")
	return path, isRegular(path)
}

// FindBundled returns the offline engine when both the shipped runtime and the
// downloaded model at modelPath are in place.
func FindBundled(resources, modelPath string) (Bundled, bool) {
	server, ok := bundledServer(resources)
	if !ok || !isRegular(modelPath) {
		return Bundled{}, false
	}
	return Bundled{model: modelPath, server: server}, true
}

func isRegular(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// Start loads the model once for an episode. Canceling ctx stops the engine.
func (b Bundled) Start(ctx context.Context) (Translator, func(), error) {
	client, stop, err := b.StartClient(ctx)
	if err != nil {
		return nil, nil, err
	}
	return bundledTranslator{client: client}, stop, nil
}

// StartClient starts the bundled local llama-server and returns an OpenAI-
// compatible assistant client backed by the local model (Qwen3.5-2B) with
// reasoning disabled for low-latency offline translation, word notes, and
// sentence analysis.
func (b Bundled) StartClient(ctx context.Context) (assistant.Client, func(), error) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return assistant.Client{}, nil, err
	}
	port := fmt.Sprint(listener.Addr().(*net.TCPAddr).Port)
	listener.Close()

	var secret [32]byte
	rand.Read(secret[:])
	key := hex.EncodeToString(secret[:])
	ctx, cancel := context.WithCancel(ctx)
	cmd := subprocess.CommandContext(ctx, b.server, "--model", b.model, "--alias", "earloop-offline",
		"--host", "127.0.0.1", "--port", port, "--api-key", key, "--ctx-size", "4096",
		"--parallel", "1", "--reasoning-budget", "0", "--no-webui")
	cmd.Dir = filepath.Dir(b.server)
	if err := cmd.Start(); err != nil {
		cancel()
		return assistant.Client{}, nil, fmt.Errorf("无法启动离线语言引擎：%w", err)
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
			return assistant.Client{}, nil, fmt.Errorf("离线语言引擎启动失败：%v", processErr)
		case <-ready.Done():
			stop()
			transport.CloseIdleConnections()
			return assistant.Client{}, nil, fmt.Errorf("无法载入离线语言模型：%w", ready.Err())
		case <-ticker.C:
			req, _ := http.NewRequestWithContext(ready, http.MethodGet, base+"/health", nil)
			resp, err := health.Do(req)
			if err != nil {
				continue
			}
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return assistant.Client{
					Config: assistant.Config{BaseURL: base + "/v1", Model: "earloop-offline"},
					Key:    key, HTTP: client,
				}, func() {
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
