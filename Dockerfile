# syntax=docker/dockerfile:1

# pictag, ExifTool and Ollama in one image. The image has no model: the
# container downloads it when it runs, to /models. Mount a volume or a
# folder on /models to keep it. Set OLLAMA_HOST to use an Ollama server
# that runs elsewhere.
#
# The last stage only copies files onto the Ollama image (COPY --link, no
# RUN). So the build needs no emulation for other platforms, and a push
# does not download the Ollama image.

ARG OLLAMA_VERSION=0.40.21

FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w" -o /out/usr/local/bin/pictag .

# ExifTool is pure Perl. The Perl of the Ubuntu base image runs it.
FROM --platform=$BUILDPLATFORM alpine:3 AS exiftool
ARG EXIFTOOL_VERSION=13.67
ARG EXIFTOOL_SHA256=ba74e26326d4db376c06a3496db4f53bf28d99e17c8209bcc10c1431d5901437
RUN wget -qO /exiftool.tgz "https://sourceforge.net/projects/exiftool/files/Image-ExifTool-${EXIFTOOL_VERSION}.tar.gz/download" \
 && echo "${EXIFTOOL_SHA256}  /exiftool.tgz" | sha256sum -c - \
 && mkdir -p /out/opt/exiftool /out/usr/local/bin \
 && tar xzf /exiftool.tgz -C /out/opt/exiftool --strip-components=1 \
        "Image-ExifTool-${EXIFTOOL_VERSION}/exiftool" "Image-ExifTool-${EXIFTOOL_VERSION}/lib" \
 && ln -s /opt/exiftool/exiftool /out/usr/local/bin/exiftool

FROM ollama/ollama:${OLLAMA_VERSION}
COPY --link --from=exiftool /out/ /
COPY --link --from=build /out/ /
COPY --link --chmod=755 docker-entrypoint.sh /usr/local/bin/pictag-entrypoint
ENV OLLAMA_HOST= \
    OLLAMA_MODELS=/models
WORKDIR /pics
ENTRYPOINT ["/usr/local/bin/pictag-entrypoint"]
