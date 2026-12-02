# agora-gemini-4-live-translate-go: Go backend for Gemini 4 Live Translate (EAP)
# Build stage
FROM golang:1.23-bookworm AS build

WORKDIR /src

COPY server/go.mod server/go.sum ./
RUN go mod download

COPY server/ ./
RUN CGO_ENABLED=0 go build -o /out/agora-gemini-4-live-translate-go .

# Runtime stage
FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=build /out/agora-gemini-4-live-translate-go /agora-gemini-4-live-translate-go

EXPOSE 8000

ENTRYPOINT ["/agora-gemini-4-live-translate-go"]
