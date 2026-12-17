import assert from "node:assert/strict"
import { readFileSync } from "node:fs"
import test from "node:test"
import { gzipSync } from "node:zlib"
import { fallbackMatch, injectRef, parseClicks, refToken, type Fingerprint } from "../src/capture.ts"
import { handleRequest } from "../src/index.ts"
import { MemoryPublisher } from "../src/publisher.ts"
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
  assert.match(wa.searchParams.get("text") ?? "", /\[Ref: #PQWW\]/)
  const ig = new URL(injectRef("https://ig.me/m/shop", token))
  assert.match(ig.searchParams.get("text") ?? "", /\[Ref: #PQWW\]/)
  assert.equal(injectRef("https://example.com/path", token), "https://example.com/path")
})
