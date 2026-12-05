FROM golang:1.26 AS build
WORKDIR /app
COPY go.mod .
COPY main.go .
RUN CGO_ENABLED=0 go build -o checkout .

FROM scratch
COPY --from=build /app/checkout /checkout
EXPOSE 8080
ENTRYPOINT ["/checkout"]