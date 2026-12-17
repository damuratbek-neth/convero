"use client"

import { useState } from "react"
import { QUEUE } from "../lib/fixture"

export function ConfirmationQueue() {
  const [result, setResult] = useState("")
  async function send(decision: "approve" | "reject", confidence: number) {
    const response = await fetch("/api/hitl", {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ decision, confidence }),
    })
    const body = (await response.json()) as { workflow?: string; signal?: string; decision?: string; error?: string }
    setResult(body.error ? body.error : `${body.workflow} ${body.signal} ${body.decision}`)
  }
  return (
    <div>
      {QUEUE.map((item) => (
        <section key={item.id}>
          <p>Confidence {item.confidence.toFixed(2)}</p>
          <button type="button" data-testid={`approve-${item.confidence}`} onClick={() => void send("approve", item.confidence)}>Approve</button>
          <button type="button" data-testid={`reject-${item.confidence}`} onClick={() => void send("reject", item.confidence)}>Reject</button>
        </section>
      ))}
      <p data-testid="hitl-result">{result}</p>
    </div>
  )
}
