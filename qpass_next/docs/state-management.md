# State management

Use one owner for each kind of state.

| State                                               | Owner                                                                                              |
| --------------------------------------------------- | -------------------------------------------------------------------------------------------------- |
| Queue tickets, current ticket, users and reports    | TanStack Query                                                                                     |
| Authenticated principal and Go access token         | Encrypted, server-only session; browser receives only display-safe principal data and a CSRF token |
| Search, filters and table pagination                | `nuqs` URL query parameters                                                                        |
| Form fields and submission state                    | React Hook Form                                                                                    |
| Validation rules and wire shapes                    | Shared Zod schemas                                                                                 |
| TV mute preference and WebSocket connection status  | Small Zustand stores in the display feature                                                        |
| Short-lived view-only state, such as an open editor | Component state                                                                                    |

Never persist auth tokens or queue tickets in local storage or Zustand. A WebSocket event is an invalidation signal, not a second source of ticket state. After a successful counter mutation, invalidate the counter query key and let the backend snapshot become authoritative.

The shared QueryClient retries transient server/network failures with a bounded backoff, avoids retries for client errors and mutations, refetches on reconnect/focus, and clears cached data when the BFF reports an expired session. Query Devtools appear only in development.
