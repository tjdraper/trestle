package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
)

// LineOffer is what a line last offered a session (Protocol/spec.md §6).
type LineOffer struct {
	ACP json.RawMessage
	// ACPFromNew is whether ACP came from session/new, which a load or resume doesn't replace.
	ACPFromNew bool
	Commands   json.RawMessage
	// HarnessVersion is the harness's version when ACP came from session/new.
	HarnessVersion string
}

// LineOffers returns what each line last offered, by line ID.
func (s *Store) LineOffers(ctx context.Context) (map[string]LineOffer, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT line_id, acp, acp_from_new, commands, harness_version FROM line_offers")
	if err != nil {
		return nil, fmt.Errorf("store: reading what lines offered: %w", err)
	}
	defer func() { _ = rows.Close() }()
	offers := map[string]LineOffer{}
	for rows.Next() {
		var id string
		var acp, commands, harnessVersion sql.NullString
		var o LineOffer
		if err := rows.Scan(&id, &acp, &o.ACPFromNew, &commands, &harnessVersion); err != nil {
			return nil, fmt.Errorf("store: reading what lines offered: %w", err)
		}
		if acp.Valid {
			o.ACP = json.RawMessage(acp.String)
		}
		if commands.Valid {
			o.Commands = json.RawMessage(commands.String)
		}
		o.HarnessVersion = harnessVersion.String
		offers[id] = o
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: reading what lines offered: %w", err)
	}
	return offers, nil
}

// SetLineOffer stores what a line last offered.
func (s *Store) SetLineOffer(ctx context.Context, lineID string, o LineOffer) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO line_offers (line_id, acp, acp_from_new, commands, harness_version) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (line_id) DO UPDATE SET acp = excluded.acp, acp_from_new = excluded.acp_from_new, commands = excluded.commands,
		harness_version = excluded.harness_version`,
		lineID, nullJSON(o.ACP), o.ACPFromNew, nullJSON(o.Commands), sql.NullString{String: o.HarnessVersion, Valid: o.HarnessVersion != ""})
	if err != nil {
		return fmt.Errorf("store: keeping what a line offered: %w", err)
	}
	return nil
}

func nullJSON(v json.RawMessage) sql.NullString {
	return sql.NullString{String: string(v), Valid: len(v) > 0}
}
