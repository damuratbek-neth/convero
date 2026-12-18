import { workspace } from "./fixture"

export type RegionId = "us-east" | "eu-central" | "me-central"

export type Session = {
  subject: string
  workspaceId: string
  regionId: RegionId
  membership: string[]
  regions?: Partial<Record<string, RegionId>>
  passkeyReady: boolean
  provider: "mock" | "oidc"
}

export function encodeSession(session: Session): string {
  return Buffer.from(JSON.stringify(session), "utf8").toString("base64url")
}

export function sessionCookieHeader(value: string, secure: boolean): string {
  return `cv_session=${value}; HttpOnly; Path=/; SameSite=Lax; Max-Age=28800${secure ? "; Secure" : ""}`
}

export function parseSession(raw: string, production: boolean): Session | null {
  try {
    const parsed = JSON.parse(Buffer.from(raw, "base64url").toString("utf8")) as Session
    if (!parsed.membership?.includes(parsed.workspaceId)) return null
    if (parsed.provider !== "mock" && parsed.provider !== "oidc") return null
    if (production) {
      if (parsed.provider === "mock") return null
      return parsed
    }
    if (!workspace(parsed.workspaceId)) return null
    return parsed
  } catch {
    return null
  }
}

export function switchedSession(session: Session, workspaceId: string, production: boolean): Session | null {
  if (!session.membership.includes(workspaceId)) return null
  if (production) {
    const region = session.regions?.[workspaceId]
    if (!region) return null
    return { ...session, workspaceId, regionId: region }
  }
  const row = workspace(workspaceId)
  if (!row) return null
  return { ...session, workspaceId, regionId: row.regionId }
}
