package library

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"

	"github.com/egoist/mygo/plugins/sqlite"
)

type Group struct{ ID, Name string }

func groupName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || name == "未分组" {
		return "", errors.New("分组名称无效")
	}
	return name, nil
}

func (s *Store) CreateGroup(name string) (string, error) {
	name, err := groupName(name)
	if err != nil {
		return "", err
	}
	id := rand.Text()
	_, err = s.db.Execute(context.Background(), `INSERT INTO material_groups(id,name,rank) SELECT ?,?,COALESCE(MAX(rank),0)+1 FROM material_groups`, id, name)
	if err != nil {
		return "", err
	}
	return id, nil
}

func (s *Store) RenameGroup(id, name string) error {
	name, err := groupName(name)
	if err != nil {
		return err
	}
	result, err := s.db.Execute(context.Background(), `UPDATE material_groups SET name=? WHERE id=?`, name, id)
	if err == nil && result.Changes == 0 {
		return errors.New("分组不存在")
	}
	return err
}

func (s *Store) Groups() ([]Group, error) {
	rows, err := s.db.Query(context.Background(), `SELECT id,name FROM material_groups ORDER BY rank,id`)
	if err != nil {
		return nil, err
	}
	var groups []Group
	for _, r := range rows.Values {
		groups = append(groups, Group{r[0].(string), r[1].(string)})
	}
	return groups, nil
}

func (s *Store) OrderGroups(ids []string) error {
	groups, err := s.Groups()
	if err != nil {
		return err
	}
	remaining := map[string]bool{}
	for _, g := range groups {
		remaining[g.ID] = true
	}
	var updates []sqlite.Statement
	for i, id := range ids {
		if !remaining[id] {
			return errors.New("分组顺序无效")
		}
		delete(remaining, id)
		updates = append(updates, sqlite.Statement{SQL: `UPDATE material_groups SET rank=? WHERE id=?`, Args: []any{int64(i), id}})
	}
	if len(remaining) > 0 {
		return errors.New("分组顺序不完整")
	}
	if len(updates) == 0 {
		return nil
	}
	_, err = s.db.Transaction(context.Background(), updates)
	return err
}

func (s *Store) DeleteGroup(id string) error {
	_, err := s.db.Transaction(context.Background(), []sqlite.Statement{
		{SQL: `DELETE FROM material_memberships WHERE group_id=?`, Args: []any{id}},
		{SQL: `DELETE FROM material_groups WHERE id=?`, Args: []any{id}},
	})
	return err
}

// Memberships omits ungrouped materials, including pre-existing episodes.
func (s *Store) Memberships() (map[string]string, error) {
	rows, err := s.db.Query(context.Background(), `SELECT material_id,group_id FROM material_memberships`)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, r := range rows.Values {
		out[r[0].(string)] = r[1].(string)
	}
	return out, nil
}

// A missing material or group yields NULL and rolls the whole assignment back.
func membership(id, group string) sqlite.Statement {
	if group == "" {
		return sqlite.Statement{SQL: `DELETE FROM material_memberships WHERE material_id=?`, Args: []any{id}}
	}
	return sqlite.Statement{SQL: `INSERT INTO material_memberships(material_id,group_id)
 VALUES((SELECT id FROM episodes WHERE id=? UNION ALL SELECT id FROM reading_documents WHERE id=?),
 (SELECT id FROM material_groups WHERE id=?))
 ON CONFLICT(material_id) DO UPDATE SET group_id=excluded.group_id`, Args: []any{id, id, group}}
}

func (s *Store) MoveMaterials(ids []string, group string) error {
	if len(ids) == 0 {
		return nil
	}
	batch := make([]sqlite.Statement, 0, len(ids))
	for _, id := range ids {
		batch = append(batch, membership(id, group))
	}
	_, err := s.db.Transaction(context.Background(), batch)
	return err
}
