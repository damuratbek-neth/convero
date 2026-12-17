import { workspace } from "../../../lib/fixture"
import { encodeSession, readSession, requestIsSecure, sessionCookieHeader } from "../../../lib/session"

export async function POST(request: Request) {
  const session = await readSession()
  const form = await request.formData()
  const workspaceId = String(form.get("workspaceId") ?? "")
  const row = workspace(workspaceId)
  if (!session || !row || !session.membership.includes(workspaceId)) {
    return new Response("workspace", { status: 403 })
  }
  session.workspaceId = workspaceId
  session.regionId = row.regionId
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
