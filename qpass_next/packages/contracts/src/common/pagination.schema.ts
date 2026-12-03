import { z } from "zod"
import { apiSuccessSchema } from "./api.schema"

export const paginationSchema = z.object({
  page: z.number().int().positive(),
  page_size: z.number().int().positive(),
  total: z.number().int().nonnegative(),
  total_pages: z.number().int().nonnegative(),
})

export function paginatedResponseSchema<T extends z.ZodType>(item: T) {
  return apiSuccessSchema(z.array(item)).extend({ pagination: paginationSchema })
}

export const listPaginationSchema = z.object({
  page: z.number().int().min(1).max(1_000_000).catch(1),
  pageSize: z.number().int().min(1).max(100).catch(20),
})
