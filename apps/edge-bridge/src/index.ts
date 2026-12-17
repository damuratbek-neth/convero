import { parseClicks, readCookie, refToken, sessionCookie } from "./capture.ts"
import { MemoryPublisher, type BridgeEvent, type Publisher } from "./publisher.ts"
import { SessionWindow } from "./session.ts"
import { TAG_JS } from "./tag.ts"

export { SessionWindow }

type Region = "us-east" | "eu-central" | "me-central"

export interface Env {
  SESSIONS: DurableObjectNamespace
  REGION_ID?: string
}

function regionOf(value: string | undefined): Region | null {
  if (value === "us-east" || value === "eu-central" || value === "me-central") return value
  return null
}

export async function handleRequest(request: Request, regionId: string, publisher: Publisher, now: number): Promise<Response> {
  const region = regionOf(regionId)
  const url = new URL(request.url)
  if (request.method === "GET" && url.pathname === "/health") {
    return Response.json({ status: "ok", service: "edge-bridge" })
  }
  if (request.method === "GET" && (url.pathname === "/t.js" || url.pathname === "/")) {
    return new Response(TAG_JS, {
      headers: { "content-type": "text/javascript; charset=utf-8", "cache-control": "public, max-age=300" },
    })
  }
  if (!region) return new Response("region", { status: 400 })
  if (request.method !== "POST" || url.pathname !== "/collect") {
    return new Response("not found", { status: 404 })
  }
  const raw = await request.json()
  const clicks: Record<string, string> = {}
  if (raw && typeof raw === "object") {
    for (const [key, value] of Object.entries(raw)) {
      if (typeof value !== "string") continue
      if (key === "_fbp" || key === "_fbc" || key.startsWith("utm_") || ["fbclid", "gclid", "gbraid", "wbraid", "ttclid"].includes(key)) {
        clicks[key] = value
      }
    }
  }
  const headerCookies = request.headers.get("cookie") ?? ""
  const fbp = readCookie(headerCookies, "_fbp")
  const fbc = readCookie(headerCookies, "_fbc")
  if (fbp) clicks._fbp = fbp
  if (fbc) clicks._fbc = fbc
  const clientIp = request.headers.get("cf-connecting-ip") ?? request.headers.get("x-forwarded-for") ?? ""
  const userAgent = request.headers.get("user-agent") ?? ""
  const seed = `${clicks.gclid ?? ""}|${clicks.gbraid ?? ""}|${clicks.wbraid ?? ""}|${clicks.fbclid ?? ""}|${clientIp}`
  const ref = refToken(seed || "anonymous")
  const event: BridgeEvent = {
    topic: "web.bridge.events",
    region_id: region,
    session_hash: ref,
    record_key: ref,
    ref,
    clicks,
    client_ip: clientIp,
    user_agent: userAgent,
  }
  await publisher.publish(event)
  return new Response(JSON.stringify({ ref, at: now }), {
    headers: {
      "content-type": "application/json",
      "set-cookie": sessionCookie(JSON.stringify({ ref, clicks, client_ip: clientIp, user_agent: userAgent })),
    },
  })
}

export function clicksFromQuery(query: string): Record<string, string> {
  return parseClicks(query)
}

export default {
  async fetch(request: Request, env: Env): Promise<Response> {
    const url = new URL(request.url)
    if (request.method === "GET" && url.pathname === "/health") {
      return Response.json({ status: "ok", service: "edge-bridge" })
    }
    const id = env.SESSIONS.idFromName(request.headers.get("cf-connecting-ip") ?? "anon")
    const stub = env.SESSIONS.get(id)
    await stub.fetch("https://session/touch", { method: "POST", body: request.url })
    return handleRequest(request, env.REGION_ID ?? "us-east", new MemoryPublisher(), Date.now())
  },
}
