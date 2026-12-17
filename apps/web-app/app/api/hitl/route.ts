import { readSession } from "../../../lib/session"

export async function POST(request: Request) {
  const session = await readSession()
  if (!session) return Response.json({ error: "auth" }, { status: 401 })
  const body = (await request.json()) as { decision?: string; confidence?: number }
  if (body.decision !== "approve" && body.decision !== "reject") {
    return Response.json({ error: "decision" }, { status: 400 })
  }
  const confidence = Number(body.confidence)
  if (!(confidence >= 0.65 && confidence <= 0.93)) {
    return Response.json({ error: "confidence" }, { status: 400 })
  }
  return Response.json({
    workflow: "HumanApprovalWorkflow",
    signal: "human_approval",
    decision: body.decision,
    confidence,
    workspace_id: session.workspaceId,
  })
}
