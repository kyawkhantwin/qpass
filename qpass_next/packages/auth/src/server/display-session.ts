import "server-only"

import { timingSafeEqual } from "node:crypto"
import { readFile } from "node:fs/promises"
import { backendLoginResponseSchema, deviceLoginSchema, displaySetupSchema } from "@qms/contracts/auth/login.schema"
import { canAccessApplication } from "@qms/contracts/auth/principal.schema"
import { failure, json, readJson, trustedOrigin, upstream, upstreamFailure } from "./http"
import { saveSession } from "./session"

export async function activateDisplay(request: Request) {
  if (!trustedOrigin(request)) return failure(403, "ORIGIN_DENIED", "Request origin denied.")
  const expected = process.env.DISPLAY_SETUP_CODE ?? ""
  let input: unknown
  try {
    input = await readJson(request)
  } catch {
    return failure(413, "BODY_TOO_LARGE", "Request body is too large.")
  }
  const activation = displaySetupSchema.safeParse(input)
  if (!activation.success) return failure(422, "INVALID_CODE", "Enter the full setup code.")
  const actual = Buffer.from(activation.data.code)
  const expectedBytes = Buffer.from(expected)
  try {
    const credentialsPath = process.env.DEVICE_CREDENTIALS_FILE
    const legacy = credentialsPath && expected.length >= 24 && actual.length === expectedBytes.length && timingSafeEqual(actual, expectedBytes)
    const response = legacy
      ? await upstream("/auth/device/login", {
          method: "POST",
          body: deviceLoginSchema.parse(JSON.parse(await readFile(credentialsPath, "utf8"))),
          signal: request.signal,
        })
      : await upstream("/auth/display/pair", { method: "POST", body: activation.data, signal: request.signal })
    if (!response.ok) return upstreamFailure(response)
    const payload = backendLoginResponseSchema.parse(await response.json())
    const { principal, access_token, refresh_token, refresh_expires_in } = payload.data
    if (!canAccessApplication(principal, "display")) return failure(403, "ROLE_DENIED", "Display device credentials are required.")
    await saveSession("display", principal, access_token, refresh_token, refresh_expires_in)
    return json({ success: true, data: null })
  } catch {
    return failure(503, "SETUP_UNAVAILABLE", "Display setup is temporarily unavailable.")
  }
}
