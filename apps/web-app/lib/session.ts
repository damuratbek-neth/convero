import { cookies } from "next/headers"
import { NORTH, SOUTH, workspace } from "./fixture"
import { isProductionLock } from "./production"
import { requestIsSecure } from "./request-secure"

export { requestIsSecure }

export type Session = {
  subject: string
  workspaceId: string
  regionId: "us-east" | "eu-central" | "me-central"
  membership: string[]
  passkeyReady: boolean
  provider: "mock" | "oidc"
}

export function encodeSession(session: Session): string {
  return Buffer.from(JSON.stringify(session), "utf8").toString("base64url")
}

export function sessionCookieHeader(value: string, secure: boolean): string {
  return `cv_session=${value}; HttpOnly; Path=/; SameSite=Lax; Max-Age=28800${secure ? "; Secure" : ""}`
}

export async function readSession(): Promise<Session | null> {
  const jar = await cookies()
  const raw = jar.get("cv_session")?.value
  if (!raw) return null
  try {
    const parsed = JSON.parse(Buffer.from(raw, "base64url").toString("utf8")) as Session
    if (!parsed.membership?.includes(parsed.workspaceId)) return null
    if (!workspace(parsed.workspaceId)) return null
    if (parsed.provider !== "mock" && parsed.provider !== "oidc") return null
    return parsed
  } catch {
    return null
  }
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
