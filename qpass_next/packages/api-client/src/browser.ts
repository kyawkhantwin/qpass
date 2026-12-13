import { apiErrorSchema } from "@qms/contracts/common/api.schema"
import type { z } from "zod"
import { ApiError } from "./core/error"

type RequestOptions = Omit<RequestInit, "body" | "credentials" | "redirect" | "cache"> & {
  json?: unknown
  csrfToken?: string
  timeoutMs?: number
}

const apiPath = /^\/api\/[a-z0-9-]+(?:\/[a-z0-9-]+)*$/i
export const SESSION_EXPIRED_EVENT = "qms:session-expired"

const safeMethods = new Set(["GET", "HEAD"])

function retryAfterMs(value: string | null) {
  if (!value) return undefined
  const milliseconds = /^\d+$/.test(value) ? Number(value) * 1000 : Date.parse(value) - Date.now()
  return Number.isFinite(milliseconds) ? Math.max(0, milliseconds) : undefined
}

export async function request<T extends z.ZodType>(
  path: string,
  schema: T,
  options: RequestOptions = {},
): Promise<z.output<T>> {
  const [pathname] = path.split("?", 1)
  if (!pathname || !apiPath.test(pathname) || /[\x00-\x20\x7f#]/.test(path)) {
    throw new TypeError("Invalid API path")
  }

  const { json, csrfToken, timeoutMs = 15_000, signal: callerSignal, ...init } = options
  const method = (init.method ?? "GET").toUpperCase()
  const headers = new Headers(init.headers)
  headers.set("Accept", "application/json")
  const hasBody = !safeMethods.has(method)
  if (hasBody) {
    headers.set("Content-Type", "application/json")
    if (csrfToken) headers.set("X-CSRF-Token", csrfToken)
  }

  const controller = new AbortController()
  const abortFromCaller = () => controller.abort(callerSignal?.reason)
  if (callerSignal?.aborted) abortFromCaller()
  else callerSignal?.addEventListener("abort", abortFromCaller)

  let timedOut = false
  const timeout = setTimeout(() => {
    timedOut = true
    controller.abort()
  }, timeoutMs)
  let response: Response
  let payload: unknown
  try {
    response = await fetch(path, {
      ...init,
      method,
      headers,
      signal: controller.signal,
      body: hasBody ? JSON.stringify(json ?? {}) : undefined,
      credentials: "same-origin",
      cache: "no-store",
      redirect: "error",
    })
    if (response.status !== 204 && method !== "HEAD") {
      const content = await response.text()
      try {
        payload = JSON.parse(content)
      } catch {
        payload = null
      }
    }
  } catch (error) {
    if (callerSignal?.aborted) throw callerSignal.reason ?? error
    if (timedOut) {
      throw new ApiError(504, "REQUEST_TIMEOUT", "The request timed out.")
    }
    if (error instanceof TypeError) {
      throw new ApiError(503, "NETWORK_ERROR", "The server could not be reached.")
    }
    throw error
  } finally {
    clearTimeout(timeout)
    callerSignal?.removeEventListener("abort", abortFromCaller)
  }

  const requestId = response.headers.get("X-Request-ID") ?? undefined
  if (!response.ok) {
    if (response.status === 401 && typeof window !== "undefined" && (pathname === "/api/auth/me" || !pathname.startsWith("/api/auth/") && pathname !== "/api/session")) {
      window.dispatchEvent(new Event(SESSION_EXPIRED_EVENT))
    }
    const parsed = apiErrorSchema.safeParse(payload)
    const retryAfter = retryAfterMs(response.headers.get("Retry-After"))
    if (parsed.success) {
      const error = parsed.data.error
      throw new ApiError(
        response.status,
        error.code,
        response.status >= 500 ? "The request could not be completed." : error.message,
        parsed.data.request_id ?? requestId,
        response.status >= 500 ? undefined : error.details ?? undefined,
        retryAfter,
      )
    }
    throw new ApiError(response.status, "REQUEST_FAILED", "The request could not be completed.", requestId, undefined, retryAfter)
  }

  const parsed = schema.safeParse(payload)
  if (!parsed.success) {
    throw new ApiError(502, "INVALID_API_RESPONSE", "The server returned an unexpected response.", requestId)
  }
  return parsed.data
}
