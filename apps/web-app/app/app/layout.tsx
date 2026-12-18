import type { ReactNode } from "react"
import { redirect } from "next/navigation"
import { workspace } from "../../lib/fixture"
import { useFixture } from "../../lib/production"
import { readSession } from "../../lib/session"

export const dynamic = "force-dynamic"

export default async function ProductLayout({ children }: { children: ReactNode }) {
  const session = await readSession()
  if (!session) redirect("/login")
  const label = (id: string) => (useFixture() ? workspace(id)?.name ?? id : id)
  const current = label(session.workspaceId)
  return (
    <main>
      <nav>
        <a href="/app/onboarding">Onboarding</a>
        <a href="/app/xray">X-Ray</a>
        <a href="/app/roas">Creative ROAS</a>
        <a href="/app/trace">Dollar trace</a>
        <a href="/app/queue">Confirmation queue</a>
        <a href="/app/agency">Agency</a>
        <a href="/app/checkout">Checkout</a>
      </nav>
      <p data-testid="passkey">{session.passkeyReady ? "Passkey ready" : "Passkey off"}</p>
      <form action="/api/workspace" method="post">
        <label htmlFor="workspaceId">Workspace</label>
        <select id="workspaceId" name="workspaceId" defaultValue={session.workspaceId}>
          {session.membership.map((id) => (
            <option key={id} value={id}>{label(id)}</option>
          ))}
        </select>
        <button type="submit">Switch workspace</button>
      </form>
      <p data-testid="active-workspace">{current}</p>
      {children}
    </main>
  )
}
