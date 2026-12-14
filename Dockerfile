FROM golang:1.22 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -o /scheduler .

FROM debian:bookworm-slim
WORKDIR /app
RUN mkdir /data && chown 65532:65532 /data
COPY --from=build /scheduler /app/scheduler
COPY web /app/web
ENV TODO_PORT=7540 TODO_DBFILE=/data/scheduler.db
EXPOSE 7540
USER 65532:65532
CMD ["/app/scheduler"]
