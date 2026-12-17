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
