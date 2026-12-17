import "server-only"

import { networkInterfaces } from "node:os"
import { apiErrorSchema } from "@qms/contracts/common/api.schema"

function configuredOrigin(name: "APP_ORIGIN" | "INTERNAL_API_URL") {
  const value = new URL(process.env[name] ?? "")
  if (!["http:", "https:"].includes(value.protocol) || value.username || value.password || value.search || value.hash || value.pathname !== "/") {
    throw new Error("Invalid " + name)
  }
  if (name === "APP_ORIGIN" && process.env.NODE_ENV === "production" && value.protocol !== "https:") {
    throw new Error("Production APP_ORIGIN requires HTTPS")
  }
  return value.origin
}

export function trustedOrigin(request: Request) {
  const origin = request.headers.get("Origin")
  const configured = new URL(configuredOrigin("APP_ORIGIN"))
  if (origin === configured.origin) return true
  if (process.env.NODE_ENV !== "development") return false

  const host = request.headers.get("Host")
  const port = configured.port ? `:${configured.port}` : ""
  const localHosts = ["localhost", ...Object.values(networkInterfaces()).flatMap(
    (addresses) => addresses?.filter((address) => address.family === "IPv4").map((address) => address.address) ?? [],
  )]
  return localHosts.some((name) => host === `${name}${port}` && origin === `http://${host}`)
}

export function json(payload: unknown, status = 200, headers?: HeadersInit) {
  const safeHeaders = new Headers(headers)
  safeHeaders.set("Cache-Control", "no-store")
  safeHeaders.set("X-Content-Type-Options", "nosniff")
  return Response.json(payload, { status, headers: safeHeaders })
}

export function failure(status: number, code: string, message: string) {
  return json({ success: false, error: { code, message } }, status)
}

export async function backendHealth() {
  try {
    const response = await fetch(configuredOrigin("INTERNAL_API_URL") + "/health/ready", {
      cache: "no-store",
      redirect: "error",
      signal: AbortSignal.timeout(4_000),
    })
    const payload: { version?: unknown } | null = await response.json()
    const version = typeof payload?.version === "string" ? payload.version : undefined
    return json({ status: response.ok ? "UP" : "DOWN", version }, response.ok ? 200 : 503)
  } catch {
    return json({ status: "DOWN" }, 503)
  }
}

export function contentType(request: Request) {
  return request.headers.get("Content-Type")?.split(";")[0]?.trim().toLowerCase()
}

export async function readJson(request: Request, limit = 16_384, allowForm = false): Promise<unknown> {
  const type = contentType(request)
  const isForm = allowForm && type === "application/x-www-form-urlencoded"
  if (!isForm && type !== "application/json") return null
  const reader = request.body?.getReader()
  if (!reader) return null
  const decoder = new TextDecoder("utf-8", { fatal: true })
  let length = 0
  let raw = ""
  try {
    while (true) {
      const { done, value } = await reader.read()
      if (done) break
      length += value.byteLength
      if (length > limit) {
        void reader.cancel().catch(() => undefined)
        throw new RangeError("Request body too large")
      }
      raw += decoder.decode(value, { stream: true })
    }
    const body = raw + decoder.decode()
    if (isForm) {
      const fields = new URLSearchParams(body)
      return { username: fields.get("username"), password: fields.get("password") }
    }
    return JSON.parse(body)
  } catch (error) {
    if (error instanceof RangeError) throw error
    return null
  } finally {
    reader.releaseLock()
  }
}

export async function upstream(path: string, options: { method?: string; token?: string; body?: unknown; signal?: AbortSignal } = {}) {
  const headers = new Headers({ Accept: "application/json" })
  if (options.token) headers.set("Authorization", "Bearer " + options.token)
  if (options.body !== undefined) headers.set("Content-Type", "application/json")
  const timeout = AbortSignal.timeout(12_000)
  return fetch(configuredOrigin("INTERNAL_API_URL") + "/api/v1" + path, {
    method: options.method ?? "GET",
    headers,
    body: options.body === undefined ? undefined : JSON.stringify(options.body),
    cache: "no-store",
    redirect: "error",
    signal: options.signal ? AbortSignal.any([options.signal, timeout]) : timeout,
  })
}

export async function upstreamFailure(response: Response) {
  const parsed = apiErrorSchema.safeParse(await response.json().catch(() => null))
  const requestId = response.headers.get("X-Request-ID")
  const headers = new Headers()
  if (requestId) headers.set("X-Request-ID", requestId)
  const retryAfter = response.headers.get("Retry-After")
  if (retryAfter) headers.set("Retry-After", retryAfter)
  if (parsed.success && response.status < 500) return json(parsed.data, response.status, headers)
  return json({
    success: false,
    error: { code: parsed.success ? parsed.data.error.code : "UPSTREAM_ERROR", message: "The backend could not complete this request." },
    request_id: requestId ?? undefined,
  }, response.status, headers)
}
