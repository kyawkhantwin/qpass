# QMS web

This pnpm workspace contains the Admin, Cashier and Display Next.js applications. The Go backend and Kotlin kiosk are sibling projects; their business logic is not reproduced here.

| Application | Workspace      | Local port |
| ----------- | -------------- | ---------- |
| Admin       | `apps/admin`   | 3000       |
| Cashier     | `apps/cashier` | 3001       |
| Display     | `apps/display` | 3002       |

## Development

From this directory, use Node.js 22 or 24 and pnpm 10.15.0. Copy each app's `.env.example` to `.env.local`, set a unique `SESSION_ENCRYPTION_KEY`, and configure its app origin and Go API origin. Run `pnpm install --frozen-lockfile` to install the pinned workspace dependencies. Run `pnpm dev` for all apps, or use `pnpm dev:admin`, `pnpm dev:cashier` or `pnpm dev:display` individually.

The Admin Portal includes branch, service, counter and user configuration, queue history and reporting. The Cashier Portal is a queue counter operator workspace and reconciles after WebSocket notifications. The TV accepts a protected installer code and reads branch-scoped Go snapshots and notifications. All three share the shadcn/ui primitives and design tokens in `packages/ui`. See [Go API integration](docs/api-integration.md) for confirmed backend routes and payload gaps, and [deployment](docs/deployment.md) for environment and image configuration.

Each workspace has a standalone build, selected through `pnpm build:admin`, `pnpm build:cashier` or `pnpm build:display`. The deployment templates under `deploy` use Turbo prune and Next standalone output. Run `pnpm lint`, `pnpm typecheck`, `pnpm test` and `pnpm build` before release.
