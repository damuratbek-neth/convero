function readEnv(name: string): string {
  return process.env[name] ?? ""
}

const REQUIRED = [
  "APP_DOMAIN",
  "OIDC_ISSUER",
  "OIDC_CLIENT_ID",
  "OIDC_CLIENT_SECRET",
  "CLICKHOUSE_URL",
  "PADDLE_CLIENT_TOKEN",
  "PADDLE_WEBHOOK_SECRET",
  "PADDLE_PRICE_STARTER",
  "PADDLE_PRICE_PRO",
  "PADDLE_PRICE_SCALE",
  "PADDLE_PRICE_AGENCY_CORE",
  "PADDLE_PRICE_AGENCY_SCALE",
]

// Next's standalone server assigns NODE_ENV=production for every production build,
// including the smoke harness. APP_ENV=test is that harness. An unset APP_ENV with
// NODE_ENV=production fail-closes. APP_ENV=production always fail-closes.
export function isProductionLock(): boolean {
  if (readEnv("NEXT_PHASE") === "phase-production-build") return false
  if (readEnv("APP_ENV") === "production") return true
  return readEnv("NODE_ENV") === "production" && readEnv("APP_ENV") !== "test"
}

export function assertProductionReady(): void {
  if (!isProductionLock()) return
  const missing = REQUIRED.filter((name) => readEnv(name) === "")
  if (readEnv("PADDLE_ENV") !== "live") missing.push("PADDLE_ENV=live")
  if (readEnv("AUTH_PROVIDER") === "mock") missing.push("AUTH_PROVIDER is mock")
  const reason = ["mock auth, fixture analytics, and sandbox Paddle are disabled in production"]
  if (missing.length > 0) reason.push(`missing ${missing.join(", ")}`)
  throw new Error(reason.join("; "))
}

export function assertFixtureAllowed(surface: string): void {
  if (isProductionLock()) {
    throw new Error(`${surface} fixture is disabled in production`)
  }
}

export function useFixture(): boolean {
  if (isProductionLock()) return false
  return readEnv("APP_ENV") === "test" || readEnv("UI_FIXTURE") === "1"
}
