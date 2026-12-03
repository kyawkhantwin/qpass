# Frontend verification

From the frontend workspace, install dependencies with `pnpm install`, then install Chromium with `pnpm exec playwright install chromium`. Run `pnpm lint`, `pnpm typecheck`, `pnpm build` and `pnpm test:e2e`.

The Playwright configuration starts the three local Next.js development servers. The default checks exercise protected pages, unauthenticated reads, cross-origin sign-in and route allowlists. These checks do not require live Go credentials.

## Live queue test

Use a dedicated Go and PostgreSQL test environment containing an admin, a cashier assigned to an idle counter, a counter service, a TV device and a kiosk device. The branch and service should start with an empty queue. The test creates and completes a real ticket. The TV deployment needs its normal credentials file and setup code. The Go WebSocket origin configuration must allow the local display origin.

Configure the frontend test applications through each app's environment file. For the live test, set these variables in the test runner environment and run `pnpm test:e2e`.

- `QMS_RUN_LIVE_E2E=1`
- `QMS_E2E_GO_ORIGIN`
- `QMS_E2E_ADMIN_USERNAME` and `QMS_E2E_ADMIN_PASSWORD`
- `QMS_E2E_OPERATOR_USERNAME` and `QMS_E2E_OPERATOR_PASSWORD`
- `QMS_E2E_DISPLAY_CODE`
- `QMS_E2E_KIOSK_ID` and `QMS_E2E_KIOSK_SECRET`
- `QMS_E2E_BRANCH_ID` and `QMS_E2E_SERVICE_ID`

The live test disables trace, video and screenshots. Its fixture credentials are supplied at runtime.
