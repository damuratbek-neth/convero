package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"convero.example/core-platform/internal/attribution"
	"convero.example/core-platform/internal/billing"
	"convero.example/core-platform/internal/capi"
	"convero.example/core-platform/internal/meta"
	"convero.example/core-platform/internal/pipeline"
	"convero.example/core-platform/internal/surface"
	"convero.example/core-platform/internal/workflows"
	temporal "go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
)

const taskQueue = "convero"

func liveClickHouse() attribution.Client {
	return attribution.NewClient(os.Getenv("CLICKHOUSE_URL"), os.Getenv("CLICKHOUSE_USER"), os.Getenv("CLICKHOUSE_PASSWORD"))
}

func startTemporal(db *sql.DB, clickHouse attribution.Client) temporal.Client {
	address := os.Getenv("TEMPORAL_ADDRESS")
	if address == "" {
		return nil
	}
	client, err := temporal.Dial(temporal.Options{HostPort: address})
	if err != nil {
		log.Fatal(err)
	}
	temporalWorker := worker.New(client, taskQueue, worker.Options{})
	workflows.Register(temporalWorker)
	workflows.SetApprovalApply(func(ctx context.Context, decision workflows.Approval) error {
		return applyDecision(ctx, db, clickHouse, decision)
	})
	go func() {
		if err := temporalWorker.Run(worker.InterruptCh()); err != nil {
			log.Fatal(err)
		}
	}()
	return client
}

func signalWorkflow(client temporal.Client) func(string, workflows.Approval) error {
	if client == nil {
		return nil
	}
	return func(workflowID string, decision workflows.Approval) error {
		return client.SignalWorkflow(context.Background(), workflowID, "", workflows.HumanApprovalSignal, decision)
	}
}

func startConsumer(db *sql.DB, clickHouse attribution.Client, temporalClient temporal.Client) {
	base := os.Getenv("KAFKA_HTTP_URL")
	if base == "" {
		return
	}
	seen := pipeline.NewSeen()
	go func() {
		err := pipeline.Consume(context.Background(), base, "convero-platform", []string{
			"revenue.signals.detected", "meta.webhooks.raw",
		}, func(ctx context.Context, record pipeline.Record) error {
			effect, applyErr := pipeline.Apply(record.Topic, record.Payload, time.Now().UTC())
			if applyErr != nil {
				return nil
			}
			if effect.EventID != "" && !effect.Paddle && seen.Observe(record.Topic+"|"+effect.EventID, "") {
				return nil
			}
			return persist(ctx, db, clickHouse, temporalClient, effect)
		})
		log.Printf("consumer stopped: %v", err)
	}()
}

func persist(ctx context.Context, db *sql.DB, clickHouse attribution.Client, temporalClient temporal.Client, effect pipeline.Effect) error {
	if effect.WorkspaceID == "" {
		effect.WorkspaceID = os.Getenv("DEMO_WORKSPACE_ID")
	}
	if effect.RegionID == "" {
		effect.RegionID = envOr("REGION_ID", "us-east")
	}
	if effect.Paddle {
		_, err := billing.Reconcile(ctx, billing.NewPostgresStore(db), effect.Body)
		return err
	}
	if effect.Heartbeat && temporalClient != nil {
		_, _ = temporalClient.ExecuteWorkflow(ctx, temporal.StartWorkflowOptions{
			ID: "heartbeat-" + effect.EventID, TaskQueue: taskQueue,
		}, workflows.CoexistenceHeartbeatGuardian, workflows.HeartbeatInput{PhoneID: effect.EventID})
		return nil
	}
	if effect.Leakage {
		return insertLeak(ctx, clickHouse, effect)
	}
	if effect.Hitl && temporalClient != nil {
		workflowID := "hitl-" + effect.EventID
		_, err := temporalClient.ExecuteWorkflow(ctx, temporal.StartWorkflowOptions{ID: workflowID, TaskQueue: taskQueue}, workflows.HumanApprovalWorkflow)
		if err != nil {
			return err
		}
		_, err = db.ExecContext(ctx, `
			INSERT INTO approval_queue (workspace_id, region_id, workflow_id, event_id, confidence)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (workflow_id) DO NOTHING`,
			effect.WorkspaceID, effect.RegionID, workflowID, effect.EventID, effect.Confidence)
		return err
	}
	if effect.Dispatch {
		return writeTrace(ctx, clickHouse, effect)
	}
	return nil
}

