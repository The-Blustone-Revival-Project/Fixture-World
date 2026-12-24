# SPDX-License-Identifier: GPL-3.0-only
# The adjacent PV tree is read-only. Apply the wiring only inside the lab build.
FROM golang:1.27.4-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=fixture static.go.txt cmd/platformv/fixture_static.go
COPY --from=fixture static_test.go.txt cmd/platformv/fixture_static_test.go
COPY --from=fixture friends.go.txt cmd/platformv/fixture_friends.go
COPY --from=fixture invitations.go.txt cmd/platformv/fixture_invitations.go
COPY --from=fixture options.go.txt cmd/platformv/fixture_options.go
COPY --from=fixture telemetry.go.txt cmd/platformv/fixture_telemetry.go
COPY --from=fixture telemetry_test.go.txt cmd/platformv/fixture_telemetry_test.go
COPY --from=fixture offers.go.txt cmd/platformv/fixture_offers.go
COPY --from=fixture offers_test.go.txt cmd/platformv/fixture_offers_test.go
COPY --from=fixture legacy_accounts_test.go.txt internal/player/fixture_legacy_accounts_test.go
COPY --from=fixture mail.go.txt cmd/platformv/fixture_mail.go
COPY --from=fixture display.go.txt internal/httpapi/fixture_display.go
RUN test "$(grep -Fc 'if server.ResourceDownloadURL != "" {' internal/httpapi/http.go)" = 1 && \
    sed -i '/if server.ResourceDownloadURL != "" {/i\    if route == "/v2/account/Login" { view, e := FixtureDisplay(r.Context(), result.Account.PVID); if e != nil { code = 14; fail(code); return }; data["action_benefit_quantity"] = view.Free }' internal/httpapi/http.go
RUN --mount=type=cache,id=bluestone-fixture-pv-go,target=/root/.cache/go-build test "$(grep -Fc 'servers := []*http.Server{server}' cmd/platformv/main.go)" = 1 && \
    sed -i '/servers := \[\]\*http.Server{server}/a\    servers = append(servers, fixtureValidator(server, store, h))' cmd/platformv/main.go && \
    CGO_ENABLED=0 go test -count=1 ./cmd/platformv ./internal/player -run 'Validat|Identity|Scope|Fixture|TestNativeUnregister|TestGuestLinkRequiresLiveOTPAndKeepsPVIDHistory' && \
    CGO_ENABLED=0 go build -trimpath -o /service ./cmd/platformv && mkdir /empty && chmod 700 /empty
FROM scratch
COPY --from=build /service /service
COPY --from=build --chown=65532:65532 /empty /data
COPY LICENSE /LICENSE
COPY internal/avatar/NOTICE.md /licenses/default-avatar-NOTICE
COPY config/nicknames/google-profanity-words/LICENSE /licenses/google-profanity-words-MIT
COPY internal/nicknames/NOTICE.md /licenses/nickname-data-NOTICE
USER 65532:65532
ENTRYPOINT ["/service"]
