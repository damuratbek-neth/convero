import assert from "node:assert/strict"
import test from "node:test"
import { acceptInvite, mockLoginAllowed, oidcRefusal, type Invite } from "../lib/invites.ts"
import { assertProductionReady, isProductionLock } from "../lib/production.ts"
import { encodeSession, parseSession, switchedSession, type Session } from "../lib/session-cookie.ts"

test("production refuses mock login and a workspace outside membership", () => {
  assert.equal(mockLoginAllowed(true, "mock"), false)
  assert.equal(mockLoginAllowed(false, "mock"), true)
  const stranger = acceptInvite([], "missing", "person")
  assert.equal(stranger, null)
  const invites: Invite[] = [
    {
      token: "invite-1",
      email: "owner@example.com",
      workspaceId: "ws-a",
      regionId: "us-east",
      seat: "owner",
      status: "pending",
    },
  ]
  const session = acceptInvite(invites, "invite-1", "person")
  assert.ok(session)
  assert.equal(session.provider, "oidc")
  assert.deepEqual(session.membership, ["ws-a"])
  const raw = encodeSession(session)
  const parsed = parseSession(raw, true)
  assert.equal(parsed?.workspaceId, "ws-a")
  assert.equal(switchedSession(session, "ws-b", true), null)
  const moved = switchedSession(
    { ...session, membership: ["ws-a", "ws-b"], regions: { "ws-a": "us-east", "ws-b": "eu-central" } },
    "ws-b",
    true,
  )
  assert.equal(moved?.regionId, "eu-central")
})

test("sandbox paddle in production keeps the lock text", () => {
  const previous = {
    APP_ENV: process.env.APP_ENV,
    NODE_ENV: process.env.NODE_ENV,
    NEXT_PHASE: process.env.NEXT_PHASE,
    PADDLE_ENV: process.env.PADDLE_ENV,
    AUTH_PROVIDER: process.env.AUTH_PROVIDER,
  }
  process.env.APP_ENV = "production"
  process.env.NODE_ENV = "development"
  delete process.env.NEXT_PHASE
  process.env.PADDLE_ENV = "sandbox"
  delete process.env.AUTH_PROVIDER
  try {
    assert.equal(isProductionLock(), true)
    assert.throws(
      () => assertProductionReady(),
      /mock auth, fixture analytics, and sandbox Paddle are disabled in production/,
    )
  } finally {
    for (const [key, value] of Object.entries(previous)) {
      if (value === undefined) delete process.env[key]
      else process.env[key] = value
    }
  }
})

test("a production session does not require a fixture workspace", () => {
  const session: Session = {
    subject: "person",
    workspaceId: "ws-real",
    regionId: "us-east",
    membership: ["ws-real"],
    provider: "oidc",
    passkeyReady: true,
  }
  const parsed = parseSession(encodeSession(session), true)
  assert.equal(parsed?.workspaceId, "ws-real")
  assert.equal(parseSession(encodeSession({ ...session, provider: "mock" }), true), null)
})

test("oidc without an issuer or an invite does not open a session", () => {
  assert.equal(oidcRefusal("", "client", "secret", true), "config")
  assert.equal(oidcRefusal("https://issuer.example", "client", "secret", false), "invite")
  assert.equal(oidcRefusal("https://issuer.example", "client", "secret", true), "")
})
