import "server-only"

import { z } from "zod"
import { branchSchema, branchStatusSchema, createBranchSchema, updateBranchSchema } from "@qms/contracts/branch/branch.schema"
import { apiSuccessSchema } from "@qms/contracts/common/api.schema"
import { paginatedResponseSchema } from "@qms/contracts/common/pagination.schema"
import { counterSchema } from "@qms/contracts/counter/counter.schema"
import { displayActiveSchema, displayStateSchema, displayWaitingSchema } from "@qms/contracts/display/display.schema"
import { callNextResultSchema, currentTicketSchema, ticketSchema } from "@qms/contracts/queue/ticket.schema"
import { failure, json, readJson, trustedOrigin, upstream, upstreamFailure } from "./http"
import { activeAccessToken, clearSession, readSession, validCsrf, type Application } from "./session"

import { serviceSchema } from "@qms/contracts/service/service.schema"
import { userSchema } from "@qms/contracts/user/user.schema"
import { createServiceSchema, updateServiceSchema, createCounterSchema, updateCounterSchema, counterServicesSchema, counterOperatorSchema, createUserSchema, updateUserSchema } from "@qms/contracts/branch/management.schema"
import { dashboardSchema, reportRangeSchema, summarySchema } from "@qms/contracts/report/report.schema"
import { cancelTicketSchema, ticketEventSchema } from "@qms/contracts/queue/queue-event.schema"
import { ticketStatusSchema } from "@qms/contracts/queue/ticket.schema"

type Rule = {
  method: string
  path: RegExp
  query?: z.ZodType
  body?: z.ZodType
  response: z.ZodType
  upstreamPath?: string
}
const id = "[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}"
const branchPath = new RegExp("^/admin/branches/" + id + "$", "i")
const pagination = z.strictObject({
  page: z.string().regex(/^[1-9][0-9]{0,6}$/).refine((value) => Number(value) <= 1_000_000).optional(),
  page_size: z.string().regex(/^(?:[1-9][0-9]?|100)$/).optional(),
})
const empty = z.strictObject({})
const action = z.strictObject({ request_id: z.uuid().optional() })
const branchQuery = z.strictObject({ branch_id: z.uuid().optional() })

const branchPagination = pagination.extend(branchQuery.shape)
const ticketQuery = branchPagination.extend({
  service_id: z.uuid().optional(),
  status: ticketStatusSchema.optional(),
  business_date: z.iso.date().optional(),
})
const adminResourceRules = [
  { path: "services", item: serviceSchema, create: createServiceSchema, update: updateServiceSchema },
  { path: "counters", item: counterSchema, create: createCounterSchema, update: updateCounterSchema },
  { path: "users", item: userSchema, create: createUserSchema, update: updateUserSchema },
].flatMap<Rule>(({ path, item, create, update }) => [
  { method: "GET", path: new RegExp("^/admin/" + path + "$"), query: branchPagination, response: paginatedResponseSchema(item) },
  { method: "POST", path: new RegExp("^/admin/" + path + "$"), body: create, response: apiSuccessSchema(item) },
  { method: "PATCH", path: new RegExp("^/admin/" + path + "/" + id + "$", "i"), query: branchQuery, body: update, response: apiSuccessSchema(item) },
])

