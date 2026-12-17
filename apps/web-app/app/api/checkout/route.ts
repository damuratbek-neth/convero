import { createHmac } from "node:crypto"
import { env } from "../../../lib/env"
import { openCheckout } from "../../../lib/paddle"
import { useFixture } from "../../../lib/production"
import { readSession } from "../../../lib/session"

export async function POST(request: Request) {
  const session = await readSession()
  if (!session) return Response.json({ error: "auth" }, { status: 401 })
  const body = (await request.json()) as { priceId?: string; method?: string }
  if (!useFixture() && env("INGEST_URL") && env("PADDLE_WEBHOOK_SECRET") && env("PLATFORM_URL")) {
    const payload = JSON.stringify({
      event_id: `evt-${body.priceId}-${body.method}`,
      event_type: "subscription.created",
      data: {
        id: `sub-${session.workspaceId}`,
        status: "active",
        items: [{ price: { unit_price: { amount: "4900" } } }],
        custom_data: { workspace_id: session.workspaceId, region_id: session.regionId },
      },
    })
    const stamp = Math.floor(Date.now() / 1000).toString()
    const signature = createHmac("sha256", env("PADDLE_WEBHOOK_SECRET")).update(`${stamp}:${payload}`).digest("hex")
    const sent = await fetch(`${env("INGEST_URL")}/webhooks/paddle`, {
      method: "POST",
      headers: {
        "content-type": "application/json",
        "paddle-signature": `ts=${stamp};h1=${signature}`,
        "x-workspace-id": session.workspaceId,
      },
      body: payload,
    })
    if (!sent.ok) return Response.json({ error: "webhook" }, { status: 502 })
    const quota = await fetch(`${env("PLATFORM_URL")}/billing/quota?workspace_id=${session.workspaceId}`)
    if (!quota.ok) return Response.json({ error: "quota" }, { status: 502 })
    const live = (await quota.json()) as { WorkspaceQuota: number; ConversationQuota: number }
    return Response.json({
      message: `${body.method} updated the live quota to ${live.WorkspaceQuota} workspace and ${live.ConversationQuota} attributed conversations.`,
      workspace_id: session.workspaceId,
    })
  }
  const result = openCheckout({ priceId: body.priceId ?? "", method: body.method ?? "" })
  if (!result.ok) return Response.json({ error: result.error }, { status: 400 })
  return Response.json({
    message: `Sandbox checkout accepted for ${result.label}. ${result.tier}: ${result.workspaceQuota} workspace and ${result.conversationQuota} attributed conversations.`,
    workspace_id: session.workspaceId,
    workspace_quota: result.workspaceQuota,
    conversation_quota: result.conversationQuota,
  })
}
