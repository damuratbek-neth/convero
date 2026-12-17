package mcp

import (
	"context"

	"convero.example/core-platform/internal/attribution"
)

type ClickHouse struct {
	Client attribution.Client
	Region string
}

func NewClickHouse(client attribution.Client, region string) ClickHouse {
	if region == "" {
		region = "us-east"
	}
	return ClickHouse{Client: client, Region: region}
}

func (c ClickHouse) Creatives(workspaceID string) ([]Creative, error) {
	name, spend, revenue, err := c.Client.Creative(context.Background(), workspaceID, c.Region)
	if err != nil {
		return nil, err
	}
	if name == "" {
		return []Creative{}, nil
	}
	return []Creative{{Name: name, SpendCents: spend, RevenueCents: revenue}}, nil
}

func (c ClickHouse) Leakage(workspaceID string) (Leakage, error) {
	row, err := c.Client.XRay(context.Background(), workspaceID, c.Region)
	if err != nil {
		return Leakage{}, err
	}
	return Leakage{
		SpendCents: row.SpendCents,
		Chats:      row.Chats,
		CtwaClid:   "",
	}, nil
}

func (c ClickHouse) Trace(workspaceID string) (Trace, error) {
	steps, traceID, err := c.Client.Trace(context.Background(), workspaceID, c.Region)
	if err != nil {
		return Trace{}, err
	}
	return Trace{Steps: steps, TraceID: traceID}, nil
}

func (c ClickHouse) Health(workspaceID string) (Health, error) {
	accepted, err := c.Client.Health(context.Background(), workspaceID, c.Region)
	if err != nil {
		return Health{}, err
	}
	return Health{Accepted: accepted, HTTP200: accepted}, nil
}
