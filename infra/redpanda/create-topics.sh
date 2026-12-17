#!/bin/sh
# Create the six cell topics. Record keys are applied by producers, not by the broker.
set -eu
BROKERS="${REDPANDA_BROKERS:-redpanda:9092}"

create_topic() {
  name="$1"
  retention_ms="$2"
  rpk topic create "$name" \
    --brokers "$BROKERS" \
    --partitions 3 \
    --replicas 1 \
    --topic-config "retention.ms=${retention_ms}"
}

# meta.webhooks.raw key phone_number_id retention 30d
create_topic meta.webhooks.raw 2592000000
# coexistence.history.sync key workspace_id retention 14d
create_topic coexistence.history.sync 1209600000
# web.bridge.events key session_hash retention 14d
create_topic web.bridge.events 1209600000
# revenue.signals.detected key workspace_id retention 30d
create_topic revenue.signals.detected 2592000000
# capi.dispatch.queue key dataset_id retention 7d
create_topic capi.dispatch.queue 604800000
# capi.dispatch.dlq key dataset_id retention 14d
create_topic capi.dispatch.dlq 1209600000
