import { workspace } from "../../../lib/fixture"
import { platformJSON } from "../../../lib/platform"
import { useFixture } from "../../../lib/production"
import { readSession } from "../../../lib/session"

async function liveXRay(workspaceId: string, regionId: string) {
  return platformJSON<{ SpendCents: number; Chats: number }>(
    `/analytics/xray?workspace_id=${workspaceId}&region_id=${regionId}`,
  )
}

export default async function XRayPage() {
  const session = await readSession()
  if (!session) return null
  if (!useFixture()) {
    const live = await liveXRay(session.workspaceId, session.regionId)
    if (!live) return <p>ClickHouse is not available for this workspace.</p>
    return (
      <section>
        <h1>Revenue and sales leakage X-Ray</h1>
        <p>ClickHouse is queried. A missing ctwa_clid is left empty.</p>
        <p data-testid="spend">${(live.SpendCents / 100).toFixed(2)} spend</p>
        <p data-testid="chats">{live.Chats} chats</p>
        <p data-testid="ctwa">ctwa_clid: not observed</p>
      </section>
    )
  }
  const row = workspace(session.workspaceId)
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
