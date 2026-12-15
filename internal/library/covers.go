package library

import (
	"context"
	"errors"
	"strings"
)

// MaterialCovers maps a material ID to the file name of its chosen cover
// image. Materials without a cover are omitted.
func (s *Store) MaterialCovers() (map[string]string, error) {
	rows, err := s.db.Query(context.Background(), `SELECT material_id,file FROM material_covers`)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, r := range rows.Values {
		out[r[0].(string)] = r[1].(string)
	}
	return out, nil
}

// SetMaterialCover stores the cover file name of a material, replacing any
// earlier cover. The file itself is owned by the caller.
func (s *Store) SetMaterialCover(id, file string) error {
	if strings.TrimSpace(id) == "" || strings.TrimSpace(file) == "" {
		return errors.New("封面数据无效")
	}
	_, err := s.db.Execute(context.Background(), `INSERT INTO material_covers(material_id,file) VALUES(?,?)
 ON CONFLICT(material_id) DO UPDATE SET file=excluded.file`, id, file)
	return err
}

// DeleteMaterialCover removes a material's cover choice.
func (s *Store) DeleteMaterialCover(id string) error {
	_, err := s.db.Execute(context.Background(), `DELETE FROM material_covers WHERE material_id=?`, id)
	return err
}
