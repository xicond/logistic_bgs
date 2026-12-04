# Gateway Security & CVE Mitigation Record

## Image: `dhi.io/haproxy:3` (Debian 13 Trixie)

Status: **Mitigated / Not Affected in Runtime** (pending upstream `dhi.io/haproxy:3` image rebuild with Debian security patches).

### Tracked CVEs

| Package | Current Version | Fixed Version | CVE | Runtime Exposure in Gateway |
| --- | --- | --- | --- | --- |
| `glibc` | `2.41-12+deb13u4+dhi1` | `2.41-12+deb13u5` | `CVE-2026-19499` | Not reachable: `strfmon` / `strfmon_l` monetary formatting is not called by HAProxy or `check_auth.lua` on HTTP/gRPC client input. |
| `glibc` | `2.41-12+deb13u4+dhi1` | `2.41-12+deb13u5` | `CVE-2026-5435` | Not reachable: legacy DNS TSIG printing functions (`ns_printrrf`, `ns_printrr`, `fp_nquery`) are not used; `resolvers docker` only queries internal `127.0.0.11:53`. |
| `zlib` | `1:1.3.dfsg+really1.3.1-1+deb13u0+dhi4` | `1:1.3.dfsg+really1.3.1-1+deb13u1` | `CVE-2026-85091` | Not reachable: `gz_write()` file-write error path is not used; HTTP compression (`compression algo gzip`) is disabled in `haproxy.cfg`. |
| `zlib` | `1:1.3.dfsg+really1.3.1-1+deb13u0+dhi4` | `1:1.3.dfsg+really1.3.1-1+deb13u1` | `CVE-2026-76844` | Not reachable: `gz_write()` file-write error path is not used; HTTP compression (`compression algo gzip`) is disabled in `haproxy.cfg`. |
| `openssl` | `3.5.9-1~deb13u1+dhi2` | `not fixed` (upstream `3.5.10`) | `CVE-2026-84786` | Not reachable: affects DANE-enabled TLS clients (`PKIX-TA`/`PKIX-EE` + `DANE-TA`). Gateway only uses plain HTTP/h2c (`bind *:80`, `http://` backends & Lua subrequests) with no TLS/DANE client verification. |
| `openssl` | `3.5.9-1~deb13u1+dhi2` | `not fixed` (upstream `3.5.10`) | `CVE-2026-107494` | Not reachable: affects OpenSSL QUIC stack (`RETIRE_CONNECTION_ID` queue). Gateway only binds TCP port 80 (`protocol: tcp`); QUIC / HTTP/3 (`quic4@` / UDP) is not enabled. |

### Compensating Controls Applied

- `read_only: true` enabled on `gateway` service in `production/docker-stack.gateway.yml` with `tmpfs` mounted at `/tmp` only (required for `stats socket /tmp/haproxy.sock`), plus `memory: 512M` limit.
- `compression algo gzip` remains disabled in `production/gateway/haproxy.cfg`.
- DNS `resolvers docker` remains restricted to internal Docker DNS `127.0.0.11:53`.
- No TLS/DANE client connections and no QUIC/HTTP/3 listeners (`quic4@` / UDP) are enabled on the gateway.

### Next Action

Rebuild and redeploy `gateway` with `docker pull dhi.io/haproxy:3` once Docker publishes the patched `dhi.io/haproxy:3` image containing `glibc >= 2.41-12+deb13u5`, `zlib >= 1:1.3.dfsg+really1.3.1-1+deb13u1`, and `openssl >= 3.5.10` (or Debian backport).
