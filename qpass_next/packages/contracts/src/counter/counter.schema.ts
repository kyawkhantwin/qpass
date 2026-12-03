import { z } from "zod"
import { idSchema, timestampSchema } from "../common/primitives.schema"
import { serviceSchema } from "../service/service.schema"

export const counterStatusSchema = z.enum(["CLOSED", "OPEN", "PAUSED"])
const serviceSummarySchema = serviceSchema.pick({
  id: true, name: true, name_mm: true, prefix: true, is_active: true,
})

export const counterSchema = z.object({
  id: idSchema,
  branch_id: idSchema,
  user_id: idSchema.nullable(),
  code: z.string(),
  name: z.string(),
  status: counterStatusSchema,
  is_active: z.boolean(),
  service_ids: z.array(idSchema).nullable().transform((ids) => ids ?? []),
  services: z.array(serviceSummarySchema).optional(),
  created_at: timestampSchema,
  updated_at: timestampSchema,
})
export type Counter = z.infer<typeof counterSchema>
