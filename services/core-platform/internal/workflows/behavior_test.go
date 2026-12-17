package workflows

import (
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"go.temporal.io/sdk/testsuite"
)

func TestOnboardingFallsBackOn2593109(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	env.OnActivity(ProbeActivity, mock.Anything, "1555").Return(ProbeResult{IsOnBizApp: true, PlatformType: "CLOUD_API"}, nil)
	env.OnActivity(SyncActivity, mock.Anything, "1555").Return(nil)
	env.OnActivity(HistoryActivity, mock.Anything, "1555").Return(HistoryResult{ErrorCode: HistoryErrorAudit}, nil)
	env.OnActivity(MediaActivity, mock.Anything, "1555", 14).Return(nil)
	env.ExecuteWorkflow(coexistenceOnboarding, OnboardingInput{PhoneID: "1555"})
	if err := env.GetWorkflowError(); err != nil {
		t.Fatal(err)
	}
	var result OnboardingResult
	if err := env.GetWorkflowResult(&result); err != nil {
		t.Fatal(err)
	}
	if result.Fallback != Live7DayAudit || !result.HistoryOnce || result.MediaDays != 14 {
		t.Fatalf("%+v", result)
	}
	env.AssertExpectations(t)
}

func TestHeartbeatAlertsOnDay12And13(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	env.OnActivity(LastEchoActivity, mock.Anything, "1555").Return(time.Time{}, nil)
	env.OnActivity(AlertActivity, mock.Anything, "1555", 12).Return(nil)
	env.OnActivity(AlertActivity, mock.Anything, "1555", 13).Return(nil)
	env.ExecuteWorkflow(coexistenceHeartbeatGuardian, HeartbeatInput{PhoneID: "1555"})
	if err := env.GetWorkflowError(); err != nil {
		t.Fatal(err)
	}
	env.AssertExpectations(t)
}

func TestHumanApprovalSignal(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	env.OnActivity(ApplyApprovalActivity, mock.Anything, mock.Anything).Return(nil)
	env.RegisterDelayedCallback(func() {
		env.SignalWorkflow(HumanApprovalSignal, Approval{Decision: "approve", Confidence: 0.72})
	}, time.Millisecond)
	env.ExecuteWorkflow(humanApproval)
	if err := env.GetWorkflowError(); err != nil {
		t.Fatal(err)
	}
	rejected := suite.NewTestWorkflowEnvironment()
	rejected.RegisterDelayedCallback(func() {
		rejected.SignalWorkflow(HumanApprovalSignal, Approval{Decision: "reject", Confidence: 0.2})
	}, time.Millisecond)
	rejected.ExecuteWorkflow(humanApproval)
	if err := rejected.GetWorkflowError(); err == nil {
		t.Fatal("low confidence")
	}
}

func TestQualityRatings(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	for _, rating := range []string{"GREEN", "YELLOW", "RED"} {
		env := suite.NewTestWorkflowEnvironment()
		env.ExecuteWorkflow(wabaQualityMonitor, QualityInput{Rating: rating, ErrorCode: 131049})
		if err := env.GetWorkflowError(); err != nil {
			t.Fatal(err)
		}
		var result QualityResult
		if err := env.GetWorkflowResult(&result); err != nil {
			t.Fatal(err)
		}
		if result.Rating != rating || !result.Flagged || result.Event != "account_update" {
			t.Fatalf("%+v", result)
		}
	}
	env := suite.NewTestWorkflowEnvironment()
	env.ExecuteWorkflow(wabaQualityMonitor, QualityInput{Rating: "GREEN", ErrorCode: 131026})
	var flagged QualityResult
	if err := env.GetWorkflowResult(&flagged); err != nil || !flagged.Flagged {
		t.Fatal(err)
	}
}
