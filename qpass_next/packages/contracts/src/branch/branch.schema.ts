import { z } from "zod"
import { idSchema, timezoneSchema } from "../common/primitives.schema"

export const branchSchema = z.object({
  id: idSchema,
  code: z.string(),
  name: z.string(),
  timezone: timezoneSchema,
  is_active: z.boolean(),
})

export const createBranchSchema = z.strictObject({
  code: z.string().trim().min(2).max(20).regex(/^[A-Z0-9][A-Z0-9_-]{1,19}$/),
  name: z.string().trim().refine((name) => name.length > 0 && [...name].length <= 100 && !name.includes("\0"), "Enter a branch name of up to 100 characters."),
  timezone: timezoneSchema,
})

export const updateBranchSchema = createBranchSchema.partial().refine((fields) => Object.keys(fields).length > 0, "Provide at least one change.")
export const branchStatusSchema = z.strictObject({ is_active: z.boolean() })
export type Branch = z.infer<typeof branchSchema>
