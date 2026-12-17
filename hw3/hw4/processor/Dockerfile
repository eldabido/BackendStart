ARG GO_VERSION=1.26
FROM golang:${GO_VERSION}-alpine AS build
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download
COPY internal/ ./internal/
COPY processor/ ./processor/
RUN CGO_ENABLED=0 go build -trimpath -o /image-processor ./processor

FROM scratch
COPY --from=build /image-processor /image-processor
USER 65532:65532
ENTRYPOINT ["/image-processor"]
