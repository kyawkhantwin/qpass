import { z } from "zod"
import { apiSuccessSchema } from "@qms/contracts/common/api.schema"
import { paginatedResponseSchema } from "@qms/contracts/common/pagination.schema"
import { serviceSchema } from "@qms/contracts/service/service.schema"
import { counterSchema } from "@qms/contracts/counter/counter.schema"
import { userSchema } from "@qms/contracts/user/user.schema"
import { dashboardSchema, summarySchema } from "@qms/contracts/report/report.schema"
import { ticketSchema } from "@qms/contracts/queue/ticket.schema"
import { ticketEventSchema } from "@qms/contracts/queue/queue-event.schema"
import { request } from "../browser"
import { displayPairingSchema } from "@qms/contracts/auth/login.schema"

function pathWithQuery(path: string, values: Record<string, string | number | undefined>) {
  const params = new URLSearchParams()
  for (const [key, value] of Object.entries(values)) {
    if (value !== undefined && value !== "") params.set(key, String(value))
  }
  const query = params.toString()
  return "/api/admin/" + path + (query ? "?" + query : "")
}

type Resource = "services" | "counters" | "users"

function resource<T extends z.ZodType>(name: Resource, schema: T) {
  return {
    list(branchId: string, page: number, signal: AbortSignal) {
      return request(pathWithQuery(name, { branch_id: branchId, page, page_size: 20 }), paginatedResponseSchema(schema), { signal })
    },
    save(branchId: string, id: string | undefined, data: unknown, csrfToken: string) {
      return request(pathWithQuery(id ? name + "/" + encodeURIComponent(id) : name, id ? { branch_id: branchId } : {}), apiSuccessSchema(schema), {
        method: id ? "PATCH" : "POST", json: data, csrfToken,
      })
    },
  }
}

export const adminApi = {
  resetServiceSequence(branchId: string, serviceId: string, csrfToken: string) {
    return request(pathWithQuery(`services/${serviceId}/reset-sequence`, { branch_id: branchId }),
      apiSuccessSchema(z.object({ sequence_batch: z.number().int().positive() })),
      { method: "POST", json: {}, csrfToken })
  },
  pairDisplay(branchId: string, name: string, csrfToken: string) {
    return request("/api/admin/displays/pairing", apiSuccessSchema(displayPairingSchema), {
      method: "POST", json: { branch_id: branchId, name }, csrfToken,
    })
  },
  services: resource("services", serviceSchema),
  counters: resource("counters", counterSchema),
  users: resource("users", userSchema),
  assignCounter(branchId: string, id: string, assignment: "services" | "operator", data: unknown, csrfToken: string) {
    return request(pathWithQuery("counters/" + encodeURIComponent(id) + "/" + assignment, { branch_id: branchId }), apiSuccessSchema(counterSchema), { method: "PUT", json: data, csrfToken })
  },
  dashboard(branchId: string, signal: AbortSignal) {
    return request(pathWithQuery("dashboard", { branch_id: branchId }), apiSuccessSchema(dashboardSchema), { signal })
  },
  summary(branchId: string, from: string, to: string, signal: AbortSignal) {
    return request(pathWithQuery("reports/summary", { branch_id: branchId, from, to }), apiSuccessSchema(summarySchema), { signal })
  },
  tickets(branchId: string, filters: { page: number; status?: string; business_date?: string }, signal: AbortSignal) {
    return request(pathWithQuery("tickets", { ...filters, branch_id: branchId, page_size: 20 }), paginatedResponseSchema(ticketSchema), { signal })
  },
  events(branchId: string, id: string, page: number, signal: AbortSignal) {
    return request(pathWithQuery("tickets/" + encodeURIComponent(id) + "/events", { branch_id: branchId, page, page_size: 20 }), paginatedResponseSchema(ticketEventSchema), { signal })
  },
  cancel(branchId: string, id: string, reason: string, csrfToken: string) {
    return request(pathWithQuery("tickets/" + encodeURIComponent(id) + "/cancel", { branch_id: branchId }), apiSuccessSchema(ticketSchema), { method: "POST", json: { reason }, csrfToken })
  },
}
