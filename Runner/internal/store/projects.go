package store

import (
	"context"
	"fmt"
)

// Project is a folder on the runner's computer where sessions run.
type Project struct {
	ID   int64
	Path string
}

// Projects returns every project, by path.
func (s *Store) Projects(ctx context.Context) ([]Project, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, path FROM projects ORDER BY path")
	if err != nil {
		return nil, fmt.Errorf("store: listing projects: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var projects []Project
	for rows.Next() {
		var p Project
		if err := rows.Scan(&p.ID, &p.Path); err != nil {
			return nil, fmt.Errorf("store: listing projects: %w", err)
		}
		projects = append(projects, p)
	}
	return projects, rows.Err()
}

// ProjectFor returns the project at path, adding it when it's new.
func (s *Store) ProjectFor(ctx context.Context, path string) (Project, error) {
	p := Project{Path: path}
	err := s.db.QueryRowContext(ctx,
		"INSERT INTO projects (path) VALUES (?) ON CONFLICT (path) DO UPDATE SET path = excluded.path RETURNING id",
		path).Scan(&p.ID)
	if err != nil {
		return Project{}, fmt.Errorf("store: adding a project: %w", err)
	}
	return p, nil
}

// RemoveProject forgets the project, and reports whether there was one.
func (s *Store) RemoveProject(ctx context.Context, id int64) (bool, error) {
	res, err := s.db.ExecContext(ctx, "DELETE FROM projects WHERE id = ?", id)
	if err != nil {
		return false, fmt.Errorf("store: removing a project: %w", err)
	}
	n, err := res.RowsAffected()
	return n > 0, err
}
