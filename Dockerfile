FROM scratch
LABEL org.opencontainers.image.source="https://github.com/0x04-GuiltySpark/lemongate" \
      org.opencontainers.image.description="Secure LAN access for native Lemonade Server" \
      org.opencontainers.image.licenses="MIT"
COPY dist/container/lemongate /usr/local/bin/lemongate
COPY dist/container/lemongate-adapter /usr/local/bin/lemongate-adapter
COPY dist/container/authcrunch /usr/local/bin/authcrunch
COPY dist/container/licenses/ /usr/share/licenses/lemongate/
COPY dist/container/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY dist/container/state/ /state/
USER 0:0
VOLUME /state
EXPOSE 8443
ENTRYPOINT ["/usr/local/bin/lemongate"]
CMD ["run", "--state", "/state"]
