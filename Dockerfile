# SPDX-License-Identifier: GPL-3.0-only
FROM golang:1.27.4-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN --mount=type=cache,id=bluestone-fixture-world-go,target=/root/.cache/go-build CGO_ENABLED=0 go build -trimpath -o /service ./cmd/fixture-world && mkdir /empty && chmod 700 /empty
FROM scratch
COPY --from=build /service /service
COPY LICENSE /LICENSE
COPY references/contracts.snapshot.json /contracts.json
COPY --from=build --chown=65532:65532 /empty /data
USER 65532:65532
ENTRYPOINT ["/service"]
