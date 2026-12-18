import { isProductionLock } from "../../../lib/production"
import { readSession, requestIsSecure } from "../../../lib/session"
import { encodeSession, sessionCookieHeader, switchedSession } from "../../../lib/session-cookie"

export async function POST(request: Request) {
  const session = await readSession()
  const form = await request.formData()
  const workspaceId = String(form.get("workspaceId") ?? "")
  if (!session) return new Response("workspace", { status: 403 })
  const nextSession = switchedSession(session, workspaceId, isProductionLock())
  if (!nextSession) return new Response("workspace", { status: 403 })
  session.workspaceId = nextSession.workspaceId
  session.regionId = nextSession.regionId
  const headers = new Headers()
  headers.append("set-cookie", sessionCookieHeader(encodeSession(session), requestIsSecure(request)))
  const referer = request.headers.get("referer") ?? ""
  let next = "/app/xray"
  try {
    const path = new URL(referer).pathname
    if (path.startsWith("/app")) next = path
  } catch {
    next = "/app/xray"
  }
  headers.set("location", next)
  return new Response(null, { status: 303, headers })
}
