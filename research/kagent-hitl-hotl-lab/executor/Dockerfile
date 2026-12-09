ARG GO_BUILD_IMAGE=golang:1.27.3-alpine@sha256:fa3d596898d9f126af7c01d14ee7597bab3f39cccf392ef36b69fe77cd681f18
FROM ${GO_BUILD_IMAGE} AS build
WORKDIR /src
COPY go.mod *.go ./
COPY modeleval ./modeleval
COPY operatorui ./operatorui
COPY cmd ./cmd
COPY testdata ./testdata
RUN go test ./... && CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o /out/lab .
FROM scratch
COPY --from=build /out/lab /lab
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
USER 65532:65532
ENTRYPOINT ["/lab"]
