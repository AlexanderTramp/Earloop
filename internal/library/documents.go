package library

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"strings"

	"earloop/internal/document"
	"github.com/egoist/mygo/plugins/sqlite"
)

// DocumentInfo is sufficient for listing and duplicate previews. Only opening
// a lesson loads its full snapshot. Text-only lessons never enter List().
type DocumentInfo struct {
	ID, Title, FileHash, BodyHash, SentenceID string
}

func (s *Store) Documents() ([]DocumentInfo, error) {
	rows, err := s.db.Query(context.Background(), `SELECT id,title,file_hash,body_hash,sentence_id FROM reading_documents ORDER BY rowid DESC`)
	if err != nil {
		return nil, err
	}
	var out []DocumentInfo
	for _, r := range rows.Values {
		out = append(out, DocumentInfo{r[0].(string), r[1].(string), r[2].(string), r[3].(string), r[4].(string)})
	}
	return out, nil
}

// ImportDocument commits one confirmed choice. Intentionally kept copies get
// independent IDs even if their fingerprints and original paths match.
func (s *Store) ImportDocument(d document.Document, group string) (string, error) {
	d.Title = strings.TrimSpace(d.Title)
	if d.Title == "" || len(d.Sentences) == 0 || d.BodyHash == "" || d.FileHash == "" {
		return "", errors.New("文档缺少标题或正文")
	}
	data, err := json.Marshal(d)
	if err != nil {
		return "", err
	}
	id := "doc-" + rand.Text()
	batch := []sqlite.Statement{{SQL: `INSERT INTO reading_documents(id,title,file_hash,body_hash,snapshot) VALUES(?,?,?,?,?)`, Args: []any{id, d.Title, d.FileHash, d.BodyHash, string(data)}}}
	if group != "" {
		batch = append(batch, membership(id, group))
	}
	_, err = s.db.Transaction(context.Background(), batch)
	if err != nil {
		return "", err
	}
	return id, nil
}

func (s *Store) ReadDocument(id string) (document.Document, string, error) {
	var d document.Document
	rows, err := s.db.Query(context.Background(), `SELECT snapshot,sentence_id FROM reading_documents WHERE id=?`, id)
	if err != nil {
		return d, "", err
	}
	if len(rows.Values) == 0 {
		return d, "", errors.New("文档不存在")
	}
	r := rows.Values[0]
	err = json.Unmarshal([]byte(r[0].(string)), &d)
	return d, r[1].(string), err
}

func (s *Store) SaveReadingPosition(id, sentence string) error {
	result, err := s.db.Execute(context.Background(), `UPDATE reading_documents SET sentence_id=? WHERE id=? AND EXISTS
 (SELECT 1 FROM json_each(snapshot,'$.Sentences') WHERE json_extract(value,'$.ID')=?)`, sentence, id, sentence)
	if err == nil && result.Changes == 0 {
		return errors.New("文档或句子不存在")
	}
	return err
}

func (s *Store) DeleteDocument(id string) error {
	exists, err := s.db.Query(context.Background(), `SELECT 1 FROM episodes WHERE id=? LIMIT 1`, id)
	if err != nil {
		return err
	}
	if len(exists.Values) > 0 {
		return errors.New("该文档已绑定媒体，请删除媒体")
	}
	_, err = s.db.Transaction(context.Background(), []sqlite.Statement{
		membership(id, ""),
		{SQL: `DELETE FROM material_covers WHERE material_id=?`, Args: []any{id}},
		{SQL: `DELETE FROM reading_documents WHERE id=?`, Args: []any{id}},
	})
	return err
}
