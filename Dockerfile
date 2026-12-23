FROM golang:1.25 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=0.0.0-dev
ARG COMMIT=unknown
ARG DATE=unknown
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w \
      -X github.com/eclipse-slm/driver-tcpip/internal/version.Version=${VERSION} \
      -X github.com/eclipse-slm/driver-tcpip/internal/version.Commit=${COMMIT} \
      -X github.com/eclipse-slm/driver-tcpip/internal/version.Date=${DATE}" \
      -o /out/driver-tcpip ./cmd/driver-tcpip

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/driver-tcpip /driver-tcpip
EXPOSE 18081 18082
ENTRYPOINT ["/driver-tcpip"]
