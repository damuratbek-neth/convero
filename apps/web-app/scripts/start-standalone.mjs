import { cpSync } from "node:fs"
import { spawn } from "node:child_process"
import { dirname, join } from "node:path"
import { fileURLToPath } from "node:url"

const root = join(dirname(fileURLToPath(import.meta.url)), "..")
const standalone = join(root, ".next", "standalone")
cpSync(join(root, "public"), join(standalone, "public"), { recursive: true })
cpSync(join(root, ".next", "static"), join(standalone, ".next", "static"), { recursive: true })

const child = spawn(process.execPath, ["server.js"], {
  cwd: standalone,
  stdio: "inherit",
  env: {
    ...process.env,
    PORT: process.env.PORT || "3100",
    HOSTNAME: process.env.HOSTNAME || "127.0.0.1",
  },
})

child.on("exit", (code) => {
  process.exit(code ?? 1)
})
