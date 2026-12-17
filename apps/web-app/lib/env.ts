export function env(name: string): string {
  return process.env[name] ?? ""
}

export function appDomain(): string {
  return env("APP_DOMAIN") || "convero.example"
}
