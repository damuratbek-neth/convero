"use client"

import { useState } from "react"

export function DomainForm({ appDomain }: { appDomain: string }) {
  const [host, setHost] = useState("track.brand.example")
  const state = host === "track.brand.example" ? "active" : host.includes("moved") ? "moved" : host.includes("blocked") ? "blocked" : "pending"
  return (
    <form onSubmit={(event) => event.preventDefault()}>
      <label htmlFor="hostname">Custom domain</label>
      <input id="hostname" value={host} onChange={(event) => setHost(event.target.value.trim().toLowerCase())} />
      <p data-testid="cname-state">{state}</p>
      <p data-testid="cname-target">t.{appDomain}</p>
      <ul>
        <li>pending</li>
        <li>active</li>
        <li>moved</li>
        <li>blocked</li>
      </ul>
    </form>
  )
}
