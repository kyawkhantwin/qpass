import { z } from "zod"

export const fieldErrorSchema = z.object({
  field: z.string(),
  code: z.string(),
  message: z.string(),
})

export const apiErrorSchema = z.object({
  success: z.literal(false),
  error: z.object({
    code: z.string(),
    message: z.string(),
    details: z.array(fieldErrorSchema).nullish(),
  }),
  request_id: z.string().optional(),
})

export function apiSuccessSchema<T extends z.ZodType>(data: T) {
  return z.object({
    success: z.literal(true),
    data,
    request_id: z.string().optional(),
  })
}

export type ApiErrorResponse = z.infer<typeof apiErrorSchema>
