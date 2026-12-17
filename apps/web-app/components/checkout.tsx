"use client"

import { useState } from "react"
import { CHECKOUT_METHODS } from "../lib/plans"

type Plan = { name: string; priceId: string }

export function CheckoutForm({ plans }: { plans: Plan[] }) {
  const [priceId, setPriceId] = useState(plans[0]?.priceId ?? "")
  const [message, setMessage] = useState("")
  async function buy(method: string) {
    const response = await fetch("/api/checkout", {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ priceId, method }),
    })
    const body = (await response.json()) as { message?: string; error?: string }
    setMessage(body.message ?? body.error ?? "")
  }
  return (
    <div>
      <label htmlFor="price">Plan</label>
      <select id="price" value={priceId} onChange={(event) => setPriceId(event.target.value)}>
        {plans.map((plan) => (
          <option key={plan.priceId} value={plan.priceId}>{plan.name}</option>
        ))}
      </select>
      <div>
        {CHECKOUT_METHODS.map((method) => (
          <button key={method.id} type="button" onClick={() => void buy(method.id)}>{method.label}</button>
        ))}
      </div>
      <p data-testid="checkout-result">{message}</p>
    </div>
  )
}
