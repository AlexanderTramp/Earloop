package wordbook

import (
	"testing"
	"time"
)

func TestSavedWordsSurviveEncodingAndComeNewestFirst(t *testing.T) {
	b := New()
	t0 := time.Unix(1000, 0)
	b.Save(Word{ID: "emerge", Word: "emerging", Sentence: "It is emerging."}, t0)
	b.Save(Word{ID: "image", Word: "image", Sentence: "An image."}, t0.Add(time.Minute))
	b.Save(Word{ID: "emerge", Word: "changed"}, t0.Add(time.Hour)) // already saved: ignored

	saved, err := b.Encode()
	if err != nil {
		t.Fatal(err)
	}
	back, err := Decode(saved)
	if err != nil {
		t.Fatal(err)
	}
	words := back.Newest()
	if len(words) != 2 || words[0].ID != "image" || words[1].Word != "emerging" {
		t.Fatalf("words = %+v", words)
	}
}

func TestSavingAKnownWordMakesItUnknown(t *testing.T) {
	b := New()
	b.Know("emerge", time.Unix(1, 0))
	b.Save(Word{ID: "emerge"}, time.Unix(2, 0))
	if _, ok := b.Known["emerge"]; ok {
		t.Fatal("a saved word still counts as known")
	}
	b.SetContext("emerge", "浮现")
	if b.Words["emerge"].Context != "浮现" {
		t.Fatal("context not recorded")
	}
	b.Remove("emerge")
	if len(b.Words) != 0 {
		t.Fatal("word not removed")
	}
}

func TestDecodeToleratesEmptyAndBrokenText(t *testing.T) {
	if b, err := Decode(""); err != nil || b.Words == nil {
		t.Fatalf("empty: %v", err)
	}
	if b, err := Decode("{"); err == nil || b.Words == nil {
		t.Fatal("broken text should error but still give a usable book")
	}
	if b, _ := Decode(`{"words":null}`); b.Known == nil || b.Words == nil {
		t.Fatal("null maps must be made")
	}
}
