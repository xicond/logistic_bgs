FROM dhi.io/haproxy:3

COPY haproxy.cfg /usr/local/etc/haproxy/haproxy.cfg
COPY check_auth.lua /usr/local/etc/haproxy/check_auth.lua
COPY maps/ /usr/local/etc/haproxy/maps/
COPY healthcheck /usr/local/bin/healthcheck

HEALTHCHECK --interval=10s --timeout=3s --retries=3 \
  CMD ["/usr/local/bin/healthcheck", "http://127.0.0.1/gateway-healthz"]

# Expose Port 80 only (HTTP/1.1 & h2c)
EXPOSE 80

CMD ["-W", "-db", "-f", "/usr/local/etc/haproxy/haproxy.cfg"]
