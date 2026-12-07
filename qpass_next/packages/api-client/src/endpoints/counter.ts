import { apiSuccessSchema } from "@qms/contracts/common/api.schema"
import { paginatedResponseSchema } from "@qms/contracts/common/pagination.schema"
import { counterSchema } from "@qms/contracts/counter/counter.schema"
import { serviceSchema } from "@qms/contracts/service/service.schema"
import { callNextResultSchema, currentTicketSchema, ticketSchema } from "@qms/contracts/queue/ticket.schema"
import { request } from "../browser"

export const counterApi = {
  counter: (signal: AbortSignal) => request("/api/counter/me", apiSuccessSchema(counterSchema), { signal }),
  current: (signal: AbortSignal) => request("/api/counter/current-ticket", apiSuccessSchema(currentTicketSchema), { signal }),
  queue: (signal: AbortSignal) => request("/api/counter/queue?page=1&page_size=20", paginatedResponseSchema(ticketSchema), { signal }),
  skipped(page: number, ticketNumber: string, signal: AbortSignal) {
    const query = new URLSearchParams({ status: "SKIPPED", page: String(page), page_size: "10" })
    if (ticketNumber) query.set("ticket_number", ticketNumber)
    return request("/api/counter/queue?" + query, paginatedResponseSchema(ticketSchema), { signal })
  },
  services: (signal: AbortSignal) => request("/api/counter/services?page=1&page_size=100", paginatedResponseSchema(serviceSchema), { signal }),
  command(action: "open" | "close" | "pause" | "resume", csrfToken: string) {
    return request("/api/counter/" + action, apiSuccessSchema(counterSchema), { method: "POST", csrfToken })
  },
  callNext(csrfToken: string) {
    return request("/api/counter/call-next", apiSuccessSchema(callNextResultSchema), { method: "POST", csrfToken, json: { request_id: crypto.randomUUID() } })
  },
  transfer(id: string, targetServiceId: string, reason: string, csrfToken: string) {
    return request("/api/counter/tickets/" + encodeURIComponent(id) + "/transfer", apiSuccessSchema(ticketSchema), {
      method: "POST", csrfToken, json: { target_service_id: targetServiceId, reason, request_id: crypto.randomUUID() },
    })
  },
  ticketAction(id: string, action: "recall" | "start" | "complete" | "skip" | "requeue", csrfToken: string) {
    return request("/api/counter/tickets/" + encodeURIComponent(id) + "/" + action, apiSuccessSchema(ticketSchema), { method: "POST", csrfToken, json: { request_id: crypto.randomUUID() } })
  },
}
