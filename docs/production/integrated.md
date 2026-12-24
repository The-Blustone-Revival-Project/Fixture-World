# Fixture World with Platform-V

Use [compose.integrated.yaml](../../compose.integrated.yaml) on its own.
It uses a separate database and bypasses the synthetic lab extensions.
The example publishes no ports and starts with admission off. Generate
the [local tables](../setup.md#generate-reference-data) first.

The pilot assumes a registry entry named Test with ID 1. For another world,
change WORLD_ID and use the same ID for registration, private validation,
mail and any queue workers. The lab's pinned PV revision is for isolated
guest tests. Integrated mode requires a PV revision that provides world-ready,
world-context, world-scoped validation and mail callbacks.

## Connect the Test record

1. Set the client-facing public URL to the HTTP Transport
   address and the resource download URL to the HTTP resource origin. Set
   resource version 28010. Serve `/reslist_28010.list` and `/reslist_1634804.list` from port 8100.
   Both return the empty 28010 manifest without redirects or rewrites.
   Restrict gateway mappings to the intended
   content paths, including `/resources/village/` and `/resources/events/v2/`.
2. Supply the existing reference data in `.local/reference`. Replace the
   example URLs and SPIFFE identities in Compose via environment variables.
   Point WORLD_PRIVATE_NETWORK to the shared private Docker network.
   WORLD_ASSET_ORIGIN serves the event images. WORLD_PROFILE_URL is the
   shared fallback photo. Both are client-facing HTTP addresses.
3. Mount read-only files under `.secrets/integrated` readable by UID 65532.
   Use world.crt and world.key for outbound validation against WORLD_PV_ORIGIN,
   ca.crt for PV server trust, server.crt and server.key for the World TLS
   listener, and client-ca.crt for the trusted incoming issuers. Each client
   certificate must carry exactly one URI SAN. Keep the two callers distinct.
4. Set Transport's game backend to `https://fixture-world:9443`. Use
   backend_tls.game with a client certificate matching WORLD_TRANSPORT_IDENTITY.
   Route relation, message and purchase to PV. Keep the transport session
   service shared. The integrated HTTP listener cannot forward game forms.
5. Bind the World validator to server 1 and its current owner. Confirm
   agreement acceptance. Set the PV mail destination for that owner to
   `https://fixture-world:9443/internal/mail/v1/grants` and summary_url to
   `https://fixture-world:9443/internal/world/v1/summary`. Its client
   certificate must match WORLD_PV_IDENTITY. Keep both paths private.
6. Allow the health probe hostname and address in PV. Use HTTPS /readyz
   on port 9443 with a trusted certificate. This path allows a probe without
   a client certificate. The Compose health check measures liveness only.
   Keep registry maintenance active during testing. WORLD_ADMIT_PLAYERS=true
   enables a 200 readiness result only when SQLite and PV world authorization
   also respond. This is a readiness signal, not an access control.
7. Configure the optional erasure and export workers separately before
   advertising those capabilities. WORLD_QUEUE_ID must match WORLD_ID.
   Keep a single World writer. Back up the entire database including
   pv_mail_grants. Never switch a lab database into the integrated service.

## Boundaries to test before release

Each request validates credentials and reads world-context. No X-Fixture
extensions or local display socket are used. The lobby uses PV VIP and
the local free balance. The lab purchase probe and local VIP tickets are
disabled. Platform Manda stays off. Supply rewards do not award platform VIP.

Friend detail and progress show only eligible friends with existing saves.
The mission list uses the fallback photo. NPCs, guilds, arena and multiplayer
simulations remain fixtures. The only supported mailbox item is
`local_ap_coupon`. Unknown items and absent saves fail without a receipt.
The receiver is a source copy of PV pkg/mailgrant. Keep its wire format and
transaction semantics aligned on upgrades.

Confirm the real client can return after spending, switch worlds, render
missing friends, refresh inventory after redemption and resume after an
outage. No native acceptance is implied by the loopback tests.
