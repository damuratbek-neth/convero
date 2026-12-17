package workflows

import "testing"

func TestNames(t *testing.T) {
	got := Names()
	want := []string{
		"CoexistenceOnboardingWorkflow",
		"CoexistenceHeartbeatGuardian",
		"WabaQualityMonitor",
		"CapiDispatchWorkflow",
		"HumanApprovalWorkflow",
	}
	if len(got) != len(want) {
		t.Fatalf("len %d", len(got))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("index %d got %s", i, got[i])
		}
	}
}
