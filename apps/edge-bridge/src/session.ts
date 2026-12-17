import { WINDOW_MS } from "./capture.ts"

interface Stored {
  payload: string
  touched: number
}

export class SessionWindow implements DurableObject {
  #state: DurableObjectState

  constructor(state: DurableObjectState) {
    this.#state = state
  }

  async fetch(request: Request): Promise<Response> {
    const payload = await request.text()
    const now = Date.now()
    const current = await this.#state.storage.get<Stored>("session")
    const open = current !== undefined && now - current.touched <= WINDOW_MS
    const next: Stored = {
      payload: payload || current?.payload || "",
      touched: now,
    }
    await this.#state.storage.put("session", next)
    return Response.json({ fresh: !open, touched: now })
  }
}
