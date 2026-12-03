import type { ApiErrorResponse } from "@qms/contracts/common/api.schema"

export class ApiError extends Error {
  constructor(
    public readonly status: number,
    public readonly code: string,
    message: string,
    public readonly requestId?: string,
    public readonly details?: NonNullable<ApiErrorResponse["error"]["details"]>,
    public readonly retryAfterMs?: number,
  ) {
    super(message)
    this.name = "ApiError"
  }
}
