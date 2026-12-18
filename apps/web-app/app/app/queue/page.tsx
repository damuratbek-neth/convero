import { ConfirmationQueue } from "../../../components/queue"
import { QUEUE } from "../../../lib/fixture"
import { platformJSON } from "../../../lib/platform"
import { useFixture } from "../../../lib/production"
import { readSession } from "../../../lib/session"

export default async function QueuePage() {
  const session = await readSession()
  const items = useFixture()
    ? QUEUE
    : session
      ? (await platformJSON<{ id: string; workflow_id: string; confidence: number }[]>(
          `/queue?workspace_id=${session.workspaceId}`,
        ))?.map((item) => ({ id: item.id, confidence: item.confidence, workflowId: item.workflow_id })) ?? []
      : []
  return (
    <section>
      <h1>Confirmation queue</h1>
      <p>A person confirms each event until ten paying accounts, including a clear purchase.</p>
      <ConfirmationQueue items={items} />
    </section>
  )
}
