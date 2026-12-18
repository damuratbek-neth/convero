import { appDomain } from "../../lib/env"

export default function OperatorPage() {
  const domain = appDomain()
  return (
    <main>
      <h1>Operator</h1>
      <p>Cell health, billing state, abuse signals, and a search by workspace id. Message bodies, receipt photos, phone, email, and vault plaintext stay closed.</p>
      <p>Domain {domain}</p>
      <form action="/operator" method="get">
        <label htmlFor="workspace_id">Workspace id</label>
        <input id="workspace_id" name="workspace_id" />
        <button type="submit">Search</button>
      </form>
      <p>Emergency access needs a break-glass record: who, which workspace, why, and until when. That record is written to the audit log.</p>
    </main>
  )
}