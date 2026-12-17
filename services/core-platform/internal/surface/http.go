package surface

import (
	"encoding/json"
	"net/http"

	"convero.example/core-platform/internal/attribution"
	"convero.example/core-platform/internal/workflows"
)

type Deps struct {
	ClickHouse attribution.Client
	Signal     func(workflowID string, decision workflows.Approval) error
	Queue      func(workspaceID string) ([]QueueItem, error)
}

type QueueItem struct {
	ID         string  `json:"id"`
	WorkflowID string  `json:"workflow_id"`
	Confidence float64 `json:"confidence"`
}

func Register(mux *http.ServeMux, deps Deps) {
	mux.HandleFunc("GET /analytics/xray", func(w http.ResponseWriter, r *http.Request) {
		row, err := deps.ClickHouse.XRay(r.Context(), r.URL.Query().Get("workspace_id"), r.URL.Query().Get("region_id"))
		if err != nil {
			http.Error(w, "xray", http.StatusBadGateway)
			return
		}
		writeJSON(w, row)
	})
	mux.HandleFunc("GET /analytics/roas", func(w http.ResponseWriter, r *http.Request) {
		name, spend, revenue, err := deps.ClickHouse.Creative(r.Context(), r.URL.Query().Get("workspace_id"), r.URL.Query().Get("region_id"))
		if err != nil {
			http.Error(w, "roas", http.StatusBadGateway)
			return
		}
		writeJSON(w, map[string]any{"name": name, "spend_cents": spend, "revenue_cents": revenue})
	})
	mux.HandleFunc("GET /analytics/trace", func(w http.ResponseWriter, r *http.Request) {
		steps, traceID, err := deps.ClickHouse.Trace(r.Context(), r.URL.Query().Get("workspace_id"), r.URL.Query().Get("region_id"))
		if err != nil {
			http.Error(w, "trace", http.StatusBadGateway)
			return
		}
		writeJSON(w, map[string]any{"steps": steps, "trace_id": traceID})
	})
	mux.HandleFunc("GET /queue", func(w http.ResponseWriter, r *http.Request) {
		if deps.Queue == nil {
			writeJSON(w, []QueueItem{})
			return
		}
		items, err := deps.Queue(r.URL.Query().Get("workspace_id"))
		if err != nil {
			http.Error(w, "queue", http.StatusBadGateway)
			return
		}
		writeJSON(w, items)
	})
	mux.HandleFunc("POST /hitl", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			WorkflowID  string  `json:"workflow_id"`
			Decision    string  `json:"decision"`
			Confidence  float64 `json:"confidence"`
			WorkspaceID string  `json:"workspace_id"`
			RegionID    string  `json:"region_id"`
			EventID     string  `json:"event_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "body", http.StatusBadRequest)
			return
		}
		if body.Decision != "approve" && body.Decision != "reject" {
			http.Error(w, "decision", http.StatusBadRequest)
			return
		}
		if body.Confidence < 0.65 || body.Confidence > 0.93 {
			http.Error(w, "confidence", http.StatusBadRequest)
			return
		}
		decision := workflows.Approval{
			Decision: body.Decision, Confidence: body.Confidence,
			WorkspaceID: body.WorkspaceID, RegionID: body.RegionID, EventID: body.EventID,
		}
		if deps.Signal != nil {
			if err := deps.Signal(body.WorkflowID, decision); err != nil {
				http.Error(w, "signal", http.StatusBadGateway)
				return
			}
		}
		writeJSON(w, map[string]any{
			"workflow": "HumanApprovalWorkflow",
			"signal":   "human_approval",
			"decision": body.Decision,
		})
	})
}

func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}
