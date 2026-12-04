# Frontend guidelines

## Application code

- Put route entry points and route-level loading/error boundaries in `apps/<app>/src/app`.
- Keep business-facing screens and their orchestration in `src/features/<feature>`.
- Put app-only navigation, headers and other layout pieces in `src/components`.
- Put server-only environment parsing and helpers in `src/lib/server`.
- Share reusable visual components through `@qms/ui`; share wire contracts through `@qms/contracts`.
- Use package subpath imports such as `@qms/ui/components/button`. Do not reach across workspace folders with relative imports.

## API and forms

- Use native `fetch` through `@qms/api-client`; all browser requests are same-origin and include credentials by default.
- Validate requests and responses with the shared Zod schemas. Do not infer backend behavior that is not represented by the Go API.
- Use React Hook Form for form state and the Zod resolver for schema validation.
- Show loading, empty, error and retry states. Keep backend errors actionable without displaying internal tokens or stack traces.
- Keep forms keyboard-operable, associate each field with its label, and render validation errors with `role="alert"`.

## UI and accessibility

- Use semantic theme tokens and shared primitives. Do not add a second component system or hardcode brand colors in feature screens.
- Preserve visible focus, clear labels, sufficient contrast and readable status text. Color alone must not communicate ticket status.
- Use `Intl` for local date, time and number formatting unless a specialized calculation justifies a dependency.
- Respect reduced motion and keep queue display animation subtle. TV text must remain legible at a distance.

## Changes and verification

- Keep app-specific environment variables in that app's `.env.example` and update the corresponding docs when the interface changes.
- Run `pnpm lint`, `pnpm typecheck`, `pnpm test` and `pnpm build` before release. Use `pnpm format:check` to check formatting.
- E2E tests that call a live Go service must use a dedicated disposable test environment and runtime-provided credentials.
