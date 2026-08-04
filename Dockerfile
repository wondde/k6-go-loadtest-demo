FROM golang:1.22-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
RUN go build -o /out/k6-demo ./cmd/server

FROM alpine:3.20
RUN adduser -D -H app
USER app
COPY --from=build /out/k6-demo /usr/local/bin/k6-demo
EXPOSE 8080
ENTRYPOINT ["k6-demo"]
