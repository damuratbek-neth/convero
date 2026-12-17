-- Analytics tables only. Genesis does not load rows and does not apply the cascade.
CREATE DATABASE IF NOT EXISTS convero;

CREATE TABLE IF NOT EXISTS convero.ad_spend_hourly
(
    region_id LowCardinality(String),
    workspace_id UUID,
    event_date Date,
    hour DateTime('UTC'),
    ad_account_id String,
    campaign_id String,
    spend_minor Int64,
    impressions UInt64,
    clicks UInt64,
    CONSTRAINT region_ok CHECK region_id IN ('us-east', 'eu-central', 'me-central')
)
ENGINE = MergeTree
PARTITION BY (region_id, toYYYYMM(event_date))
ORDER BY (region_id, workspace_id, hour, ad_account_id, campaign_id);

CREATE TABLE IF NOT EXISTS convero.messaging_events
(
    region_id LowCardinality(String),
    workspace_id UUID,
    event_date Date,
    occurred_at DateTime64(3, 'UTC'),
    phone_number_id String,
    direction LowCardinality(String),
    event_name LowCardinality(String),
    CONSTRAINT region_ok CHECK region_id IN ('us-east', 'eu-central', 'me-central'),
    CONSTRAINT direction_ok CHECK direction IN ('inbound', 'outbound')
)
ENGINE = MergeTree
PARTITION BY (region_id, toYYYYMM(event_date))
ORDER BY (region_id, workspace_id, occurred_at, phone_number_id);

CREATE TABLE IF NOT EXISTS convero.attributed_revenue
(
    region_id LowCardinality(String),
    workspace_id UUID,
    event_date Date,
    revenue_event_id UUID,
    amount_minor Int64,
    currency FixedString(3),
    click_id_kind LowCardinality(String),
    CONSTRAINT region_ok CHECK region_id IN ('us-east', 'eu-central', 'me-central'),
    CONSTRAINT click_kind_ok CHECK click_id_kind IN ('gclid', 'gbraid', 'wbraid', 'ttclid', 'none')
)
ENGINE = MergeTree
PARTITION BY (region_id, toYYYYMM(event_date))
ORDER BY (region_id, workspace_id, event_date, revenue_event_id);

CREATE TABLE IF NOT EXISTS convero.sales_leakage_metrics
(
    region_id LowCardinality(String),
    workspace_id UUID,
    event_date Date,
    hour DateTime('UTC'),
    ignored_count UInt64,
    hitl_count UInt64,
    dispatched_count UInt64,
    ignored_amount_minor Int64,
    CONSTRAINT region_ok CHECK region_id IN ('us-east', 'eu-central', 'me-central')
)
ENGINE = MergeTree
PARTITION BY (region_id, toYYYYMM(event_date))
ORDER BY (region_id, workspace_id, hour);

CREATE TABLE IF NOT EXISTS convero.live_dollar_traces
(
    region_id LowCardinality(String),
    workspace_id UUID,
    event_date Date,
    trace_id UUID,
    occurred_at DateTime64(3, 'UTC'),
    amount_minor Int64,
    currency FixedString(3),
    source LowCardinality(String),
    CONSTRAINT region_ok CHECK region_id IN ('us-east', 'eu-central', 'me-central')
)
ENGINE = MergeTree
PARTITION BY (region_id, toYYYYMM(event_date))
ORDER BY (region_id, workspace_id, occurred_at, trace_id);
