# Build from the repo root so the runbooks can be copied in:
#   docker build -f mcp-server/Dockerfile -t kube-autopilot-mcp:dev .
FROM golang:1.26 AS builder
WORKDIR /src
COPY mcp-server/go.mod mcp-server/go.sum ./
RUN go mod download
COPY mcp-server/*.go ./
RUN CGO_ENABLED=0 go build -trimpath -o /mcp-server .

FROM gcr.io/distroless/static:nonroot
COPY --from=builder /mcp-server /mcp-server
COPY docs/runbooks /runbooks
USER 65532:65532
ENTRYPOINT ["/mcp-server"]
