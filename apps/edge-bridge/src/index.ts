import { edgeCookies, fbcValue, parseClicks, readCookie, refToken } from "./capture.ts"
import { KafkaHTTPPublisher, RejectingPublisher, type BridgeEvent, type Publisher } from "./publisher.ts"
import { SessionWindow } from "./session.ts"
import { TAG_JS } from "./tag.ts"

export { SessionWindow }

type Region = "us-east" | "eu-central" | "me-central"

export interface Env {
  SESSIONS: DurableObjectNamespace
  REGION_ID?: string
  KAFKA_HTTP_URL?: string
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
    const headers = new Headers({
      "content-type": "text/javascript; charset=utf-8",
      "cache-control": "private, no-store",
    })
    const jar = request.headers.get("cookie") ?? ""
    const ip = request.headers.get("cf-connecting-ip") ?? request.headers.get("x-forwarded-for") ?? ""
    const ref = readCookie(jar, "cv_ref") || refToken(ip || "anonymous")
    const session = readCookie(jar, "cv_attr") || ref
    const fbclid = url.searchParams.get("fbclid") ?? ""
    for (const cookie of edgeCookies(session, ref, fbclid ? fbcValue(now, fbclid) : "")) {
      headers.append("set-cookie", cookie)
    }
    return new Response(TAG_JS, { headers })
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
  const fbclid = clicks.fbclid ?? ""
  const fbc = fbclid ? fbcValue(now, fbclid) : readCookie(headerCookies, "_fbc")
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
  try {
    await publisher.publish(event)
  } catch {
    return new Response("broker", { status: 503 })
  }
  const headers = new Headers({ "content-type": "application/json" })
  const session = JSON.stringify({ ref, clicks, client_ip: clientIp, user_agent: userAgent })
  for (const cookie of edgeCookies(session, ref, fbclid ? fbc : "")) {
    headers.append("set-cookie", cookie)
  }
  return new Response(JSON.stringify({ ref, at: now }), { headers })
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
    const publisher = env.KAFKA_HTTP_URL
      ? new KafkaHTTPPublisher(env.KAFKA_HTTP_URL)
      : new RejectingPublisher()
    return handleRequest(request, env.REGION_ID ?? "us-east", publisher, Date.now())
  },
}
