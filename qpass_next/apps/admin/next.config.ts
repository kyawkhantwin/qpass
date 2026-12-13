import type { NextConfig } from "next"
import { networkInterfaces } from "node:os"
import { resolve } from "node:path"

const config: NextConfig = {
  allowedDevOrigins: Object.values(networkInterfaces()).flatMap((addresses) =>
    (addresses ?? []).filter((address) => address.family === "IPv4" && !address.internal)
      .map((address) => address.address),
  ),
  output: "standalone",
  outputFileTracingRoot: resolve(process.cwd(), "../.."),
  transpilePackages: ["@qms/ui", "@qms/auth", "@qms/contracts", "@qms/query", "@qms/api-client", "@qms/realtime"],
  poweredByHeader: false,
  async headers() {
    return [{
      source: "/:path*",
      headers: [
        { key: "Content-Security-Policy", value: "object-src 'none'; base-uri 'self'; frame-ancestors 'none'; form-action 'self'" },
        { key: "X-Content-Type-Options", value: "nosniff" },
        { key: "Referrer-Policy", value: "same-origin" },
      ],
    }]
  },
}

export default config
