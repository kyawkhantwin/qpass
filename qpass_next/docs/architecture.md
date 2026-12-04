# Frontend architecture

The frontend workspace contains three deployable Next.js applications and build-time shared packages. The native Go API remains the authority for authentication, permissions, branch isolation, queue state and business rules. The Kotlin kiosk is outside this workspace.

```mermaid
flowchart TD
  A[Admin :3000] --> BFF[Next.js BFF routes]
  C[Cashier :3001] --> BFF2[Next.js BFF routes]
  D[Display :3002] --> BFF3[Next.js BFF routes]
  BFF --> Go[Go API :8080]
  BFF2 --> Go
  BFF3 --> Go
  A --> Shared[Shared workspace packages]
  C --> Shared
  D --> Shared
  Shared --> Contracts[Contracts and schemas]
  Shared --> UI[UI and design tokens]
  Shared --> Query[Query and realtime clients]
```

Each app owns its routes, layout, environment, authentication boundary and standalone build. `packages/*` are source packages imported during the app build; none is deployed as an HTTP service. REST requests pass through same-origin Next.js route handlers. Browser JavaScript never receives the Go access token. WebSockets use a short-lived, single-use ticket obtained through the BFF.

## Workspace boundaries

- Apps may import `@qms/*` packages. Packages must not import from apps.
- Apps must not import code from another app.
- Contracts contain framework-free Zod schemas and inferred types.
- `@qms/api-client` contains browser requests and typed endpoint functions.
- `@qms/auth` contains server-only session and BFF forwarding code.
- `@qms/query` owns the QueryClient defaults and provider.
- `@qms/realtime` owns the browser WebSocket lifecycle and event validation.
- `@qms/ui` owns presentation primitives and tokens; it has no queue business rules.

The root workspace lockfile pins dependency resolution. A deployment selects one app with `APP_NAME=admin`, `cashier` or `display` and builds its standalone Next output.

## Applications

- **Admin** configures branches, services, counters and users, and monitors branch queues and reports.
- **Cashier** is a counter operator workspace for calling and processing queue tickets. It is not a financial POS.
- **Display** presents the branch's live calls and can announce them. The installer code activates a provisioned Go device; this app does not implement device pairing or queue rules.

See [state management](state-management.md), [authentication](authentication.md), [WebSocket behavior](websocket.md), [design system](design-system.md) and [deployment](deployment.md) for the operational contracts.
