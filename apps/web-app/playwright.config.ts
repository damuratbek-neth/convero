import { defineConfig } from "@playwright/test"

export default defineConfig({
  testDir: "./e2e",
  use: { baseURL: "http://127.0.0.1:3100" },
  webServer: {
    command: "npm run start",
    url: "http://127.0.0.1:3100/health",
    reuseExistingServer: false,
    timeout: 120000,
    env: {
      PORT: "3100",
      HOSTNAME: "127.0.0.1",
      APP_ENV: "test",
      AUTH_PROVIDER: "mock",
      PADDLE_ENV: "sandbox",
      APP_DOMAIN: "convero.example",
    },
  },
})
