package assistant

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"earloop/internal/study"
)

func TestShadowCoachAudioRequestSendsInputAudioBlock(t *testing.T) {
	wav := []byte("RIFFfakewavdata")
	var gotBody map[string]any
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Errorf("decode body: %v", err)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		reply := `{"scores":{"accuracy":88,"fluency":76,"completeness":100},"summary":"整体清晰，注意句尾收音。","tips":[{"target":"light","issue":"尾音偏浊","how":"舌尖轻抵上齿龈干脆发 /t/"}]}`
		encoded, _ := json.Marshal(reply)
		fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":%s},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n", string(encoded))
	}))
	defer s.Close()

	client := Client{Config: Config{BaseURL: s.URL + "/v1", Model: "gemini-2.5-flash"}}
	req := Request{
		Kind: "shadow_coach",
		Shadow: &ShadowInput{
			Expected:     "The amount of light.",
			Heard:        "The amount of lives.",
			Accuracy:     75,
			Fluency:      70,
			Completeness: 100,
			WrongWords:   []string{"light."},
		},
		AudioWAV: wav,
	}
	res, err := client.Generate(context.Background(), req, nil)
	if err != nil {
		t.Fatal(err)
	}
	coach, err := ParseShadowCoach(res.Text)
	if err != nil {
		t.Fatal(err)
	}
	if coach.Scores == nil || *coach.Scores.Fluency != 76 || len(coach.Tips) != 1 || coach.Tips[0].Target != "light" {
		t.Fatalf("unexpected coach = %+v", coach)
	}

	msgs, _ := gotBody["messages"].([]any)
	if len(msgs) != 2 {
		t.Fatalf("messages = %+v", msgs)
	}
	userMsg, _ := msgs[1].(map[string]any)
	parts, _ := userMsg["content"].([]any)
	if len(parts) != 2 {
		t.Fatalf("expected 2 content parts for audio, got %+v", parts)
	}
	audioPart, _ := parts[1].(map[string]any)
	if audioPart["type"] != "input_audio" {
		t.Fatalf("second part type = %v", audioPart["type"])
	}
	ia, _ := audioPart["input_audio"].(map[string]any)
	if ia["format"] != "wav" || ia["data"] != base64.StdEncoding.EncodeToString(wav) {
		t.Fatalf("input_audio = %+v", ia)
	}
}

func TestShadowCoachTextPromptAndParse(t *testing.T) {
	system, user, err := prompt(Request{
		Kind: "shadow_coach",
		Shadow: &ShadowInput{
			Expected:     "Experts don't know for sure.",
			Heard:        "Experts don't know for sure.",
			Accuracy:     92,
			Fluency:      80,
			Completeness: 100,
			Phonemes: []study.WordPronounce{{
				Word:   "sure",
				Score:  52,
				Phones: []study.PhoneScore{{Phone: "SH", Score: 90}, {Phone: "UH", Score: 30, HeardAs: "AO"}},
			}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(system, "do NOT have raw audio") || !strings.Contains(user, `"phonemes"`) {
		t.Fatalf("unexpected prompt:\nsys=%s\nuser=%s", system, user)
	}
	// Existing cache keys must remain clean without shadow fields.
	b, _ := json.Marshal(Request{Kind: "word", Word: "sure"})
	if strings.Contains(string(b), "Shadow") || strings.Contains(string(b), "AudioWAV") {
		t.Fatalf("word request leaked shadow fields: %s", b)
	}
}

func TestParseShadowCoachClampsAndCaps(t *testing.T) {
	raw := "```json\n{\"scores\":{\"accuracy\":120,\"fluency\":-5},\"summary\":\"  挺顺畅的  \",\"tips\":[{\"target\":\"a\",\"how\":\"1\"},{\"target\":\"b\",\"issue\":\"错\"},{\"target\":\"c\",\"how\":\"3\"},{\"target\":\"d\",\"how\":\"4\"}]}\n```"
	c, err := ParseShadowCoach(raw)
	if err != nil {
		t.Fatal(err)
	}
	if c.Summary != "挺顺畅的" || len(c.Tips) != 3 {
		t.Fatalf("parsed = %+v", c)
	}
	if *c.Scores.Accuracy != 100 || *c.Scores.Fluency != 0 || c.Scores.Completeness != nil {
		t.Fatalf("scores = %+v", c.Scores)
	}
	if c.Tips[1].How != "错" || c.Tips[1].Issue != "" {
		t.Fatalf("tip fallback = %+v", c.Tips[1])
	}
}
