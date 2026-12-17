export const NORTH = "11111111-1111-1111-1111-111111111111"
export const SOUTH = "22222222-2222-2222-2222-222222222222"

export type Workspace = {
  id: string
  name: string
  regionId: "us-east" | "eu-central" | "me-central"
  spendCents: number
  chats: number
  responseSpeedMs: number
  detectedPayments: number
  unattributedCapiGap: number
  creative: string
  creativeSpendCents: number
  creativeRevenueCents: number
  traceId: string
}

const workspaces: Record<string, Workspace> = {
  [NORTH]: {
    id: NORTH,
    name: "North",
    regionId: "us-east",
    spendCents: 120000,
    chats: 40,
    responseSpeedMs: 180000,
    detectedPayments: 6,
    unattributedCapiGap: 2,
    creative: "Spring",
    creativeSpendCents: 10000,
    creativeRevenueCents: 40000,
    traceId: "otel-north-1",
  },
  [SOUTH]: {
    id: SOUTH,
    name: "South",
    regionId: "eu-central",
    spendCents: 80000,
    chats: 12,
    responseSpeedMs: 240000,
    detectedPayments: 1,
    unattributedCapiGap: 5,
    creative: "Harbor",
    creativeSpendCents: 5000,
    creativeRevenueCents: 7000,
    traceId: "otel-south-1",
  },
}

export function workspace(id: string): Workspace | undefined {
  return workspaces[id]
}

export const TRACE_STEPS = [
  "Ad Creative",
  "Edge Click",
  "Chat/Receipt",
  "Confidence and AOV Gate",
  "CAPI HTTP 200",
  "EMQ",
  "OpenTelemetry trace id",
]

export const QUEUE = [
  { id: "q-072", confidence: 0.72 },
  { id: "q-088", confidence: 0.88 },
]
