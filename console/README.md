# ThinkPixel Console

Unified user-facing web console for the ThinkPixel platform (`ThinkPixelAG`,
`ThinkPixelAR`, `ThinkPixelTG`, and `ThinkPixelLLMGW`).

## Architecture

- **Go BFF (`cmd/thinkpixel-console`)**: stateless HTTP server embedding the
  compiled React + TypeScript + Vite SPA. Holds zero database state, zero OPA
  access, zero GitHub credentials, and zero LLM provider keys.
- **Session security**: caller RS256 JWTs are verified against the configured
  OIDC issuer's JWKS and retained strictly in server memory behind an opaque
  `HttpOnly; SameSite=Strict` cookie. Browser JavaScript never receives raw
  tokens.
- **Screens**:
  - **Workspace** — Durable Sessions, streaming execution output, governed tool
    calls, inline ThinkPixelAG human approvals, live Kata compute banner,
    physical **Destroy Compute**, and seamless continuation on fresh compute.
  - **Agents** — Approved agents (AG) and governed tools (TG).
  - **Approvals** — Pending and recent human tool-invocation approvals (AG).
  - **Activity** — Governed runs (AG), tool calls (TG), and model usage (LLMGW).

## Configuration

Supply deployment settings through `THINKPIXEL_CONSOLE_CONFIG_FILE` (JSON) or
`THINKPIXEL_CONSOLE_*` environment variables:

| Variable | Purpose |
|---|---|
| `THINKPIXEL_CONSOLE_LISTEN_ADDRESS` | Listener address (default `:8080`) |
| `THINKPIXEL_CONSOLE_PUBLIC_ORIGIN` | Public URL origin |
| `THINKPIXEL_CONSOLE_COOKIE_SECURE` | `true` for HTTPS origins |
| `THINKPIXEL_CONSOLE_AG_ORIGIN` | ThinkPixelAG HTTP origin |
| `THINKPIXEL_CONSOLE_AR_ORIGIN` | ThinkPixelAR HTTP origin |
| `THINKPIXEL_CONSOLE_AR_BEARER_TOKEN_FILE` | Service bearer token file for AR |
| `THINKPIXEL_CONSOLE_AR_RUNTIME_SPEC_ID` | Approved AR runtime spec ID |
| `THINKPIXEL_CONSOLE_AR_RUNTIME_PROFILE_ID` | Approved AR runtime profile ID |
| `THINKPIXEL_CONSOLE_AR_SOURCE_KIND` | Session source kind (`empty` or `artifact`) |
| `THINKPIXEL_CONSOLE_AR_SOURCE_REFERENCE` | Artifact source reference (when `artifact`) |
| `THINKPIXEL_CONSOLE_AR_SOURCE_DIGEST` | Artifact SHA-256 digest (when `artifact`) |
| `THINKPIXEL_CONSOLE_TG_ORIGIN` | ThinkPixelTG control/read HTTP origin |
| `THINKPIXEL_CONSOLE_TG_BEARER_TOKEN_FILE` | Control/read bearer token file for TG |
| `THINKPIXEL_CONSOLE_LLMGW_ORIGIN` | ThinkPixelLLMGW HTTP origin |
| `THINKPIXEL_CONSOLE_OIDC_ISSUER` | OIDC issuer URL (with `/.well-known/openid-configuration`) |
| `THINKPIXEL_CONSOLE_OIDC_AUDIENCE` | Expected JWT audience (default `thinkpixelag`) |
| `THINKPIXEL_CONSOLE_OIDC_CA_FILE` | Optional private CA PEM bundle for OIDC issuer |
| `THINKPIXEL_CONSOLE_DEFAULT_AGENT_ID` | Default approved AG agent UUID |

## Build & Verify

```sh
cd console/web && npm install && npm run build
mkdir -p ../internal/webassets/dist && cp -r dist/* ../internal/webassets/dist/
cd .. && go test ./...
```

Build and push the multi-arch container image manually:

```sh
docker buildx build --platform linux/amd64,linux/arm64 --push \
  -t quay.io/bdobrica/thinkpixel-console:v0.1.0-alpha.1 ./console
```

## CI & Tag Releases

- `.github/workflows/ci.yml` verifies the React/TypeScript SPA build, Go formatting/vet/race tests, and multi-arch (`linux/amd64,linux/arm64`) container build on pull requests and pushes to `main`.
- `.github/workflows/release.yml` builds and pushes multi-arch images to `quay.io/bdobrica/thinkpixel-console` when pushing a semver tag matching `v*` or `console-v*` (e.g. `v0.1.0-alpha.2`, `v0.1.0`, or `console-v0.1.0`), or via manual `workflow_dispatch`.
- Repository secrets `QUAY_USERNAME` and `QUAY_PASSWORD` are required for publishing. Non-prerelease tags also update `:latest`; every publish also tags `:sha-<12-char-sha>`.
