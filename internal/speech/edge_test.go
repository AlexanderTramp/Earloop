package speech

import (
	"context"
	"encoding/binary"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func edgeTestServer(t *testing.T, handle func(*websocket.Conn)) string {
	t.Helper()
	upgrader := websocket.Upgrader{Subprotocols: []string{"synthesize"}, CheckOrigin: func(*http.Request) bool { return true }}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		conn, err := upgrader.Upgrade(w, req, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.Close()
		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		handle(conn)
	}))
	t.Cleanup(srv.Close)
	return "ws" + strings.TrimPrefix(srv.URL, "http")
}

func TestEdgeUsesAndrewVoiceAndReturnsAudioFrames(t *testing.T) {
	endpoint := edgeTestServer(t, func(conn *websocket.Conn) {
		for _, want := range []string{"audio-24khz-48kbitrate-mono-mp3", edgeVoice + "\"><prosody pitch=\"+0Hz\" rate=\"+0%\" volume=\"+0%\">An &amp; B &lt;C&gt;"} {
			_, message, err := conn.ReadMessage()
			if err != nil || !strings.Contains(string(message), want) {
				t.Errorf("invalid speech frame: %q, %v", message, err)
				return
			}
		}
		header := []byte("Path:audio\r\nContent-Type:audio/mpeg\r\n")
		frame := binary.BigEndian.AppendUint16(nil, uint16(len(header)))
		frame = append(append(frame, header...), []byte("audio")...)
		if err := conn.WriteMessage(websocket.BinaryMessage, frame); err != nil {
			t.Error(err)
			return
		}
		if err := conn.WriteMessage(websocket.TextMessage, []byte("Path:turn.end\r\n\r\n")); err != nil {
			t.Error(err)
		}
	})
	mp3, err := edgeMP3(t.Context(), endpoint, "An & B <C>")
	if err != nil || string(mp3) != "audio" {
		t.Fatalf("MP3 = %q, %v", mp3, err)
	}
}

func TestEdgeRateLimitedErrorIsExported(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "too many requests", http.StatusTooManyRequests)
	}))
	defer srv.Close()
	endpoint := "ws" + strings.TrimPrefix(srv.URL, "http")
	_, err := edgeMP3(t.Context(), endpoint, "rate limited")
	if !errors.Is(err, ErrEdgeRateLimited) || err.Error() != "Edge 语音服务暂时限制了请求（HTTP 429）" {
		t.Fatalf("429 error = %v, want ErrEdgeRateLimited with HTTP 429", err)
	}
	if ErrEdgeRateLimited.Error() != "Edge 语音服务暂时限制了请求" {
		t.Fatalf("ErrEdgeRateLimited message = %q", ErrEdgeRateLimited.Error())
	}
}

func TestEdgePausedErrorSaysLocalCooldown(t *testing.T) {
	edgeCache.Lock()
	previous := edgeCache.retryAfter
	edgeCache.retryAfter = time.Now().Add(time.Minute)
	edgeCache.Unlock()
	t.Cleanup(func() {
		edgeCache.Lock()
		edgeCache.retryAfter = previous
		edgeCache.Unlock()
	})
	_, err := EdgeMP3(t.Context(), "paused cooldown test text")
	if !errors.Is(err, ErrEdgeRateLimited) || err.Error() != "Edge 语音服务暂时限制了请求（本地冷却中）" {
		t.Fatalf("paused error = %v, want ErrEdgeRateLimited with local cooldown", err)
	}
	if ErrEdgeRateLimited.Error() != "Edge 语音服务暂时限制了请求" {
		t.Fatalf("ErrEdgeRateLimited message = %q", ErrEdgeRateLimited.Error())
	}
}

func TestEdgeClosesConnectionWhenSpeechIsCanceled(t *testing.T) {
	waiting := make(chan struct{})
	closed := make(chan struct{})
	endpoint := edgeTestServer(t, func(conn *websocket.Conn) {
		defer close(closed)
		for range 2 {
			if _, _, err := conn.ReadMessage(); err != nil {
				t.Error(err)
				close(waiting)
				return
			}
		}
		close(waiting)
		if _, _, err := conn.ReadMessage(); err == nil {
			t.Error("connection should close when the user stops playback")
		}
	})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	result := make(chan error, 1)
	go func() {
		_, err := edgeMP3(ctx, endpoint, "hello")
		result <- err
	}()
	select {
	case <-waiting:
	case <-time.After(5 * time.Second):
		t.Fatal("Edge request did not arrive")
	}
	cancel()
	if err := <-result; !errors.Is(err, context.Canceled) {
		t.Fatalf("synthesis after cancellation: %v", err)
	}
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("cancellation left the connection open")
	}
}
