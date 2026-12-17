import { env } from "../../../lib/env"
import { useFixture } from "../../../lib/production"
import { readSession } from "../../../lib/session"

export async function POST(request: Request) {
  const session = await readSession()
  if (!session) return Response.json({ error: "auth" }, { status: 401 })
  const body = (await request.json()) as { decision?: string; confidence?: number; workflow_id?: string }
  if (body.decision !== "approve" && body.decision !== "reject") {
    return Response.json({ error: "decision" }, { status: 400 })
  }
  const confidence = Number(body.confidence)
  if (!(confidence >= 0.65 && confidence <= 0.93)) {
    return Response.json({ error: "confidence" }, { status: 400 })
  }
  const platform = env("PLATFORM_URL")
  if (!useFixture() && platform) {
    const forwarded = await fetch(`${platform}/hitl`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ ...body, workspace_id: session.workspaceId, region_id: session.regionId }),
    })
    const payload = (await forwarded.json()) as { workflow?: string; signal?: string; decision?: string; error?: string }
    return Response.json(payload, { status: forwarded.status })
  }
  if (!useFixture()) {
    return Response.json({ error: "platform" }, { status: 503 })
  }
  return Response.json({
    workflow: "HumanApprovalWorkflow",
    signal: "human_approval",
    decision: body.decision,
    confidence,
    workspace_id: session.workspaceId,
  })
}
