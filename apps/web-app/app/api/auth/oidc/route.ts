import { env } from "../../../../lib/env"
import { oidcRefusal } from "../../../../lib/invites"

export async function POST() {
  const refusal = oidcRefusal(env("OIDC_ISSUER"), env("OIDC_CLIENT_ID"), env("OIDC_CLIENT_SECRET"), false)
  if (refusal !== "") {
    return Response.json({ error: refusal }, { status: refusal === "config" ? 503 : 403 })
  }
  return Response.json({ error: "invite" }, { status: 403 })
}