func writeTrace(ctx context.Context, clickHouse attribution.Client, effect pipeline.Effect) error {
	status, emq := capiResult(ctx, effect.EventID, effect.WorkspaceID, effect.AmountMinor)
	steps := []string{"Ad Creative", "Edge Click", "Chat/Receipt", "Confidence and AOV Gate", fmt.Sprintf("CAPI HTTP %d", status), "EMQ", "OpenTelemetry trace id"}
	campaign := effect.Source
	if campaign == "" {
		campaign = "receipt"
	}
	spend := fmt.Sprintf(`
		INSERT INTO convero.ad_spend_hourly
		(region_id, workspace_id, event_date, hour, ad_account_id, campaign_id, spend_minor, impressions, clicks)
		VALUES (%s, %s, today(), toStartOfHour(now()), 'demo', %s, %d, 1, 1)`,
		sqlQuote(effect.RegionID), sqlQuote(effect.WorkspaceID), sqlQuote(campaign), effect.AmountMinor)
	if err := clickHouse.Exec(ctx, spend); err != nil {
		return err
	}
	revenue := fmt.Sprintf(`
		INSERT INTO convero.attributed_revenue
		(region_id, workspace_id, event_date, revenue_event_id, amount_minor, currency, click_id_kind)
		VALUES (%s, %s, today(), generateUUIDv4(), %d, 'USD', 'none')`,
		sqlQuote(effect.RegionID), sqlQuote(effect.WorkspaceID), effect.AmountMinor)
	if err := clickHouse.Exec(ctx, revenue); err != nil {
		return err
	}
	message := fmt.Sprintf(`
		INSERT INTO convero.messaging_events
		(region_id, workspace_id, event_date, occurred_at, phone_number_id, direction, event_name)
		VALUES (%s, %s, today(), now64(3), 'demo', 'inbound', 'Purchase')`,
		sqlQuote(effect.RegionID), sqlQuote(effect.WorkspaceID))
	if err := clickHouse.Exec(ctx, message); err != nil {
		return err
	}
	for _, step := range steps {
		query := fmt.Sprintf(`
			INSERT INTO convero.live_dollar_traces
			(region_id, workspace_id, event_date, trace_id, occurred_at, amount_minor, currency, source)
			VALUES (%s, %s, today(), generateUUIDv4(), now64(3), %d, 'USD', %s)`,
			sqlQuote(effect.RegionID), sqlQuote(effect.WorkspaceID), effect.AmountMinor, sqlQuote(step))
		if strings.HasPrefix(step, "CAPI HTTP") {
			query = fmt.Sprintf(`
				INSERT INTO convero.live_dollar_traces
				(region_id, workspace_id, event_date, trace_id, occurred_at, amount_minor, currency, source, http_status, emq)
				VALUES (%s, %s, today(), generateUUIDv4(), now64(3), %d, 'USD', %s, %d, %f)`,
				sqlQuote(effect.RegionID), sqlQuote(effect.WorkspaceID), effect.AmountMinor, sqlQuote(step), status, emq)
		}
		if err := clickHouse.Exec(ctx, query); err != nil {
			return err
		}
	}
	return nil
}

func capiResult(ctx context.Context, eventID, workspaceID string, amount int) (int, float64) {
	base := os.Getenv("META_GRAPH_BASE_URL")
	if base == "" {
		return 0, 0
	}
	body, err := json.Marshal(map[string]any{
		"event_name": "Purchase", "event_id": eventID, "workspace_id": workspaceID, "value": amount,
	})
	if err != nil {
		return 0, 0
	}
	result, err := (&meta.GraphClient{BaseURL: base, Token: os.Getenv("META_ACCESS_TOKEN")}).Dispatch(ctx, envOr("META_DATASET_ID", "demo"), body)
	if err != nil && result.Status == 0 {
		return 0, 0
	}
	return result.Status, result.EMQ
}

