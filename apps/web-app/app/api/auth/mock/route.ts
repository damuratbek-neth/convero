import { env } from "../../../../lib/env"
import { isProductionLock } from "../../../../lib/production"
import { encodeSession, mockSession, sessionCookieHeader } from "../../../../lib/session"

export async function POST(request: Request) {
  if (isProductionLock() || env("AUTH_PROVIDER") !== "mock") {
    return Response.json({ error: "mock provider is off" }, { status: 403 })
  }
  const form = await request.formData()
  const session = mockSession(form.get("passkey") === "1")
  const headers = new Headers()
  headers.append("set-cookie", sessionCookieHeader(encodeSession(session), request.url.startsWith("https:")))
  headers.set("location", "/app/xray")
  return new Response(null, { status: 303, headers })
}
