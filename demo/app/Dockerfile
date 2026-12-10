# Same Go base image as the operator, so the build cache is shared.
FROM golang:1.26 AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY main.go ./
RUN CGO_ENABLED=0 go build -o /app .

# distroless: no shell or package manager, runs as a non-root user.
FROM gcr.io/distroless/static:nonroot
COPY --from=builder /app /app
USER 65532:65532
ENTRYPOINT ["/app"]
