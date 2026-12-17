package workflows

import (
	"errors"

	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
)

const (
	CoexistenceOnboardingWorkflow = "CoexistenceOnboardingWorkflow"
	CoexistenceHeartbeatGuardian  = "CoexistenceHeartbeatGuardian"
	WabaQualityMonitor            = "WabaQualityMonitor"
	CapiDispatchWorkflow          = "CapiDispatchWorkflow"
	HumanApprovalWorkflow         = "HumanApprovalWorkflow"
)

var ErrSkeleton = errors.New("convero: workflow skeleton has no implementation")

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
}

func coexistenceOnboarding(workflow.Context) error { return ErrSkeleton }
func coexistenceHeartbeatGuardian(workflow.Context) error {
	return ErrSkeleton
}
func wabaQualityMonitor(workflow.Context) error { return ErrSkeleton }
func capiDispatch(workflow.Context) error       { return ErrSkeleton }
func humanApproval(workflow.Context) error      { return ErrSkeleton }
