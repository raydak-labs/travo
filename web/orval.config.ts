import { defineConfig, type OpenApiDocument } from 'orval';

/** `getIPv6Settings` -> `getIpv6Settings`: the wrappers in `src/lib/api` use the upper-case names. */
function operationName({ operationId = '' }: { operationId?: string }): string {
  return operationId
    .replace('IPv6', 'Ipv6')
    .replace(/LEDs|[A-Z]{2,}(?=[A-Z][a-z]|$)/g, (word) => word[0] + word.slice(1).toLowerCase());
}

/** Huma marks uploads `contentEncoding: binary`, which Orval types as `string` instead of `Blob`. */
function binaryUploads(spec: OpenApiDocument): OpenApiDocument {
  return JSON.parse(JSON.stringify(spec), (_key, value) => {
    if (value?.format === 'binary') delete value.contentEncoding;
    return value;
  });
}

export default defineConfig({
  travo: {
    input: { target: './openapi.json', override: { transformer: binaryUploads } },
    output: {
      target: './src/lib/api/gen/index.ts',
      client: 'svelte-query',
      httpClient: 'fetch',
      clean: true,
      // Off by default: an id with `/` or `?` in it would change the path.
      urlEncodeParameters: true,
      override: {
        operationName,
        useTypeOverInterfaces: true,
        // `inferred` keeps the `{ data, error, response }` result of `apiRequest`.
        mutator: { path: './src/lib/api/transport.ts', name: 'apiRequest', inferred: true },
        fetch: { includeHttpResponseReturnType: false },
        // `['getWiFi']` instead of the URL, so a key without parameters invalidates every variant.
        query: { useOperationIdAsQueryKey: true },
      },
    },
  },
});
