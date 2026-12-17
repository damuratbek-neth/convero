"use client"

import { useState } from "react"

type Row = { name: string; cents: number; priceId: string }

export function PricingTable({ plans }: { plans: Row[] }) {
  const [annual, setAnnual] = useState(false)
  return (
    <div>
      <button type="button" data-testid="annual-toggle" onClick={() => setAnnual((value) => !value)}>
        {annual ? "Monthly" : "Annual, 20% less"}
      </button>
      <table>
        <thead>
          <tr>
            <th>Plan</th>
            <th>Price</th>
            <th>Price id</th>
          </tr>
        </thead>
        <tbody>
          {plans.map((plan) => {
            const cents = annual ? Math.round(plan.cents * 0.8) : plan.cents
            return (
              <tr key={plan.name} data-plan={plan.name}>
                <td>{plan.name}</td>
                <td data-testid={`price-${plan.name}`}>${(cents / 100).toFixed(2)}</td>
                <td>{plan.priceId}</td>
              </tr>
            )
          })}
        </tbody>
      </table>
      <p>0% Meta fee markup.</p>
    </div>
  )
}
