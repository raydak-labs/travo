# 0046 Orval generates the TypeScript client

Status: proposed; replaces the generator of [0003](0003-api-and-client-generation.md) and [0041](0041-tanstack-query.md)

## Context

`@hey-api/openapi-ts` 0.99.0 crashes on TypeScript 7 and is the last blocker for the update ([0004](0004-frontend-stack.md)). Orval runs on TypeScript 7.

## Decision

Orval (`web/orval.config.ts`) generates operations, types and query keys into `web/src/lib/api/gen/index.ts`. Orval has no client object, so `web/src/lib/api/transport.ts` owns what Hey API's client did:

- `Client` holds the base URL, the fetch and two hooks. `api/client.ts` adds the CSRF and session-expiry hooks to the default client; `scopedAPIClient()` has neither. A call takes its client as an option: `getWiFi({ signal, client })`.
- Every operation resolves to `{ data, error, response }` and never rejects (`mutator.inferred`), so the wrappers in `api/` keep their error mapping.
- The dashboard stream uses `eventsource-parser`: Orval's stream yields the data without the event name, and every dashboard event depends on its name.

Settings in `orval.config.ts` that fail silently when removed:

- `urlEncodeParameters`: path parameters go into the URL unencoded.
- `useOperationIdAsQueryKey`: keys become whole URLs, so `getGetSystemLogQueryKey()` no longer invalidates the log queries with parameters.
- `binaryUploads`: Huma's `contentEncoding: binary` makes an upload field a `string`.

There is no runtime validation, as before ([0031](0031-runtime-validation-only-where-needed.md)).

## Consequences

- Path parameters, body and query are positional: `setClientAlias(mac, { alias })`.
- Query keys are named after the operation: `getGetWiFiQueryKey()`, `getListClientsQueryKey()`.
- Fixed-length arrays are `T[]`, not tuples: an indexed read may be `undefined`.
- Error bodies are typed once, as `ApiError`, not per operation.
- The transport is our code: `transport.test.ts` runs real generated operations through it.
