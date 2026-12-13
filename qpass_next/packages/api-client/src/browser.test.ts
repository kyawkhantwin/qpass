import { afterEach, describe, expect, it, vi } from "vitest"
import { z } from "zod"
import { request } from "./browser"

afterEach(() => vi.unstubAllGlobals())

describe("browser requests without AbortSignal static methods", () => {
  it("sends the login request", async () => {
    vi.stubGlobal("AbortSignal", {})
    const fetch = vi.fn(async () => new Response(JSON.stringify({ ok: true })))
    vi.stubGlobal("fetch", fetch)

    await expect(request("/api/auth/login", z.object({ ok: z.boolean() }), {
      method: "POST",
      json: { username: "operator", password: "example" },
    })).resolves.toEqual({ ok: true })
    expect(fetch).toHaveBeenCalledWith("/api/auth/login", expect.objectContaining({
      method: "POST",
      body: JSON.stringify({ username: "operator", password: "example" }),
    }))
  })

  it("times out even while reading the response body", async () => {
    vi.stubGlobal("AbortSignal", {})
    vi.stubGlobal("fetch", async (_path: string, { signal }: RequestInit) => ({
      status: 200,
      text: () => new Promise<string>((_resolve, reject) => {
        signal?.addEventListener("abort", () => reject(signal.reason))
      }),
    }))

    await expect(request("/api/session", z.unknown(), { timeoutMs: 10 }))
      .rejects.toMatchObject({ status: 504, code: "REQUEST_TIMEOUT" })
  })

  it("forwards caller cancellation", async () => {
    const caller = new AbortController()
    const reason = new Error("Navigation cancelled")
    vi.stubGlobal("AbortSignal", {})
    vi.stubGlobal("fetch", async (_path: string, { signal }: RequestInit) =>
      new Promise<Response>((_resolve, reject) => {
        signal?.addEventListener("abort", () => reject(signal.reason))
      }),
    )

    const pending = request("/api/session", z.unknown(), { signal: caller.signal })
    caller.abort(reason)
    await expect(pending).rejects.toBe(reason)
  })
})