func insertLeak(ctx context.Context, clickHouse attribution.Client, effect pipeline.Effect) error {
	query := fmt.Sprintf(`
		INSERT INTO convero.sales_leakage_metrics
		(region_id, workspace_id, event_date, hour, ignored_count, hitl_count, dispatched_count, ignored_amount_minor)
		VALUES (%s, %s, today(), toStartOfHour(now()), 1, 0, 0, %d)`,
		sqlQuote(effect.RegionID), sqlQuote(effect.WorkspaceID), effect.AmountMinor)
	return clickHouse.Exec(ctx, query)
}

func applyDecision(ctx context.Context, db *sql.DB, clickHouse attribution.Client, decision workflows.Approval) error {
	status := "rejected"
	disposition := "rejected"
	if decision.Decision == "approve" {
		status = "approved"
		disposition = "accepted"
	}
	if decision.WorkspaceID != "" {
		_, _ = db.ExecContext(ctx, `UPDATE approval_queue SET status = $2 WHERE workspace_id = $1 AND status = 'pending'`, decision.WorkspaceID, status)
		eventID := decision.EventID
		if eventID == "" {
			eventID = "hitl"
		}
		_ = capi.NewPostgresLedger(db).Commit(ctx, capi.Event{
			WorkspaceID: decision.WorkspaceID,
			RegionID:    envOr("REGION_ID", decision.RegionID),
			DatasetID:   envOr("META_DATASET_ID", "demo"),
			EventID:     eventID,
			Channel:     "whatsapp",
			EventTime:   time.Now().UTC(),
		}, disposition)
	}
	if decision.Decision == "approve" && clickHouse.BaseURL != "" {
		status, emq := capiResult(ctx, decision.EventID, decision.WorkspaceID, 0)
		query := fmt.Sprintf(`
			INSERT INTO convero.live_dollar_traces
			(region_id, workspace_id, event_date, trace_id, occurred_at, amount_minor, currency, source, http_status, emq)
			VALUES (%s, %s, today(), generateUUIDv4(), now64(3), 0, 'USD', %s, %d, %f)`,
			sqlQuote(envOr("REGION_ID", decision.RegionID)), sqlQuote(decision.WorkspaceID), sqlQuote(fmt.Sprintf("CAPI HTTP %d", status)), status, emq)
		_ = clickHouse.Exec(ctx, query)
	}
	if os.Getenv("KAFKA_HTTP_URL") == "" {
		return nil
	}
	return pipeline.Produce(ctx, os.Getenv("KAFKA_HTTP_URL"), "capi.dispatch.queue", envOr("META_DATASET_ID", "demo"), map[string]any{
		"decision": decision.Decision, "event_id": decision.EventID, "workspace_id": decision.WorkspaceID,
	})
}

func queueItems(db *sql.DB) func(string) ([]surface.QueueItem, error) {
	return func(workspaceID string) ([]surface.QueueItem, error) {
		rows, err := db.QueryContext(context.Background(), `
			SELECT workflow_id, confidence
			FROM approval_queue
			WHERE workspace_id = $1 AND status = 'pending'
			ORDER BY created_at`, workspaceID)
		if err != nil {
			return nil, err
		}
		defer func() { _ = rows.Close() }()
		var items []surface.QueueItem
		for rows.Next() {
			var item surface.QueueItem
			if err = rows.Scan(&item.WorkflowID, &item.Confidence); err != nil {
				return nil, err
			}
			item.ID = item.WorkflowID
			items = append(items, item)
		}
		return items, rows.Err()
	}
}

func sqlQuote(value string) string {
	out := "'"
	for _, char := range value {
		if char == '\'' {
			out += "''"
		} else {
			out += string(char)
		}
	}
	return out + "'"
}
