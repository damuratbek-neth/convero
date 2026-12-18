import assert from "node:assert/strict"
import { readFileSync } from "node:fs"
import test from "node:test"
import { gzipSync } from "node:zlib"
import { fallbackMatch, fbcValue, injectRef, parseClicks, refCookie, refToken, sessionCookie, type Fingerprint } from "../src/capture.ts"
import { createHash } from "node:crypto"
import { handleRequest } from "../src/index.ts"
import { KafkaHTTPPublisher, MemoryPublisher, RejectingPublisher } from "../src/publisher.ts"
import { TAG_JS } from "../src/tag.ts"

const cases = JSON.parse(
  readFileSync(new URL("../../../evals/golden_harness/behavior_cases.json", import.meta.url), "utf8"),
) as { cases: Array<Record<string, unknown>> }

test("tag stays under 3KB gzipped and is served for the CNAME", async () => {
  const size = gzipSync(Buffer.from(TAG_JS)).length
  assert.ok(size < 3072, `gzipped tag is ${size}`)
  const publisher = new MemoryPublisher()
  const response = await handleRequest(new Request("https://t.brand.com/t.js"), "us-east", publisher, 1)
  assert.equal(await response.text(), TAG_JS)
  assert.equal(publisher.events.length, 0)
})

test("collect stores HttpOnly cookie, region, and case-sensitive clicks", async () => {
  const publisher = new MemoryPublisher()
  const response = await handleRequest(
    new Request("https://t.brand.com/collect", {
      method: "POST",
      headers: {
        "content-type": "application/json",
        cookie: "_fbp=fbp1; _fbc=fbc1",
        "cf-connecting-ip": "203.0.113.8",
        "user-agent": "TestAgent",
      },
      body: JSON.stringify({ gclid: "abc", GCLID: "NO", utm_source: "ads" }),
    }),
    "eu-central",
    publisher,
    50,
  )
  assert.equal(response.status, 200)
  const cookie = response.headers.get("set-cookie") ?? ""
  assert.match(cookie, /HttpOnly/)
  assert.equal(publisher.events.length, 1)
  const event = publisher.events[0]
  assert.equal(event?.topic, "web.bridge.events")
  assert.equal(event?.region_id, "eu-central")
  assert.equal(event?.client_ip, "203.0.113.8")
  assert.equal(event?.user_agent, "TestAgent")
  assert.equal(event?.clicks.gclid, "abc")
  assert.equal(event?.clicks.GCLID, undefined)
  assert.equal(event?.clicks._fbp, "fbp1")
  assert.equal(event?.record_key, event?.ref)
})

test("golden edge vectors match the worker helpers", () => {
  for (const item of cases.cases) {
    if (item.type !== "edge") continue
    if (item.op === "clicks") {
      assert.deepEqual(parseClicks(String(item.query)), item.expect)
    }
    if (item.op === "ref") {
      assert.equal(refToken(String(item.seed)), item.expect)
    }
    if (item.op === "fallback") {
      const saved = item.saved as Fingerprint
      const seen = item.seen as Fingerprint
      assert.equal(fallbackMatch(saved, seen), item.expect)
    }
  }
})

test("ref is injected only into wa.me and ig.me", () => {
  const token = refToken("session-1")
  const wa = new URL(injectRef("https://wa.me/15551212?text=Hello", token))
  assert.equal(wa.searchParams.get("text"), "Hello [Ref: #PQWW]")
  const ig = new URL(injectRef("https://ig.me/m/shop", token))
  assert.equal(ig.searchParams.get("text"), "[Ref: #PQWW]")
  assert.equal(injectRef("https://example.com/path", token), "https://example.com/path")
  assert.equal(injectRef(wa.toString(), token), wa.toString())
})

