FROM golang:1.24.2-alpine AS build
WORKDIR /src
RUN apk add --no-cache nasm
COPY go.mod go.sum ./
COPY cmd ./cmd
COPY internal ./internal
COPY pkg ./pkg
RUN CGO_ENABLED=0 go build -o /runner ./cmd \
    && nasm -f bin internal/vm/smoke/boot.asm -o /boot.bin

FROM ubuntu:24.04
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
RUN sed -i 's|http://|https://|g' /etc/apt/sources.list.d/ubuntu.sources \
    && apt-get -o Acquire::Retries=3 update && apt-get install -y --no-install-recommends \
    cloud-image-utils genisoimage git iproute2 libvirt-clients nftables openssh-client qemu-utils \
    && rm -rf /var/lib/apt/lists/*
COPY --from=build /runner /usr/local/bin/runner
COPY --from=build /boot.bin /app/boot.bin
ENTRYPOINT ["/usr/local/bin/runner"]
CMD ["serve"]
