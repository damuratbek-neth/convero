import { workspace } from "../../../lib/fixture"
import { assertFixtureAllowed } from "../../../lib/production"
import { readSession } from "../../../lib/session"

export default async function XRayPage() {
  assertFixtureAllowed("X-Ray")
  const session = await readSession()
  const row = session ? workspace(session.workspaceId) : undefined
  if (!row) return null
  return (
    <section>
      <h1>Revenue and sales leakage X-Ray</h1>
      <p>Fixture mode. ClickHouse is not queried, and a missing ctwa_clid is left empty.</p>
      <p data-testid="spend">${(row.spendCents / 100).toFixed(2)} spend</p>
      <p data-testid="chats">{row.chats} chats</p>
      <p data-testid="speed">{row.responseSpeedMs} ms response speed</p>
      <p data-testid="payments">{row.detectedPayments} detected payments</p>
      <p data-testid="gap">{row.unattributedCapiGap} unattributed CAPI gap</p>
      <p data-testid="ctwa">ctwa_clid: not observed</p>
    </section>
  )
}
