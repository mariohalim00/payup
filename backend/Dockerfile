FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /payup ./cmd/server && CGO_ENABLED=0 go build -o /migrate ./cmd/migrate

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tesseract-ocr tesseract-ocr-data-eng tesseract-ocr-data-jpn tesseract-ocr-data-chi_sim tesseract-ocr-data-chi_tra
WORKDIR /app
COPY --from=build /payup /app/payup
COPY --from=build /migrate /app/migrate
COPY migrations /app/migrations
COPY openapi.yaml /app/openapi.yaml
EXPOSE 8080
CMD ["/app/payup"]
