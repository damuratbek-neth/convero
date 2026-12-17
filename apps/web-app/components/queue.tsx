"use client"

import { useState } from "react"
export function ConfirmationQueue({ items }: { items: { id: string; confidence: number; workflowId?: string }[] }) {
  const [result, setResult] = useState("")
  async function send(decision: "approve" | "reject", confidence: number, workflowId = "") {
    const response = await fetch("/api/hitl", {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ decision, confidence, workflow_id: workflowId }),
    })
    const body = (await response.json()) as { workflow?: string; signal?: string; decision?: string; error?: string }
    setResult(body.error ? body.error : `${body.workflow} ${body.signal} ${body.decision}`)
  }
  return (
    <div>
      {items.map((item) => (
        <section key={item.id}>
          <p>Confidence {item.confidence.toFixed(2)}</p>
          <button type="button" data-testid={`approve-${item.confidence}`} onClick={() => void send("approve", item.confidence, item.workflowId)}>Approve</button>
          <button type="button" data-testid={`reject-${item.confidence}`} onClick={() => void send("reject", item.confidence, item.workflowId)}>Reject</button>
        </section>
      ))}
      <p data-testid="hitl-result">{result}</p>
    </div>
  )
}
