package billing

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
)

var allowedEvents = map[string]struct{}{
	"subscription.created":  {},
	"subscription.updated":  {},
	"subscription.canceled": {},
	"subscription.past_due": {},
	"transaction.completed": {},
}

type Subscription struct {
	WorkspaceID       string
	RegionID          string
	ProviderID        string
	TierCents         int
	Status            string
	WorkspaceQuota    int
	ConversationQuota int
}

type Result struct {
	Duplicate         bool   `json:"duplicate"`
	EventType         string `json:"event_type"`
	WorkspaceID       string `json:"workspace_id"`
	Status            string `json:"status"`
	TierCents         int    `json:"tier_cents"`
	WorkspaceQuota    int    `json:"workspace_quota"`
	ConversationQuota int    `json:"conversation_quota"`
}

type Store interface {
	Load(ctx context.Context, providerID string) (Subscription, bool, error)
	Quota(ctx context.Context, workspaceID string) (Subscription, bool, error)
	Apply(ctx context.Context, eventID, eventType string, sub Subscription) (bool, error)
}

type eventBody struct {
	EventID   string `json:"event_id"`
	EventType string `json:"event_type"`
	Data      struct {
		ID     string `json:"id"`
		Status string `json:"status"`
		Items  []struct {
			Price struct {
				UnitPrice struct {
					Amount string `json:"amount"`
				} `json:"unit_price"`
			} `json:"price"`
		} `json:"items"`
		CustomData struct {
			WorkspaceID string `json:"workspace_id"`
			RegionID    string `json:"region_id"`
		} `json:"custom_data"`
	} `json:"data"`
}

func Reconcile(ctx context.Context, store Store, body []byte) (Result, error) {
	var parsed eventBody
	if err := json.Unmarshal(body, &parsed); err != nil {
		return Result{}, err
	}
	if _, ok := allowedEvents[parsed.EventType]; !ok || parsed.EventID == "" || parsed.Data.ID == "" {
		return Result{}, errors.New("paddle event")
	}
	if parsed.Data.CustomData.WorkspaceID == "" || parsed.Data.CustomData.RegionID == "" {
		return Result{}, errors.New("workspace")
	}
	tier := 0
	if len(parsed.Data.Items) > 0 && parsed.Data.Items[0].Price.UnitPrice.Amount != "" {
		amount, err := strconv.Atoi(parsed.Data.Items[0].Price.UnitPrice.Amount)
		if err != nil {
			return Result{}, err
		}
		tier = amount
	}
	sub := Subscription{
		WorkspaceID: parsed.Data.CustomData.WorkspaceID,
		RegionID:    parsed.Data.CustomData.RegionID,
		ProviderID:  parsed.Data.ID,
		TierCents:   tier,
		Status:      statusFor(parsed.EventType, parsed.Data.Status),
	}
	if sub.TierCents == 0 {
		prev, ok, err := store.Load(ctx, sub.ProviderID)
		if err != nil {
			return Result{}, err
		}
		if !ok {
			return Result{}, errors.New("tier")
		}
		sub.TierCents = prev.TierCents
	}
	workspaces, conversations, err := Quota(sub.TierCents)
	if err != nil {
		return Result{}, err
	}
	sub.WorkspaceQuota = workspaces
	sub.ConversationQuota = conversations
	duplicate, err := store.Apply(ctx, parsed.EventID, parsed.EventType, sub)
	if err != nil {
		return Result{}, err
	}
	if duplicate {
		stored, ok, loadErr := store.Load(ctx, sub.ProviderID)
		if loadErr != nil {
			return Result{}, loadErr
		}
		if ok {
			sub = stored
		}
	}
	return Result{
		Duplicate:         duplicate,
		EventType:         parsed.EventType,
		WorkspaceID:       sub.WorkspaceID,
		Status:            sub.Status,
		TierCents:         sub.TierCents,
		WorkspaceQuota:    sub.WorkspaceQuota,
		ConversationQuota: sub.ConversationQuota,
	}, nil
}

func statusFor(eventType, payloadStatus string) string {
	switch eventType {
	case "subscription.canceled":
		return "canceled"
	case "subscription.past_due":
		return "past_due"
	case "subscription.updated":
		if payloadStatus == "active" || payloadStatus == "past_due" || payloadStatus == "canceled" {
			return payloadStatus
		}
		return "active"
	default:
		return "active"
	}
}
