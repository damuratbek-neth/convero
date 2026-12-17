export async function register(): Promise<void> {
  const { assertProductionReady } = await import("./lib/production")
  assertProductionReady()
}
