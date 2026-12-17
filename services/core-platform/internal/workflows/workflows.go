package workflows

import (
	"context"
	"errors"
	"os"
	"time"

	"convero.example/core-platform/internal/capi"
	"convero.example/core-platform/internal/meta"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
)

const (
	CoexistenceOnboardingWorkflow = "CoexistenceOnboardingWorkflow"
	CoexistenceHeartbeatGuardian  = "CoexistenceHeartbeatGuardian"
	WabaQualityMonitor            = "WabaQualityMonitor"
	CapiDispatchWorkflow          = "CapiDispatchWorkflow"
	HumanApprovalWorkflow         = "HumanApprovalWorkflow"
	Live7DayAudit                 = "Live 7-Day Audit"
	HistoryErrorAudit             = 2593109
)

func Names() []string {
	return []string{
		CoexistenceOnboardingWorkflow,
		CoexistenceHeartbeatGuardian,
		WabaQualityMonitor,
		CapiDispatchWorkflow,
		HumanApprovalWorkflow,
	}
}

func Register(w worker.Worker) {
	w.RegisterWorkflowWithOptions(coexistenceOnboarding, workflow.RegisterOptions{Name: CoexistenceOnboardingWorkflow})
	w.RegisterWorkflowWithOptions(coexistenceHeartbeatGuardian, workflow.RegisterOptions{Name: CoexistenceHeartbeatGuardian})
	w.RegisterWorkflowWithOptions(wabaQualityMonitor, workflow.RegisterOptions{Name: WabaQualityMonitor})
	w.RegisterWorkflowWithOptions(capiDispatch, workflow.RegisterOptions{Name: CapiDispatchWorkflow})
	w.RegisterWorkflowWithOptions(humanApproval, workflow.RegisterOptions{Name: HumanApprovalWorkflow})
	w.RegisterActivity(ProbeActivity)
	w.RegisterActivity(SyncActivity)
	w.RegisterActivity(HistoryActivity)
	w.RegisterActivity(MediaActivity)
	w.RegisterActivity(LastEchoActivity)
	w.RegisterActivity(AlertActivity)
	w.RegisterActivity(DispatchActivity)
	w.RegisterActivity(ApplyApprovalActivity)
}

type OnboardingInput struct {
	PhoneID string
	Started time.Time
}

type OnboardingResult struct {
	Fallback    string
	HistoryOnce bool
	MediaDays   int
}

type ProbeResult struct {
	IsOnBizApp   bool
	PlatformType string
}

func (p ProbeResult) Eligible() bool {
	return p.IsOnBizApp && p.PlatformType == "CLOUD_API"
}

type HistoryResult struct {
	ErrorCode int
}

func activityCtx(ctx workflow.Context) workflow.Context {
	return workflow.WithActivityOptions(ctx, workflow.ActivityOptions{StartToCloseTimeout: time.Minute})
}

func coexistenceOnboarding(ctx workflow.Context, in OnboardingInput) (OnboardingResult, error) {
	ctx = activityCtx(ctx)
	started := in.Started
	if started.IsZero() {
		started = workflow.Now(ctx)
	}
	if workflow.Now(ctx).Sub(started) > 24*time.Hour {
		return OnboardingResult{}, errors.New("history deadline")
	}
	var probe ProbeResult
	if err := workflow.ExecuteActivity(ctx, ProbeActivity, in.PhoneID).Get(ctx, &probe); err != nil {
		return OnboardingResult{}, err
	}
	if !probe.Eligible() {
		return OnboardingResult{}, errors.New("phone is not CLOUD_API on the business app")
	}
	if err := workflow.ExecuteActivity(ctx, SyncActivity, in.PhoneID).Get(ctx, nil); err != nil {
		return OnboardingResult{}, err
	}
	var history HistoryResult
	if err := workflow.ExecuteActivity(ctx, HistoryActivity, in.PhoneID).Get(ctx, &history); err != nil {
		return OnboardingResult{}, err
	}
	result := OnboardingResult{HistoryOnce: true, MediaDays: 14}
	if history.ErrorCode == HistoryErrorAudit {
		result.Fallback = Live7DayAudit
	}
	if err := workflow.ExecuteActivity(ctx, MediaActivity, in.PhoneID, 14).Get(ctx, nil); err != nil {
		return OnboardingResult{}, err
	}
	return result, nil
}

