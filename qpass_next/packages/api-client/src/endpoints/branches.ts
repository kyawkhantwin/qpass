import type { z } from "zod"
import { branchSchema, createBranchSchema } from "@qms/contracts/branch/branch.schema"
import { apiSuccessSchema } from "@qms/contracts/common/api.schema"
import { paginatedResponseSchema } from "@qms/contracts/common/pagination.schema"
import { request } from "../browser"

export const branchesApi = {
  list(page: number, pageSize: number, signal: AbortSignal) {
    const params = new URLSearchParams({ page: String(page), page_size: String(pageSize) })
    return request("/api/admin/branches?" + params, paginatedResponseSchema(branchSchema), { signal })
  },
  create(input: z.input<typeof createBranchSchema>, csrfToken: string) {
    return request("/api/admin/branches", apiSuccessSchema(branchSchema), { method: "POST", json: input, csrfToken })
  },
  update(id: string, input: z.input<typeof createBranchSchema>, csrfToken: string) {
    return request("/api/admin/branches/" + encodeURIComponent(id), apiSuccessSchema(branchSchema), { method: "PATCH", json: input, csrfToken })
  },
  setActive(id: string, isActive: boolean, csrfToken: string) {
    return request("/api/admin/branches/" + encodeURIComponent(id) + "/status", apiSuccessSchema(branchSchema), { method: "PATCH", json: { is_active: isActive }, csrfToken })
  },
}
