import { z } from "zod"
import { countSchema, dateSchema, idSchema, timezoneSchema } from "../common/primitives.schema"

const counts = z.object({
  total: countSchema, waiting: countSchema, called: countSchema, serving: countSchema,
  completed: countSchema, skipped: countSchema, cancelled: countSchema,
})
const duration = z.number().nonnegative()
export const dashboardSchema = z.object({
  branch_id: idSchema,
  business_date: dateSchema,
  timezone: timezoneSchema,
  tickets: counts,
  unresolved_previous_days: countSchema,
  counters: z.object({ total: countSchema, active: countSchema, open: countSchema, paused: countSchema, closed: countSchema }),
  services: z.array(z.object({
    service_id: idSchema, name: z.string(), prefix: z.string(),
    waiting_count: countSchema, serving_count: countSchema, completed_count: countSchema,
  })).nullable().transform((rows) => rows ?? []),
})
export const summarySchema = z.object({
  branch_id: idSchema, timezone: timezoneSchema, from_date: dateSchema, to_date: dateSchema,
  tickets: counts, avg_wait_seconds: duration, avg_service_seconds: duration,
  services: z.array(z.object({
    service_id: idSchema, service_name: z.string(), prefix: z.string(), total_tickets: countSchema,
    completed_tickets: countSchema, skipped_tickets: countSchema, cancelled_tickets: countSchema,
    avg_wait_seconds: duration, avg_service_seconds: duration,
  })).nullable().transform((rows) => rows ?? []),
  counters: z.array(z.object({
    counter_id: idSchema, counter_code: z.string(), counter_name: z.string(),
    called_count: countSchema, completed_count: countSchema, skipped_count: countSchema,
    avg_service_seconds: duration,
  })).nullable().transform((rows) => rows ?? []),
  peak_hours: z.array(z.object({ hour: z.number().int().min(0).max(23), ticket_count: countSchema })).nullable().transform((rows) => rows ?? []),
})
export const reportRangeSchema = z.strictObject({ branch_id: idSchema.optional(), from: dateSchema, to: dateSchema })
  .refine(({ from, to }) => from <= to, { path: ["to"], message: "End date must be on or after the start date." })
