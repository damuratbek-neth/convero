package surface

import (
	"encoding/json"
	"net/http"
	"time"
)

type OperatorRecord struct {
	WorkspaceID    string `json:"workspace_id"`
	Name           string `json:"name"`
	RegionID       string `json:"region_id"`
	TierCents      int    `json:"tier_cents"`
	NumberStatus   string `json:"number_status"`
	DeletionStatus string `json:"deletion_status"`
}

type BreakGlass struct {
	Actor       string
	WorkspaceID string
	Reason      string
	Until       time.Time
}

type OperatorStore interface {
	Find(id string) (OperatorRecord, bool)
	RecordBreakGlass(row BreakGlass) error
	Open(actor, workspaceID string, now time.Time) (string, bool)
}

type memoryOperator struct {
	rows  map[string]OperatorRecord
	glass []BreakGlass
	pii   map[string]string
}

func NewMemoryOperator(rows map[string]OperatorRecord, pii map[string]string) OperatorStore {
	return &memoryOperator{rows: rows, pii: pii}
}

func (s *memoryOperator) Find(id string) (OperatorRecord, bool) {
	row, ok := s.rows[id]
	return row, ok
}

func (s *memoryOperator) RecordBreakGlass(row BreakGlass) error {
	s.glass = append(s.glass, row)
	return nil
}

func (s *memoryOperator) Open(actor, workspaceID string, now time.Time) (string, bool) {
	for _, row := range s.glass {
		if row.Actor == actor && row.WorkspaceID == workspaceID && now.Before(row.Until) && row.Reason != "" {
			return s.pii[workspaceID], true
		}
	}
	return "", false
}

func RegisterOperator(mux *http.ServeMux, store OperatorStore, actors map[string]struct{}) {
	mux.HandleFunc("GET /operator/workspaces", func(w http.ResponseWriter, r *http.Request) {
		if !operatorAllowed(r, actors) {
			http.Error(w, "operator", http.StatusForbidden)
			return
		}
		row, ok := store.Find(r.URL.Query().Get("workspace_id"))
		if !ok {
			http.Error(w, "workspace", http.StatusNotFound)
			return
		}
		writeJSON(w, row)
	})
	mux.HandleFunc("POST /operator/break-glass", func(w http.ResponseWriter, r *http.Request) {
		actor := r.Header.Get("x-operator")
		if _, ok := actors[actor]; !ok {
			http.Error(w, "operator", http.StatusForbidden)
			return
		}
		var body struct {
			WorkspaceID string `json:"workspace_id"`
			Reason      string `json:"reason"`
			Minutes     int    `json:"minutes"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Reason == "" || body.WorkspaceID == "" || body.Minutes <= 0 {
			http.Error(w, "body", http.StatusBadRequest)
			return
		}
		until := time.Now().UTC().Add(time.Duration(body.Minutes) * time.Minute)
		if err := store.RecordBreakGlass(BreakGlass{Actor: actor, WorkspaceID: body.WorkspaceID, Reason: body.Reason, Until: until}); err != nil {
			http.Error(w, "audit", http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]string{"audit": "recorded", "workspace_id": body.WorkspaceID})
	})
	mux.HandleFunc("GET /operator/emergency", func(w http.ResponseWriter, r *http.Request) {
		actor := r.Header.Get("x-operator")
		if _, ok := actors[actor]; !ok {
			http.Error(w, "operator", http.StatusForbidden)
			return
		}
		value, ok := store.Open(actor, r.URL.Query().Get("workspace_id"), time.Now().UTC())
		if !ok {
			http.Error(w, "break-glass", http.StatusForbidden)
			return
		}
		writeJSON(w, map[string]string{"workspace_id": r.URL.Query().Get("workspace_id"), "opened": value})
	})
}

func operatorAllowed(r *http.Request, actors map[string]struct{}) bool {
	_, ok := actors[r.Header.Get("x-operator")]
	return ok
}
