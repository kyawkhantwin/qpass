import { z } from "zod"
import { apiSuccessSchema } from "@qms/contracts/common/api.schema"
import { displayActiveSchema, displayStateSchema, displayWaitingSchema } from "@qms/contracts/display/display.schema"
import { request } from "../browser"
import { ApiError } from "../core/error"

import { displaySetupSchema } from "@qms/contracts/auth/login.schema"

export { displaySetupSchema }

export function activateDisplay(input: z.input<typeof displaySetupSchema>) {
  return request("/api/session", apiSuccessSchema(z.null()), { method: "POST", json: input })
}

export function displayState(signal: AbortSignal, waitingLimit?: number) {
  const query = waitingLimit === undefined ? "" : "?waiting_limit=" + String(waitingLimit)
  return request("/api/display/state" + query, apiSuccessSchema(displayStateSchema), { signal })
}

export async function issueRealtimeTicket(csrfToken: string, signal: AbortSignal, branchId?: string) {
  const response = await request(branchId ? "/api/realtime/ticket?" + new URLSearchParams({ branch_id: branchId }) : "/api/realtime/ticket", apiSuccessSchema(z.object({
    ticket: z.string().min(1),
    expires_in: z.number().int().positive(),
  })), { method: "POST", csrfToken, signal })
  return response.data.ticket
}

export async function displaySnapshot(signal: AbortSignal, view: "queue" | "service", waitingLimit: number) {
  try {
    if (view === "queue") {
      const response = await request("/api/display/waiting?waiting_limit=" + String(waitingLimit), apiSuccessSchema(displayWaitingSchema), { signal })
      return { ...response, data: { ...response.data, active_calls: [] } }
    }
    const response = await request("/api/display/active", apiSuccessSchema(displayActiveSchema), { signal })
    return { ...response, data: { ...response.data, waiting_tickets: [], total_waiting: 0 } }
  } catch (error) {
    if (!(error instanceof ApiError) || error.status !== 404) throw error
    return displayState(signal, waitingLimit)
  }
}
