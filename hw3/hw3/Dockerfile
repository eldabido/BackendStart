ARG GO_VERSION=1.26
FROM golang:${GO_VERSION}-alpine AS build
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
COPY internal/ ./internal/
RUN CGO_ENABLED=0 go build -trimpath -o /task-service .

FROM scratch
COPY --from=build /task-service /task-service
USER 65532:65532
EXPOSE 8000
ENTRYPOINT ["/task-service"]
