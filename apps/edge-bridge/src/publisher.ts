export interface BridgeEvent {
  topic: "web.bridge.events"
  region_id: "us-east" | "eu-central" | "me-central"
  session_hash: string
  record_key: string
  ref: string
  clicks: Record<string, string>
  client_ip: string
  user_agent: string
}

export interface Publisher {
  publish(event: BridgeEvent): Promise<void>
}

export class MemoryPublisher implements Publisher {
  readonly events: BridgeEvent[] = []

  async publish(event: BridgeEvent): Promise<void> {
    this.events.push(event)
  }
}

export class RejectingPublisher implements Publisher {
  async publish(): Promise<void> {
    throw new Error("broker")
  }
}

export class KafkaHTTPPublisher implements Publisher {
  readonly sent: string[] = []
  private readonly base: string
  private readonly fetchImpl: typeof fetch

  constructor(base: string, fetchImpl: typeof fetch = fetch) {
    this.base = base
    this.fetchImpl = fetchImpl
  }

  async publish(event: BridgeEvent): Promise<void> {
    if (this.sent.includes(event.record_key)) return
    const response = await this.fetchImpl(`${this.base.replace(/\/$/, "")}/topics/${event.topic}`, {
      method: "POST",
      headers: { "content-type": "application/vnd.kafka.json.v2+json" },
      body: JSON.stringify({
        records: [{ key: event.record_key, value: event }],
      }),
    })
    if (!response.ok) throw new Error("broker")
    this.sent.push(event.record_key)
  }
}
