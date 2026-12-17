import { ConfirmationQueue } from "../../../components/queue"
import { QUEUE } from "../../../lib/fixture"
import { platformJSON } from "../../../lib/platform"
import { useFixture } from "../../../lib/production"
import { readSession } from "../../../lib/session"

export default async function QueuePage() {
  const session = await readSession()
  const items = useFixture() || !session
    ? QUEUE
    : (await platformJSON<{ id: string; workflow_id: string; confidence: number }[]>(
        `/queue?workspace_id=${session.workspaceId}`,
      ))?.map((item) => ({ id: item.id, confidence: item.confidence, workflowId: item.workflow_id })) ?? []
  return (
    <section>
      <h1>Confirmation queue</h1>
      <p>Items in the 0.65 to 0.93 confidence band wait for one click.</p>
      <ConfirmationQueue items={items} />
    </section>
  )
}
