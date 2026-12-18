# Build stage
FROM golang:1.23-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/pocketautopilot ./cmd/pocketautopilot

# Runtime stage: include the recon tools workers may invoke.
FROM debian:bookworm-slim
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates bash curl nmap \
    && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY --from=build /out/pocketautopilot /app/pocketautopilot
EXPOSE 8787
ENTRYPOINT ["/app/pocketautopilot"]
