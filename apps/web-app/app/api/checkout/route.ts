import { openCheckout } from "../../../lib/paddle"
import { readSession } from "../../../lib/session"

export async function POST(request: Request) {
  const session = await readSession()
  if (!session) return Response.json({ error: "auth" }, { status: 401 })
  const body = (await request.json()) as { priceId?: string; method?: string }
  const result = openCheckout({ priceId: body.priceId ?? "", method: body.method ?? "" })
  if (!result.ok) return Response.json({ error: result.error }, { status: 400 })
  return Response.json({
    message: `Checkout opened for ${result.label}. A signed Paddle webhook is what writes the subscription.`,
    workspace_id: session.workspaceId,
  })
}
