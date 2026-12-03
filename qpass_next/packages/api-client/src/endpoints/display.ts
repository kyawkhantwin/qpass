import { z } from "zod"
import { apiSuccessSchema } from "@qms/contracts/common/api.schema"
import { displayStateSchema } from "@qms/contracts/display/display.schema"
import { request } from "../browser"

import { displaySetupSchema } from "@qms/contracts/auth/login.schema"

export { displaySetupSchema }

export function activateDisplay(input: z.input<typeof displaySetupSchema>) {
  return request("/api/session", apiSuccessSchema(z.null()), { method: "POST", json: input })
}

export function displayState(signal: AbortSignal) {
  return request("/api/display/state", apiSuccessSchema(displayStateSchema), { signal })
}

export async function issueRealtimeTicket(csrfToken: string, signal: AbortSignal, branchId?: string) {
  const response = await request(branchId ? "/api/realtime/ticket?" + new URLSearchParams({ branch_id: branchId }) : "/api/realtime/ticket", apiSuccessSchema(z.object({
    ticket: z.string().min(1),
    expires_in: z.number().int().positive(),
  })), { method: "POST", csrfToken, signal })
  return response.data.ticket
}
