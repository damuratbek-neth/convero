import { cookies } from "next/headers"
import { NORTH, SOUTH } from "./fixture"
import { isProductionLock } from "./production"
import { parseSession, type Session } from "./session-cookie"

export { requestIsSecure } from "./request-secure"
export { encodeSession, parseSession, sessionCookieHeader } from "./session-cookie"
export type { Session } from "./session-cookie"

export async function readSession(): Promise<Session | null> {
  const jar = await cookies()
  const raw = jar.get("cv_session")?.value
  if (!raw) return null
  return parseSession(raw, isProductionLock())
}

export function mockSession(passkey: boolean): Session {
  if (isProductionLock()) {
    throw new Error("mock OIDC and mock passkey are disabled in production")
  }
  return {
    subject: passkey ? "mock-passkey" : "mock-user",
    workspaceId: NORTH,
    regionId: "us-east",
    membership: [NORTH, SOUTH],
    passkeyReady: true,
    provider: "mock",
  }
}

export async function readHealthSafe(): Promise<boolean> {
  const jar = await cookies()
  return jar.get("cv_health")?.value !== "off"
}

export function healthCookieHeader(on: boolean): string {
  return `cv_health=${on ? "on" : "off"}; HttpOnly; Path=/; SameSite=Lax; Max-Age=28800`
}
