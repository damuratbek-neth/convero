import { ConfirmationQueue } from "../../../components/queue"

export default function QueuePage() {
  return (
    <section>
      <h1>Confirmation queue</h1>
      <p>Items in the 0.65 to 0.93 confidence band wait for one click.</p>
      <ConfirmationQueue />
    </section>
  )
}
