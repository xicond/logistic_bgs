FROM haproxy:2.8-alpine

USER root

RUN (sed -i 's/dl-cdn.alpinelinux.org/dl-4.alpinelinux.org/g' /etc/apk/repositories || true) && \
    apk add --no-cache bash curl ca-certificates && \
    mkdir -p /usr/local/etc/haproxy/maps

COPY haproxy.cfg /usr/local/etc/haproxy/haproxy.cfg
COPY check_auth.lua /usr/local/etc/haproxy/check_auth.lua
COPY maps/ /usr/local/etc/haproxy/maps/
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh

HEALTHCHECK --interval=10s --timeout=3s --retries=3 \
  CMD curl -f http://127.0.0.1/gateway-healthz || exit 1

# Expose Port 80 only (HTTP/1.1 & h2c)
EXPOSE 80

ENTRYPOINT ["/entrypoint.sh"]
CMD ["haproxy", "-W", "-db", "-f", "/usr/local/etc/haproxy/haproxy.cfg"]
