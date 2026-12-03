import { z } from "zod"
import { countSchema, dateSchema, idSchema, timestampSchema } from "../common/primitives.schema"

export const serviceSchema = z.object({
  id: idSchema,
  branch_id: idSchema,
  name: z.string(),
  name_mm: z.string().optional(),
  prefix: z.string(),
  display_order: z.number().int(),
  is_active: z.boolean(),
  last_number: countSchema,
  last_sequence_date: dateSchema.optional(),
  created_at: timestampSchema,
  updated_at: timestampSchema,
})
export type Service = z.infer<typeof serviceSchema>
