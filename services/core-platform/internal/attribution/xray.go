package attribution

import (
	"context"
	"fmt"
)

type XRay struct {
	WorkspaceID         string
	SpendCents          int
	Chats               int
	ResponseSpeedMs     int
	DetectedPayments    int
	UnattributedCAPIGap int
	CtwaClid            string
}

type Querier interface {
	XRay(ctx context.Context, workspaceID string) (XRay, error)
}

type Fixture struct{}

func (Fixture) XRay(_ context.Context, workspaceID string) (XRay, error) {
	switch workspaceID {
	case "11111111-1111-1111-1111-111111111111":
		return XRay{WorkspaceID: workspaceID, SpendCents: 120000, Chats: 40, ResponseSpeedMs: 180000, DetectedPayments: 6, UnattributedCAPIGap: 2}, nil
	case "22222222-2222-2222-2222-222222222222":
		return XRay{WorkspaceID: workspaceID, SpendCents: 80000, Chats: 12, ResponseSpeedMs: 240000, DetectedPayments: 1, UnattributedCAPIGap: 5}, nil
	default:
		return XRay{}, fmt.Errorf("workspace")
	}
}