test("served tag delegates clicks, preserves text, and does not write cookies", () => {
  assert.doesNotMatch(TAG_JS, /document\.cookie\s*=/)
  assert.match(TAG_JS, /document\.addEventListener\("click"/)
  assert.match(TAG_JS, /closest\("a"\)/)
  assert.match(TAG_JS, /,true\);/)
  assert.match(TAG_JS, /new URLSearchParams\(location\.search\)/)
  assert.match(TAG_JS, /searchParams\.get\("text"\)/)
  assert.match(TAG_JS, /searchParams\.set\("text"/)
  assert.match(TAG_JS, /navigator\.sendBeacon/)
  assert.match(TAG_JS, /keepalive:true/)
  assert.match(TAG_JS, /cookie\("cv_ref"\)/)
  assert.doesNotMatch(TAG_JS, /querySelectorAll\("a"\)/)
})

test("worker Set-Cookie is HttpOnly and _fbc is fb.1.epoch.fbclid", async () => {
  const publisher = new MemoryPublisher()
  const script = await handleRequest(
    new Request("https://t.brand.com/t.js?fbclid=IwAR", { headers: { "cf-connecting-ip": "203.0.113.9" } }),
    "us-east",
    publisher,
    50,
  )
  const scriptCookies = script.headers.getSetCookie()
  const attr = scriptCookies.find((cookie) => cookie.startsWith("cv_attr=")) ?? ""
  const ref = scriptCookies.find((cookie) => cookie.startsWith("cv_ref=")) ?? ""
  const fbc = scriptCookies.find((cookie) => cookie.startsWith("_fbc=")) ?? ""
  assert.match(attr, /HttpOnly/)
  assert.equal(attr, sessionCookie(refToken("203.0.113.9")))
  assert.doesNotMatch(ref, /HttpOnly/)
  assert.equal(ref, refCookie(refToken("203.0.113.9")))
  assert.equal(fbcValue(50, "IwAR"), "fb.1.50.IwAR")
  assert.match(fbc, /_fbc=fb\.1\.50\.IwAR/)
  assert.match(fbc, /HttpOnly/)
  assert.equal(publisher.events.length, 0)

  const collect = await handleRequest(
    new Request("https://t.brand.com/collect", {
      method: "POST",
      headers: { "content-type": "application/json", cookie: "_fbc=stale" },
      body: JSON.stringify({ fbclid: "IwAR" }),
    }),
    "us-east",
    publisher,
    50,
  )
  const collectCookies = collect.headers.getSetCookie()
  assert.match(collectCookies.find((cookie) => cookie.startsWith("cv_attr=")) ?? "", /HttpOnly/)
  assert.match(collectCookies.find((cookie) => cookie.startsWith("_fbc=")) ?? "", /_fbc=fb\.1\.50\.IwAR/)
  assert.equal(publisher.events[0]?.clicks._fbc, "fb.1.50.IwAR")
  assert.equal(publisher.events[0]?.clicks.fbclid, "IwAR")
})

test("collect keeps click fields raw and refuses a stopped broker", async () => {
  const publisher = new MemoryPublisher()
  const response = await handleRequest(
    new Request("https://t.brand.com/collect", {
      method: "POST",
      headers: {
        "content-type": "application/json",
        cookie: "_fbp=fbp.raw; _fbc=fbc.raw",
        "cf-connecting-ip": "203.0.113.10",
        "user-agent": "Agent/1",
      },
      body: JSON.stringify({ fbclid: "IwAR" }),
    }),
    "us-east",
    publisher,
    50,
  )
  assert.equal(response.status, 200)
  const event = publisher.events[0]
  const encoded = JSON.stringify(event)
  for (const raw of ["fbp.raw", "fb.1.50.IwAR", "203.0.113.10", "Agent/1"]) {
    assert.equal(encoded.includes(raw), true)
    const digest = createHash("sha256").update(raw).digest("hex")
    assert.equal(encoded.includes(digest), false)
  }
  const stopped = await handleRequest(
    new Request("https://t.brand.com/collect", {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ fbclid: "again" }),
    }),
    "us-east",
    new RejectingPublisher(),
    50,
  )
  assert.equal(stopped.status, 503)
  assert.equal(stopped.headers.get("set-cookie"), null)
  const calls: string[] = []
  const kafka = new KafkaHTTPPublisher("http://redpanda:8082", (async (url: string | URL | Request) => {
    calls.push(String(url))
    return new Response("ok", { status: calls.length === 1 ? 200 : 500 })
  }) as typeof fetch)
  const collectOnce = () =>
    new Request("https://t.brand.com/collect", {
      method: "POST",
      headers: { "content-type": "application/json", cookie: "_fbp=fbp.raw" },
      body: JSON.stringify({ fbclid: "once" }),
    })
  const first = await handleRequest(collectOnce(), "us-east", kafka, 50)
  const second = await handleRequest(collectOnce(), "us-east", kafka, 50)
  assert.equal(first.status, 200)
  assert.equal(second.status, 200)
  assert.equal(calls.length, 1)
})
