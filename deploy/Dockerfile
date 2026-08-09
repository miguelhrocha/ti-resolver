# Optional. Railway builds this repository with Railpack, which detects Go on its own,
# so this file is only for self-hosting or for pinning the toolchain deliberately.
# Build from the repository root: docker build -f deploy/Dockerfile -t ti-resolver .
FROM golang:1.25-alpine AS build
WORKDIR /src

# Templates, CSS, and the icon sprite are embedded into the binary, so the build needs
# the whole tree but produces a single self-contained artifact.
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /ti-resolver .

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /ti-resolver /ti-resolver
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/ti-resolver"]
