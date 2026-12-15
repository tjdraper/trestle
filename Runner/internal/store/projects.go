package store

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
)

// Project is a folder on the runner's computer where sessions run.
type Project struct {
	ID       int64
	Path     string
	Favorite bool
}

// Projects returns every project: the favorites first, in their order, then the rest by path.
func (s *Store) Projects(ctx context.Context) ([]Project, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT id, path, favorite_order IS NOT NULL FROM projects ORDER BY favorite_order IS NULL, favorite_order, path")
	if err != nil {
		return nil, fmt.Errorf("store: listing projects: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var projects []Project
	for rows.Next() {
		var p Project
		if err := rows.Scan(&p.ID, &p.Path, &p.Favorite); err != nil {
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
		"INSERT INTO projects (path) VALUES (?) ON CONFLICT (path) DO UPDATE SET path = excluded.path RETURNING id, favorite_order IS NOT NULL",
		path).Scan(&p.ID, &p.Favorite)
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

// SetFavorite adds the project to the end of the favorites, or takes it out, and reports whether
// there's such a project. A favorite stays where it is when it's added again.
func (s *Store) SetFavorite(ctx context.Context, id int64, favorite bool) (bool, error) {
	query := "UPDATE projects SET favorite_order = NULL WHERE id = ?"
	if favorite {
		query = `UPDATE projects SET favorite_order = coalesce(favorite_order,
			(SELECT coalesce(max(favorite_order), -1) + 1 FROM projects)) WHERE id = ?`
	}
	res, err := s.db.ExecContext(ctx, query, id)
	if err != nil {
		return false, fmt.Errorf("store: organizing a project: %w", err)
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// OrderFavorites puts the favorites among ids first, in that order, and the favorites ids leaves
// out after them in their order. An ID that isn't a favorite is ignored.
func (s *Store) OrderFavorites(ctx context.Context, ids []int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: ordering favorites: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	current, err := favoriteIDs(ctx, tx)
	if err != nil {
		return err
	}
	order := make([]int64, 0, len(current))
	for _, id := range ids {
		if slices.Contains(current, id) && !slices.Contains(order, id) {
			order = append(order, id)
		}
	}
	for _, id := range current {
		if !slices.Contains(order, id) {
			order = append(order, id)
		}
	}
	for i, id := range order {
		if _, err := tx.ExecContext(ctx, "UPDATE projects SET favorite_order = ? WHERE id = ?", i, id); err != nil {
			return fmt.Errorf("store: ordering favorites: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: ordering favorites: %w", err)
	}
	return nil
}

func favoriteIDs(ctx context.Context, tx *sql.Tx) ([]int64, error) {
	rows, err := tx.QueryContext(ctx, "SELECT id FROM projects WHERE favorite_order IS NOT NULL ORDER BY favorite_order")
	if err != nil {
		return nil, fmt.Errorf("store: ordering favorites: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("store: ordering favorites: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
