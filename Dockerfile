FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG TARGETOS TARGETARCH VERSION=dev
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w -X main.version=$VERSION" -o /out/xpeng-bridge ./cmd/xpeng-bridge \
 && mkdir -m 700 /out/data && mkdir /out/grafana

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /out/xpeng-bridge /xpeng-bridge
COPY --from=build --chown=65532:65532 /out/data /data
COPY --from=build --chown=65532:65532 /out/grafana /grafana
USER 65532:65532
VOLUME /data
EXPOSE 8080
ENTRYPOINT ["/xpeng-bridge"]
