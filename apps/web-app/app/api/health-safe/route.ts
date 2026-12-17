import { healthCookieHeader, readHealthSafe, readSession } from "../../../lib/session"

export async function POST() {
  const session = await readSession()
  if (!session) return new Response("auth", { status: 401 })
  const headers = new Headers()
  headers.append("set-cookie", healthCookieHeader(!(await readHealthSafe())))
  headers.set("location", "/app/agency")
  return new Response(null, { status: 303, headers })
}
