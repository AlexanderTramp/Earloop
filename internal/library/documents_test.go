package library

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"earloop/internal/document"
	"earloop/internal/progress"
	"earloop/internal/study"
)

func TestSharedIDDocumentAndSyntheticMedia(t *testing.T) {
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	s, err := Open(filepath.Join(dir, "library.sqlite"))
	check(err)
	defer s.Close()

	group, err := s.CreateGroup("Synthetic")
	check(err)
	src := filepath.Join(dir, "lesson.txt")
	check(os.WriteFile(src, []byte("First sentence. Second sentence."), 0600))
	d, err := document.Read(src)
	check(err)
	id, err := s.ImportDocument(d, group)
	check(err)
	position := d.Sentences[1].ID
	check(s.SaveReadingPosition(id, position))
	var rec progress.Record
	rec.AddWatched(0, 2)
	check(s.SaveRecord(id, rec))
	check(s.SaveReviews([]study.SentenceReview{{EpisodeID: id, Version: "v1", SegmentID: d.Sentences[0].ID}}, &Attempt{
		EpisodeID: id, Version: "v1", SegmentID: d.Sentences[0].ID, Answer: d.Sentences[0].Text,
		Grade: study.GradeDictation(d.Sentences[0].Text, d.Sentences[0].Text),
	}))

	// Adding synthetic narration shares the document ID without replacing its
	// snapshot, reading position or group membership.
	ep := study.Episode{ID: id, Title: "Synthetic", TranscriptVersion: "v1", MediaPath: "synthetic.wav",
		Segments: []study.Segment{{ID: "s1", Text: d.Sentences[0].Text}}}
	check(s.SaveEpisode(ep))
	check(s.SaveSession(id, study.Session{Position: 3}))
	got, pos, err := s.ReadDocument(id)
	check(err)
	if !reflect.DeepEqual(got, d) || pos != position {
		t.Fatalf("snapshot or reading position changed: %+v %q", got, pos)
	}
	groups, err := s.Memberships()
	check(err)
	if groups[id] != group {
		t.Fatalf("membership = %v", groups)
	}
	docs, err := s.Documents()
	check(err)
	if len(docs) != 1 || docs[0].ID != id || docs[0].SentenceID != position {
		t.Fatalf("documents = %+v", docs)
	}
	items, err := s.List()
	check(err)
	if len(items) != 1 || items[0].Episode.ID != id || items[0].Episode.MediaPath != "synthetic.wav" {
		t.Fatalf("episodes = %+v", items)
	}

	if err = s.DeleteDocument(id); err == nil {
		t.Fatal("document with a same-ID episode was deleted directly")
	}
	if got, pos, err = s.ReadDocument(id); err != nil || !reflect.DeepEqual(got, d) || pos != position {
		t.Fatalf("rejected delete changed document: %+v %q %v", got, pos, err)
	}
	if groups, _ = s.Memberships(); groups[id] != group {
		t.Fatalf("rejected delete changed membership: %v", groups)
	}
	if _, found, err := s.Episode(id); err != nil || !found {
		t.Fatalf("rejected delete changed episode: %v %v", found, err)
	}

	// Deleting the media removes the shared document and all study records.
	check(s.DeleteEpisode(id))
	if _, found, err := s.Episode(id); err != nil || found {
		t.Fatalf("episode remains: %v %v", found, err)
	}
	if _, _, err := s.ReadDocument(id); err == nil {
		t.Fatal("document remains after deleting media")
	}
	if docs, _ = s.Documents(); len(docs) != 0 {
		t.Fatalf("documents remain: %+v", docs)
	}
	if groups, _ = s.Memberships(); len(groups) != 0 {
		t.Fatalf("memberships remain: %v", groups)
	}
	if record, _ := s.Record(id); len(record.Watched) != 0 {
		t.Fatalf("learning record remains: %+v", record)
	}
	if items, _ = s.List(); len(items) != 0 {
		t.Fatalf("episodes remain: %+v", items)
	}
	if reviews, _ := s.SentenceReviews(); len(reviews) != 0 {
		t.Fatalf("reviews remain: %+v", reviews)
	}
	rows, err := s.db.Query(t.Context(), `SELECT (SELECT COUNT(*) FROM attempts) + (SELECT COUNT(*) FROM sentence_reviews) + (SELECT COUNT(*) FROM reading_documents) + (SELECT COUNT(*) FROM learning) + (SELECT COUNT(*) FROM material_memberships) + (SELECT COUNT(*) FROM episodes) + (SELECT COUNT(*) FROM transcript_versions)`)
	check(err)
	if rows.Values[0][0] != int64(0) {
		t.Fatalf("orphan records remain: %+v", rows.Values)
	}
}
