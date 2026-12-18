package tenants

import (
	"database/sql"
	"encoding/json"
	"net/http"
)

type Membership struct {
	WorkspaceID string `json:"workspace_id"`
	RegionID    string `json:"region_id"`
	Seat        string `json:"seat"`
}

type MembershipStore interface {
	ForSubject(subject string) ([]Membership, error)
}

type memoryMembership struct {
	rows map[string][]Membership
}

func NewMemoryMembership(rows map[string][]Membership) MembershipStore {
	return &memoryMembership{rows: rows}
}

func (s *memoryMembership) ForSubject(subject string) ([]Membership, error) {
	rows := s.rows[subject]
	if rows == nil {
		return []Membership{}, nil
	}
	return rows, nil
}

type PostgresMembership struct {
	db *sql.DB
}

func NewPostgresMembership(db *sql.DB) MembershipStore {
	return &PostgresMembership{db: db}
}

func (s *PostgresMembership) ForSubject(subject string) ([]Membership, error) {
	rows, err := s.db.Query(`
		SELECT workspace_id::text, region_id::text, seat
		FROM app.membership_for_subject($1)`, subject)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []Membership{}
	for rows.Next() {
		var row Membership
		if err := rows.Scan(&row.WorkspaceID, &row.RegionID, &row.Seat); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func RegisterMembership(mux *http.ServeMux, store MembershipStore) {
	mux.HandleFunc("GET /tenants/membership", func(w http.ResponseWriter, r *http.Request) {
		subject := r.URL.Query().Get("subject")
		if subject == "" {
			http.Error(w, "subject", http.StatusBadRequest)
			return
		}
		rows, err := store.ForSubject(subject)
		if err != nil {
			http.Error(w, "membership", http.StatusInternalServerError)
			return
		}
		if rows == nil {
			rows = []Membership{}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"membership": rows})
	})
}
