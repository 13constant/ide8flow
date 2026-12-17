FROM golang:1.27-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download && go mod verify
COPY main.go ./
COPY backend ./backend
COPY web ./web
COPY agentkit ./agentkit
RUN CGO_ENABLED=0 go build -mod=readonly -trimpath -ldflags="-s -w" -o /out/ide8flow . \
    && mkdir -p /out/data /out/tmp \
    && chmod 0700 /out/data /out/tmp

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build --chown=10001:10001 /out/data /data
COPY --from=build --chown=10001:10001 /out/tmp /tmp
COPY --from=build /out/ide8flow /ide8flow
COPY LICENSE NOTICE /licenses/
USER 10001:10001
ENV IDE8FLOW_ADDR=0.0.0.0:8080 IDE8FLOW_DATA=/data/workspace.json
EXPOSE 8080
ENTRYPOINT ["/ide8flow"]
