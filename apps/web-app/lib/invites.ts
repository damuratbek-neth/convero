import type { Session } from "./session-cookie"

export type Seat = "owner" | "admin" | "member"

export type Invite = {
  token: string
  email: string
  workspaceId: string
  regionId: "us-east" | "eu-central" | "me-central"
  seat: Seat
  status: "pending" | "accepted" | "revoked"
}

export function mockLoginAllowed(production: boolean, provider: string): boolean {
  return !production && provider === "mock"
}

export function oidcRefusal(issuer: string, clientID: string, secret: string, invited: boolean): "config" | "invite" | "" {
  if (issuer === "" || clientID === "" || secret === "") return "config"
  if (!invited) return "invite"
  return ""
}

export function acceptInvite(invites: Invite[], token: string, subject: string): Session | null {
  const invite = invites.find((item) => item.token === token && item.status === "pending")
  if (!invite || !subject) return null
  invite.status = "accepted"
  return {
    subject,
    workspaceId: invite.workspaceId,
    regionId: invite.regionId,
    membership: [invite.workspaceId],
    regions: { [invite.workspaceId]: invite.regionId },
    passkeyReady: true,
    provider: "oidc",
  }
}