const rules: Record<Application, Rule[]> = {
  admin: [
    ...adminResourceRules,
    { method: "POST", path: new RegExp("^/admin/services/" + id + "/reset-sequence$", "i"), query: branchQuery, body: empty, response: apiSuccessSchema(z.object({ sequence_batch: z.number().int().positive() })) },
    { method: "POST", path: /^\/admin\/displays\/pairing$/, body: z.strictObject({ branch_id: z.uuid(), name: z.string().trim().min(1).max(100) }), response: apiSuccessSchema(z.object({ code: z.string().regex(/^[a-f0-9]{48}$/) })) },
    { method: "PUT", path: new RegExp("^/admin/counters/" + id + "/services$", "i"), query: branchQuery, body: counterServicesSchema, response: apiSuccessSchema(counterSchema) },
    { method: "PUT", path: new RegExp("^/admin/counters/" + id + "/operator$", "i"), query: branchQuery, body: counterOperatorSchema, response: apiSuccessSchema(counterSchema) },
    { method: "GET", path: /^\/admin\/dashboard$/, query: branchQuery, response: apiSuccessSchema(dashboardSchema) },
    { method: "GET", path: /^\/admin\/reports\/summary$/, query: reportRangeSchema, response: apiSuccessSchema(summarySchema) },
    { method: "GET", path: /^\/admin\/tickets$/, query: ticketQuery, response: paginatedResponseSchema(ticketSchema) },
    { method: "GET", path: new RegExp("^/admin/tickets/" + id + "/events$", "i"), query: branchPagination, response: paginatedResponseSchema(ticketEventSchema) },
    { method: "POST", path: new RegExp("^/admin/tickets/" + id + "/cancel$", "i"), query: branchQuery, body: cancelTicketSchema, response: apiSuccessSchema(ticketSchema) },
    { method: "GET", path: /^\/admin\/branches$/, query: pagination, response: paginatedResponseSchema(branchSchema) },
    { method: "POST", path: /^\/admin\/branches$/, body: createBranchSchema, response: apiSuccessSchema(branchSchema) },
    { method: "PATCH", path: branchPath, body: updateBranchSchema, response: apiSuccessSchema(branchSchema) },
    { method: "PATCH", path: new RegExp(branchPath.source.slice(0, -1) + "/status$", "i"), body: branchStatusSchema, response: apiSuccessSchema(branchSchema) },
  ],
  cashier: [
    { method: "GET", path: /^\/counter\/me$/, response: apiSuccessSchema(counterSchema) },
    { method: "GET", path: /^\/counter\/queue$/, query: pagination.extend({
      status: z.enum(["WAITING", "SKIPPED"]).optional(),
      ticket_number: z.string().trim().min(1).max(20).optional(),
    }), response: paginatedResponseSchema(ticketSchema) },
    { method: "GET", path: /^\/counter\/services$/, upstreamPath: "/kiosk/services", query: pagination, response: paginatedResponseSchema(serviceSchema) },
    { method: "GET", path: /^\/counter\/current-ticket$/, response: apiSuccessSchema(currentTicketSchema) },
    { method: "POST", path: /^\/counter\/(open|close|pause|resume)$/, body: empty, response: apiSuccessSchema(counterSchema) },
    { method: "POST", path: /^\/counter\/call-next$/, body: action, response: apiSuccessSchema(callNextResultSchema) },
    { method: "POST", path: new RegExp("^/counter/tickets/" + id + "/(recall|start|complete|skip|requeue)$", "i"), body: action, response: apiSuccessSchema(ticketSchema) },
    { method: "POST", path: new RegExp("^/counter/tickets/" + id + "/transfer$", "i"), body: action.extend({ target_service_id: z.uuid(), reason: z.string().trim().min(1).max(500) }), response: apiSuccessSchema(ticketSchema) },
  ],
  display: [
    { method: "GET", path: /^\/display\/active$/, response: apiSuccessSchema(displayActiveSchema) },
    { method: "GET", path: /^\/display\/waiting$/, query: z.object({ waiting_limit: z.string().regex(/^\d{1,3}$/).optional() }).strict(), response: apiSuccessSchema(displayWaitingSchema) },
    { method: "GET", path: /^\/display\/state$/, query: z.object({ waiting_limit: z.string().regex(/^\d{1,3}$/).optional() }).strict(), response: apiSuccessSchema(displayStateSchema) },
  ],
}
const realtime: Rule = {
  method: "POST",
  path: /^\/realtime\/ticket$/,
  query: branchQuery,
  body: empty,
  response: apiSuccessSchema(z.object({ ticket: z.string().min(1), expires_in: z.number().int().positive() })),
}

export function forward(application: Application) {
  return async function handle(request: Request) {
    const url = new URL(request.url)
    const path = url.pathname.slice(4)
    const rule = [...rules[application], realtime].find((candidate) =>
      candidate.method === request.method && candidate.path.test(path),
    )
    if (!rule || !url.pathname.startsWith("/api/")) return failure(404, "ROUTE_NOT_FOUND", "Endpoint unavailable.")
    const session = await readSession(application)
    if (!session) {
      await clearSession(application)
      return failure(401, "AUTH_REQUIRED", "Sign in to continue.")
    }
    if (rule.body && (!trustedOrigin(request) || !validCsrf(request, session.csrf))) {
      return failure(403, "REQUEST_DENIED", "Request validation failed.")
    }

    const params = [...url.searchParams]
    if (new Set(params.map(([key]) => key)).size !== params.length ||
        !(rule.query ?? empty).safeParse(Object.fromEntries(params)).success) {
      return failure(422, "INVALID_QUERY", "Invalid query parameters.")
    }
    const branch = url.searchParams.get("branch_id")
    const unrestricted = session.principal.actor_type === "USER" && session.principal.role === "SUPER_ADMIN"
    if (branch && !unrestricted && branch !== session.principal.branch_id) {
      return failure(403, "BRANCH_DENIED", "This branch is unavailable.")
    }

    let body: unknown
    if (rule.body) {
      try {
        const parsed = rule.body.safeParse(await readJson(request))
        if (!parsed.success) return failure(422, "INVALID_BODY", "Invalid request data.")
        body = parsed.data
      } catch (error) {
        if (error instanceof RangeError) return failure(413, "BODY_TOO_LARGE", "Request body is too large.")
        throw error
      }
    }
    try {
      const token = await activeAccessToken(application, session)
      if (!token) {
        await clearSession(application)
        return failure(401, "AUTH_REQUIRED", "Sign in to continue.")
      }
      const response = await upstream((rule.upstreamPath ?? path) + url.search, { method: request.method, token, body, signal: request.signal })
      if (response.status === 401) await clearSession(application)
      if (!response.ok) return upstreamFailure(response)
      const data = rule.response.safeParse(await response.json().catch(() => null))
      const headers = new Headers()
      const requestId = response.headers.get("X-Request-ID")
      if (requestId) headers.set("X-Request-ID", requestId)
      if (!data.success) {
        return json({ success: false, error: { code: "INVALID_API_RESPONSE", message: "Unexpected backend response." } }, 502, headers)
      }
      return json(data.data, response.status, headers)
    } catch {
      return failure(503, "BACKEND_UNAVAILABLE", "The queue service is temporarily unavailable.")
    }
  }
}