func ProbeActivity(context.Context, string) (ProbeResult, error) {
	return ProbeResult{}, errors.New("probe client is not configured")
}

func SyncActivity(ctx context.Context, phoneID string) error {
	return graphCall(ctx, phoneID, true)
}

func HistoryActivity(ctx context.Context, phoneID string) (HistoryResult, error) {
	if err := graphCall(ctx, phoneID, false); err != nil {
		return HistoryResult{}, err
	}
	return HistoryResult{}, nil
}

func graphCall(ctx context.Context, phoneID string, sync bool) error {
	base := os.Getenv("META_GRAPH_BASE_URL")
	if base == "" {
		return nil
	}
	client := &meta.GraphClient{BaseURL: base, Token: os.Getenv("META_ACCESS_TOKEN")}
	if sync {
		return client.SyncState(ctx, phoneID)
	}
	return client.History(ctx, phoneID)
}

func MediaActivity(context.Context, string, int) error { return nil }

type HeartbeatInput struct {
	PhoneID string
}

func coexistenceHeartbeatGuardian(ctx workflow.Context, in HeartbeatInput) error {
	ctx = activityCtx(ctx)
	var last time.Time
	if err := workflow.ExecuteActivity(ctx, LastEchoActivity, in.PhoneID).Get(ctx, &last); err != nil {
		return err
	}
	if err := workflow.Sleep(ctx, 12*24*time.Hour); err != nil {
		return err
	}
	if last.IsZero() || workflow.Now(ctx).Sub(last) >= 12*24*time.Hour {
		if err := workflow.ExecuteActivity(ctx, AlertActivity, in.PhoneID, 12).Get(ctx, nil); err != nil {
			return err
		}
	}
	if err := workflow.Sleep(ctx, 24*time.Hour); err != nil {
		return err
	}
	if last.IsZero() || workflow.Now(ctx).Sub(last) >= 13*24*time.Hour {
		return workflow.ExecuteActivity(ctx, AlertActivity, in.PhoneID, 13).Get(ctx, nil)
	}
	return nil
}

func LastEchoActivity(context.Context, string) (time.Time, error) { return time.Time{}, nil }

func AlertActivity(context.Context, string, int) error { return nil }

type QualityInput struct {
	Rating    string
	ErrorCode int
}

type QualityResult struct {
	Event   string
	Rating  string
	Flagged bool
}

func wabaQualityMonitor(_ workflow.Context, in QualityInput) (QualityResult, error) {
	switch in.Rating {
	case "GREEN", "YELLOW", "RED":
	default:
		return QualityResult{}, errors.New("rating")
	}
	return QualityResult{
		Event:   "account_update",
		Rating:  in.Rating,
		Flagged: in.ErrorCode == 131026 || in.ErrorCode == 131049,
	}, nil
}

func capiDispatch(ctx workflow.Context, event capi.Event) (capi.Result, error) {
	ctx = activityCtx(ctx)
	var result capi.Result
	err := workflow.ExecuteActivity(ctx, DispatchActivity, event).Get(ctx, &result)
	return result, err
}

func DispatchActivity(ctx context.Context, event capi.Event) (capi.Result, error) {
	engine, err := capi.NewDurableEngine()
	if err != nil {
		return capi.Result{}, err
	}
	return engine.Dispatch(ctx, event)
}

const HumanApprovalSignal = "human_approval"

type Approval struct {
	Decision    string
	Confidence  float64
	WorkspaceID string
	RegionID    string
	EventID     string
	DatasetID   string
}

var approvalApply func(context.Context, Approval) error

func SetApprovalApply(fn func(context.Context, Approval) error) {
	approvalApply = fn
}

func humanApproval(ctx workflow.Context) error {
	var decision Approval
	workflow.GetSignalChannel(ctx, HumanApprovalSignal).Receive(ctx, &decision)
	if decision.Decision != "approve" && decision.Decision != "reject" {
		return errors.New("decision")
	}
	if decision.Confidence < 0.65 || decision.Confidence > 0.93 {
		return errors.New("confidence")
	}
	ctx = activityCtx(ctx)
	return workflow.ExecuteActivity(ctx, ApplyApprovalActivity, decision).Get(ctx, nil)
}

func ApplyApprovalActivity(ctx context.Context, decision Approval) error {
	if approvalApply == nil {
		return nil
	}
	return approvalApply(ctx, decision)
}
