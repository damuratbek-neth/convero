package mcp

import "fmt"

const (
	NorthWorkspace = "11111111-1111-1111-1111-111111111111"
	SouthWorkspace = "22222222-2222-2222-2222-222222222222"
)

var traceSteps = []string{
	"Ad Creative",
	"Edge Click",
	"Chat/Receipt",
	"Confidence and AOV Gate",
	"CAPI HTTP 200",
	"EMQ",
	"OpenTelemetry trace id",
}

type Fixture struct{}

func (Fixture) Creatives(workspaceID string) ([]Creative, error) {
	switch workspaceID {
	case NorthWorkspace:
		return []Creative{{
			Name: "Spring", SpendCents: 10000, RevenueCents: 40000,
			Note: "desk note ada@example.com +15551212000",
		}}, nil
	case SouthWorkspace:
		return []Creative{{Name: "Harbor", SpendCents: 5000, RevenueCents: 7000}}, nil
	default:
		return nil, fmt.Errorf("workspace")
	}
}

func (Fixture) Leakage(workspaceID string) (Leakage, error) {
	switch workspaceID {
	case NorthWorkspace:
		return Leakage{SpendCents: 120000, Chats: 40, ResponseSpeedMs: 180000, DetectedPayments: 6, UnattributedCAPIGap: 2}, nil
	case SouthWorkspace:
		return Leakage{SpendCents: 80000, Chats: 12, ResponseSpeedMs: 240000, DetectedPayments: 1, UnattributedCAPIGap: 5}, nil
	default:
		return Leakage{}, fmt.Errorf("workspace")
	}
}

func (Fixture) Trace(workspaceID string) (Trace, error) {
	switch workspaceID {
	case NorthWorkspace:
		return Trace{Steps: traceSteps, TraceID: "otel-north-1"}, nil
	case SouthWorkspace:
		return Trace{Steps: traceSteps, TraceID: "otel-south-1"}, nil
	default:
		return Trace{}, fmt.Errorf("workspace")
	}
}

func (Fixture) Health(workspaceID string) (Health, error) {
	switch workspaceID {
	case NorthWorkspace:
		return Health{Accepted: 3, DroppedStale: 1, HTTP200: 3}, nil
	case SouthWorkspace:
		return Health{Accepted: 1, DroppedStale: 0, HTTP200: 1}, nil
	default:
		return Health{}, fmt.Errorf("workspace")
	}
}
