FROM golang:1.25-alpine AS builder
WORKDIR /app
COPY . .
RUN go build -o /server .


FROM alpine:latest
WORKDIR /
COPY --from=builder /server /server
EXPOSE 8080
CMD ["/server"]