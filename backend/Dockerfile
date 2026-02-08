# syntax=docker/dockerfile:1

FROM golang:1.22 AS build
WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/server ./

FROM debian:bookworm-slim

# LibreOffice for Office -> PDF conversion (PPTX/DOCX/XLSX)
RUN apt-get update \
  && apt-get install -y --no-install-recommends \
    ca-certificates \
    libreoffice \
  && rm -rf /var/lib/apt/lists/*

ENV PORT=8080
ENV SOFFICE_PATH=/usr/bin/soffice

WORKDIR /app
COPY --from=build /out/server /app/server

EXPOSE 8080
CMD ["/app/server"]
