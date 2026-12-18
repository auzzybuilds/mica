FROM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/mica ./cmd/mica

FROM alpine:3.20
RUN adduser -D -H -u 10001 mica
COPY --from=build /out/mica /usr/local/bin/mica
USER mica
EXPOSE 8090
ENTRYPOINT ["mica"]
CMD ["play", "--addr", "0.0.0.0:8090"]
