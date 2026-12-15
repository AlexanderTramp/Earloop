// Package speech synthesizes spoken audio with Microsoft Edge voices.
package speech

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const (
	edgeEndpoint  = "wss://api.msedgeservices.com/tts/cognitiveservices/websocket/v1"
	edgeVoice     = "en-US-AndrewMultilingualNeural"
	edgeClientKey = "6A5AA1D4EAFF4E9FB37E23D68491D6F4"
	edgeVersion   = "140.0.3485.14"
	maxSpeechText = 4 << 10
	maxSpeechMP3  = 4 << 20
	edgeCacheSize = 16
)

var ErrEdgeRateLimited = errors.New("Edge 语音服务暂时限制了请求")

type cachedSpeech struct {
	text string
	mp3  []byte
}

var edgeCache struct {
	sync.Mutex
	items      []cachedSpeech
	retryAfter time.Time
}

func EdgeMP3(ctx context.Context, text string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	text = strings.TrimSpace(text)
	edgeCache.Lock()
	for _, cached := range edgeCache.items {
		if cached.text == text {
			edgeCache.Unlock()
			return cached.mp3, nil
		}
	}
	paused := time.Now().Before(edgeCache.retryAfter)
	edgeCache.Unlock()
	if paused {
		return nil, fmt.Errorf("%w（本地冷却中）", ErrEdgeRateLimited)
	}
	mp3, err := edgeMP3(ctx, edgeEndpoint, text)
	edgeCache.Lock()
	defer edgeCache.Unlock()
	switch {
	case errors.Is(err, ErrEdgeRateLimited):
		edgeCache.retryAfter = time.Now().Add(time.Minute)
	case err == nil:
		if len(edgeCache.items) == edgeCacheSize {
			copy(edgeCache.items, edgeCache.items[1:])
			edgeCache.items = edgeCache.items[:edgeCacheSize-1]
		}
		edgeCache.items = append(edgeCache.items, cachedSpeech{text: text, mp3: mp3})
	}
	return mp3, err
}

func edgeMP3(ctx context.Context, endpoint, text string) ([]byte, error) {
	text = strings.TrimSpace(text)
	if len(text) == 0 || len(text) > maxSpeechText {
		return nil, errors.New("Edge 在线朗读的文本为空或过长")
	}
	ctx, cancel := context.WithTimeout(ctx, 7*time.Second)
	defer cancel()

	now := time.Now().UTC()
	address, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	query := url.Values{
		"ConnectionId":              {edgeID()},
		"Ocp-Apim-Subscription-Key": {edgeClientKey},
		"Sec-MS-GEC":                {edgeClientProof(now)},
		"Sec-MS-GEC-Version":        {"1-" + edgeVersion},
	}
	address.RawQuery = query.Encode()
	headers := http.Header{
		"Origin":          {"chrome-extension://jdiccldimpdaibmpdkjnbmckianbfold"},
		"Accept-Language": {"en-US,en;q=0.9"},
		"User-Agent":      {"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36 Edg/" + edgeVersion},
	}
	dialer := websocket.Dialer{
		Proxy: http.ProxyFromEnvironment, HandshakeTimeout: 5 * time.Second,
		Subprotocols: []string{"synthesize"},
	}
	conn, response, err := dialer.DialContext(ctx, address.String(), headers)
	if err != nil {
		if response != nil {
			response.Body.Close()
			if response.StatusCode == http.StatusTooManyRequests {
				return nil, fmt.Errorf("%w（HTTP 429）", ErrEdgeRateLimited)
			}
			return nil, fmt.Errorf("Edge 语音服务返回 HTTP %d", response.StatusCode)
		}
		return nil, err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	conn.SetReadLimit(maxSpeechMP3)

	if err := sendEdgeSpeech(conn, now, text); err != nil {
		return nil, err
	}
	mp3, err := readEdgeSpeech(conn)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return mp3, err
}

func edgeID() string {
	var data [16]byte
	rand.Read(data[:])
	return hex.EncodeToString(data[:])
}

func edgeClientProof(now time.Time) string {
	const windowsEpochSeconds = 11644473600
	seconds := now.Unix() + windowsEpochSeconds
	ticks := (seconds - seconds%300) * 10_000_000
	digest := sha256.Sum256([]byte(fmt.Sprint(ticks) + edgeClientKey))
	return fmt.Sprintf("%X", digest)
}

func sendEdgeSpeech(conn *websocket.Conn, now time.Time, text string) error {
	const config = `{"context":{"synthesis":{"audio":{"metadataoptions":{"sentenceBoundaryEnabled":false,"wordBoundaryEnabled":false},"outputFormat":"audio-24khz-48kbitrate-mono-mp3"}}}}`
	stamp := now.Format("Mon Jan 02 2006 15:04:05 GMT-0700 (Coordinated Universal Time)")
	frame := "X-Timestamp:" + stamp + "\r\nContent-Type:application/json; charset=utf-8\r\nPath:speech.config\r\n\r\n" + config
	if err := conn.WriteMessage(websocket.TextMessage, []byte(frame)); err != nil {
		return err
	}
	var ssml bytes.Buffer
	fmt.Fprintf(&ssml, "X-RequestId:%s\r\nContent-Type:application/ssml+xml\r\nX-Timestamp:%sZ\r\nPath:ssml\r\n\r\n", edgeID(), stamp)
	ssml.WriteString(`<speak xmlns="http://www.w3.org/2001/10/synthesis" version="1.0" xml:lang="en-US"><voice name="` + edgeVoice + `"><prosody pitch="+0Hz" rate="+0%" volume="+0%">`)
	if err := xml.EscapeText(&ssml, []byte(text)); err != nil {
		return err
	}
	ssml.WriteString("</prosody></voice></speak>")
	return conn.WriteMessage(websocket.TextMessage, ssml.Bytes())
}

func readEdgeSpeech(conn *websocket.Conn) ([]byte, error) {
	var mp3 []byte
	for {
		kind, frame, err := conn.ReadMessage()
		if err != nil {
			return nil, err
		}
		switch kind {
		case websocket.TextMessage:
			headers, _, _ := bytes.Cut(frame, []byte("\r\n\r\n"))
			if edgePath(headers) == "turn.end" {
				if len(mp3) == 0 {
					return nil, errors.New("Edge 语音服务没有返回音频")
				}
				return mp3, nil
			}
		case websocket.BinaryMessage:
			if len(frame) < 2 {
				return nil, errors.New("Edge 语音音频帧不完整")
			}
			offset := 2 + int(binary.BigEndian.Uint16(frame))
			if offset > len(frame) {
				return nil, errors.New("Edge 语音音频帧不完整")
			}
			if edgePath(frame[2:offset]) == "audio" {
				if len(mp3)+len(frame)-offset > maxSpeechMP3 {
					return nil, errors.New("Edge 语音返回的音频过大")
				}
				mp3 = append(mp3, frame[offset:]...)
			}
		}
	}
}

func edgePath(headers []byte) string {
	for line := range bytes.SplitSeq(headers, []byte("\r\n")) {
		if path, ok := bytes.CutPrefix(line, []byte("Path:")); ok {
			return string(bytes.TrimSpace(path))
		}
	}
	return ""
}
