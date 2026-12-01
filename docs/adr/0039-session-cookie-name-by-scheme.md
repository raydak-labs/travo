# 0039 Session cookie name by scheme

Status: accepted (#295); changes the cookie rule of [0016](0016-self-signed-https.md) and the "nothing may depend on the scheme except `Secure`" rule of [invariants](../invariants.md) §3

## Context

Since [0016](0016-self-signed-https.md) the daemon serves the same handler over HTTP and HTTPS, and the session cookie `tg_session` is `Secure` when issued over TLS. Browsers do not let a non-secure page set a cookie whose name matches an existing `Secure` cookie (RFC 6265bis "leave secure cookies alone"). A browser that signed in over `https://<router>/` therefore silently refused the `tg_session` of a later sign-in over `http://<router>/`: the login answered 200, the next request carried no cookie and answered 401, and the login page came back with no message.

## Decision

- The session cookie is named by scheme: `__Host-tg_session` over TLS, `tg_session` over plain HTTP. One function (`sessionCookieName` in `internal/api/middleware.go`) picks the name from "did the request arrive over TLS"; nothing else spells either name.
- The gate reads only the name of the request's scheme. A request over HTTPS that carries only `tg_session`, or over HTTP that carries only `__Host-tg_session`, is 401 `unauthenticated` like a request without a cookie.
- All other cookie attributes stay: `Path=/`, `HttpOnly`, `SameSite=Strict`, no `Domain`, `Secure` over TLS only. The `__Host-` prefix requires `Secure`, `Path=/` and no `Domain`, which the TLS cookie already has.
- Login, first-run setup and password change set the cookie of the request's scheme; logout clears only that one.
- The AdGuard proxy ([0006](0006-adguard-package-and-topology.md)) follows the same rule: `:3001` accepts `tg_session`, `:3443` accepts `__Host-tg_session`. It strips both names from every request it forwards, so no Travo session token reaches AdGuard Home, including a leftover cookie of the other scheme.
- OpenAPI 3.1 `apiKey` takes one name: `cookieAuth` declares `tg_session` and its description names `__Host-tg_session` for HTTPS. Browsers send cookies on their own, so the generated client does not change.
- When a login or the first-run setup answers 200 but the follow-up `GET /api/v1/auth/session` answers 401, the UI says the browser did not keep the session instead of staying silent. Only a 401 counts; any other answer keeps the sign-in. After setup the password is set, so the user lands on the login page, which says so and asks to sign in; it never asks to repeat setup. Password change has no check: its user is already signed in with a cookie the browser kept.

## Consequences

- Signing in over HTTP after HTTPS (and the other way round) works in one browser without clearing cookies.
- The sessions of the two schemes are independent browser cookies: signing in over one does not sign in over the other, and logging out of one leaves the other. Over HTTPS first this was already true, because a `Secure` cookie is never sent over HTTP. Over HTTP first it is new: the non-secure `tg_session` used to reach the HTTPS pages and the `:3443` proxy as well, and now a sign-in over HTTPS is needed there.
- A cookie set over plain HTTP is never read over HTTPS: the HTTPS gate reads only `__Host-tg_session`, which a plain HTTP page cannot set.
- A browser that holds a `Secure` `tg_session` from a Travo older than this change still blocks a sign-in over HTTP until that cookie expires (at most 24 h, `auth.Lifetime`) or the user clears the site's cookies. A plain HTTP response cannot delete a `Secure` cookie; the login and setup errors of this change name the fix.
