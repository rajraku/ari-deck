# Builds the AriDeck binary with the web UI embedded.
FROM node:22-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM golang:1.26-alpine AS go
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist ./web/dist
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /arideck ./cmd/arideck
RUN mkdir -p /data

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=go /arideck /arideck
COPY LICENSE NOTICE /licenses/
# Database and generated secret key. Mount a volume here to keep them.
COPY --from=go --chown=65532:65532 /data /data
ENV ARIDECK_DATA_DIR=/data
VOLUME /data
EXPOSE 8080
ENTRYPOINT ["/arideck"]
