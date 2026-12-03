import { z } from "zod"
import { staffRoleSchema } from "../auth/principal.schema"
import { countSchema, idSchema, timestampSchema } from "../common/primitives.schema"

export const userSchema = z.object({
  id: idSchema,
  branch_id: idSchema.nullable(),
  username: z.string(),
  display_name: z.string(),
  role: staffRoleSchema,
  is_active: z.boolean(),
  token_version: countSchema,
  created_at: timestampSchema,
  updated_at: timestampSchema,
})
export type User = z.infer<typeof userSchema>
