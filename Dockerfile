FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG TARGETOS TARGETARCH VERSION=dev
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w -X main.version=$VERSION" -o /out/xpeng-bridge ./cmd/xpeng-bridge \
 && mkdir -m 700 /out/data && mkdir /out/grafana
# The licenses of what is in the program, which must come with every copy of it
RUN mkdir /out/licenses && cp LICENSE NOTICE /out/licenses/ && cp "$(go env GOROOT)/LICENSE" /out/licenses/go.txt \
 && go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Dir}}{{end}}{{end}}' ./cmd/xpeng-bridge | sort -u | while read -r path dir; do \
      mkdir -p "/out/licenses/$path" && find "$dir" -maxdepth 1 -type f \( -name 'LICENSE*' -o -name 'NOTICE*' -o -name 'e[dp]l-v*' \) -exec cp {} "/out/licenses/$path/" \; || exit 1; done

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /out/xpeng-bridge /xpeng-bridge
COPY --from=build /out/licenses /licenses
COPY --from=build --chown=65532:65532 /out/data /data
COPY --from=build --chown=65532:65532 /out/grafana /grafana
USER 65532:65532
VOLUME /data
EXPOSE 8080
ENTRYPOINT ["/xpeng-bridge"]
