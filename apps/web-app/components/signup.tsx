"use client"

import { useState } from "react"

export function Signup() {
  const [open, setOpen] = useState(false)
  return (
    <div>
      <button type="button" onClick={() => setOpen(true)}>Start Embedded Signup v4</button>
      {open ? (
        <p data-testid="signup-note">
          Live Meta is not called. Coexistence expects is_on_biz_app true and platform_type CLOUD_API. Phone registration stays off. Historical ctwa_clid is not backfilled.
        </p>
      ) : null}
    </div>
  )
}
