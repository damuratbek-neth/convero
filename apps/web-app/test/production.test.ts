import assert from "node:assert/strict"
import test from "node:test"
import { assertProductionReady, isProductionLock } from "../lib/production.ts"

function withEnv(values: Record<string, string | undefined>, run: () => void): void {
  const previous = new Map<string, string | undefined>()
  for (const [key, value] of Object.entries(values)) {
    previous.set(key, process.env[key])
    if (value === undefined) delete process.env[key]
    else process.env[key] = value
  }
  try {
    run()
  } finally {
    for (const [key, value] of previous) {
      if (value === undefined) delete process.env[key]
      else process.env[key] = value
    }
  }
}

test("production lock", () => {
  withEnv({ APP_ENV: "production", NODE_ENV: "development", NEXT_PHASE: undefined, PADDLE_ENV: "live", AUTH_PROVIDER: undefined }, () => {
    assert.equal(isProductionLock(), true)
    assert.throws(() => assertProductionReady(), /disabled in production/)
  })
  withEnv({ APP_ENV: undefined, NODE_ENV: "production", NEXT_PHASE: undefined }, () => {
    assert.equal(isProductionLock(), true)
    assert.throws(() => assertProductionReady(), /missing/)
  })
  withEnv({ APP_ENV: "test", NODE_ENV: "production", NEXT_PHASE: undefined }, () => {
    assert.equal(isProductionLock(), false)
    assert.doesNotThrow(() => assertProductionReady())
  })
  withEnv({ APP_ENV: undefined, NODE_ENV: "production", NEXT_PHASE: "phase-production-build" }, () => {
    assert.equal(isProductionLock(), false)
  })
})
