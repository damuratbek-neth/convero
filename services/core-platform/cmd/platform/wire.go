package main

import (
	"context"
	"database/sql"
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
	if effect.Dispatch && capi.HoldAutoDispatch(payingAccounts(ctx, db)) {
		effect.Hitl = true
		effect.Dispatch = false
		if effect.Confidence < 0.65 {
			effect.Confidence = 0.65
		}
	}
	if effect.Hitl && temporalClient != nil {
		workflowID := "hitl-" + effect.EventID
		_, err := temporalClient.ExecuteWorkflow(ctx, temporal.StartWorkflowOptions{ID: workflowID, TaskQueue: taskQueue}, workflows.HumanApprovalWorkflow)
		if err != nil {
			return err
		}
		return withWorkspace(ctx, db, effect.WorkspaceID, func(tx *sql.Tx) error {
			_, err = tx.ExecContext(ctx, `
				INSERT INTO approval_queue (workspace_id, region_id, workflow_id, event_id, confidence)
				VALUES ($1, $2, $3, $4, $5)
				ON CONFLICT (workflow_id) DO NOTHING`,
				effect.WorkspaceID, effect.RegionID, workflowID, effect.EventID, effect.Confidence)
			return err
		})
	}
	if effect.Dispatch {
		status, emq, err := dispatchApproved(ctx, workflows.Approval{
			Decision: "approve", WorkspaceID: effect.WorkspaceID, RegionID: effect.RegionID,
			EventID: effect.EventID, Confidence: effect.Confidence,
		})
		if err != nil {
			return err
		}
		return writeTrace(ctx, clickHouse, effect, status, emq)
	}
	return nil
}

func payingAccounts(ctx context.Context, db *sql.DB) int {
	if db == nil {
		return 0
	}
	var count int
	if err := db.QueryRowContext(ctx, "SELECT app.paying_account_count()").Scan(&count); err != nil {
		return 0
	}
	return count
}

func writeTrace(ctx context.Context, clickHouse attribution.Client, effect pipeline.Effect, status int, emq float64) error {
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

func dispatchApproved(ctx context.Context, decision workflows.Approval) (int, float64, error) {
	if decision.Decision != "approve" {
		return 0, 0, fmt.Errorf("approve")
	}
	eventID := decision.EventID
	if eventID == "" {
		eventID = "hitl"
	}
	dataset := decision.DatasetID
	if dataset == "" {
		dataset = envOr("META_DATASET_ID", "demo")
	}
	event := capi.Event{
		WorkspaceID: decision.WorkspaceID,
		RegionID:    envOr("REGION_ID", decision.RegionID),
		DatasetID:   dataset,
		EventID:     eventID,
		EventName:   "Purchase",
		Channel:     "messaging",
		EventTime:   time.Now().UTC(),
	}
	engine, err := capi.NewDurableEngine()
	if err != nil {
		return 0, 0, err
	}
	if raw := os.Getenv("VALKEY_URL"); raw != "" {
		if gate, gateErr := capi.NewValkeyGate(raw); gateErr == nil {
			engine.UseRateGate(gate)
		}
	}
	engine.Sender = meta.GraphSender{Client: &meta.GraphClient{
		BaseURL: os.Getenv("META_GRAPH_BASE_URL"),
		Token:   os.Getenv("META_ACCESS_TOKEN"),
	}, AmountMinor: 0}
	result, err := engine.Dispatch(ctx, event)
	if err != nil {
		if os.Getenv("KAFKA_HTTP_URL") != "" {
			_ = pipeline.Produce(ctx, os.Getenv("KAFKA_HTTP_URL"), capi.TopicDLQ, dataset, map[string]any{
				"event_id": eventID, "workspace_id": decision.WorkspaceID, "disposition": "dlq",
			})
		}
		return 0, 0, err
	}
	if result.Disposition != "accepted" {
		return 0, 0, fmt.Errorf("%s", result.Disposition)
	}
	if os.Getenv("KAFKA_HTTP_URL") != "" {
		_ = pipeline.Produce(ctx, os.Getenv("KAFKA_HTTP_URL"), capi.TopicQueue, dataset, map[string]any{
			"event_id": eventID, "workspace_id": decision.WorkspaceID, "disposition": "accepted",
		})
	}
	return 200, 0, nil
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
	if decision.Decision == "approve" {
		status = "approved"
	}
	if decision.WorkspaceID != "" {
		_ = withWorkspace(ctx, db, decision.WorkspaceID, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, `UPDATE approval_queue SET status = $2 WHERE workspace_id = $1 AND status = 'pending'`, decision.WorkspaceID, status)
			return err
		})
	}
	if decision.Decision != "approve" {
		return nil
	}
	statusCode, emq, err := dispatchApproved(ctx, decision)
	if err != nil || clickHouse.BaseURL == "" {
		return err
	}
	query := fmt.Sprintf(`
		INSERT INTO convero.live_dollar_traces
		(region_id, workspace_id, event_date, trace_id, occurred_at, amount_minor, currency, source, http_status, emq)
		VALUES (%s, %s, today(), generateUUIDv4(), now64(3), 0, 'USD', %s, %d, %f)`,
		sqlQuote(envOr("REGION_ID", decision.RegionID)), sqlQuote(decision.WorkspaceID), sqlQuote(fmt.Sprintf("CAPI HTTP %d", statusCode)), statusCode, emq)
	return clickHouse.Exec(ctx, query)
}

func withWorkspace(ctx context.Context, db *sql.DB, workspace string, fn func(*sql.Tx) error) error {
	if db == nil || workspace == "" {
		return fmt.Errorf("workspace")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.ExecContext(ctx, "SELECT set_config('app.workspace_id', $1, true)", workspace); err != nil {
		return err
	}
	if err = fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func queueItems(db *sql.DB) func(string) ([]surface.QueueItem, error) {
	return func(workspaceID string) ([]surface.QueueItem, error) {
		var items []surface.QueueItem
		err := withWorkspace(context.Background(), db, workspaceID, func(tx *sql.Tx) error {
			rows, err := tx.QueryContext(context.Background(), `
				SELECT workflow_id, confidence
				FROM approval_queue
				WHERE workspace_id = $1 AND status = 'pending'
				ORDER BY created_at`, workspaceID)
			if err != nil {
				return err
			}
			defer func() { _ = rows.Close() }()
			for rows.Next() {
				var item surface.QueueItem
				if err = rows.Scan(&item.WorkflowID, &item.Confidence); err != nil {
					return err
				}
				item.ID = item.WorkflowID
				items = append(items, item)
			}
			return rows.Err()
		})
		return items, err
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
