# Fixture World with Platform-V

Use [compose.integrated.yaml](../../compose.integrated.yaml) on its own.
It uses a separate database and bypasses the synthetic lab extensions.
The example publishes no ports and starts with admission off. Generate
the [local tables](../setup.md#generate-reference-data) first.

The pilot assumes a registry entry named Test with ID 1. For another world,
change WORLD_ID and use the same ID for registration, private validation,
mail and any queue workers. The companion revisions in the source record support the guest lab and integrated mode. Only the isolated guest lab applies the PV overlay.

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

## Optional test-world reset

Install Queue's `fixture-reset-world-ID` contract only for the test world.
Replace ID with its stable PV number in the queue name, grants and
`server_id` rule. Permit Chat to publish and only this world to consume.
Set `WORLD_RESET_ENABLED=1` alongside the existing integrated PV and queue
settings. `WORLD_ID` and `WORLD_QUEUE_ID` must match. Configure Chat with
`NATARA_FIXTURE_WORLD_ID` last. It cannot choose a different target per request.

The requesting player closes the app and confirms in a private Natara DM.
Each immediate `fixture.reset.v1` job has a five-minute lifetime. The
worker waits for active gameplay and deletes only that PVID's local save
and mail grant rows. It commits a receipt for the job ID in the same
transaction. A lost acknowledgement cannot erase a new save on delivery
retry. Expired receipts are reclaimed on subsequent requests.

This operation leaves PV login, nickname, friends, platform mail and
other worlds intact. It does not sign the player out. Reopening the game
after completion creates a fresh save. Existing backups follow their
usual retention rules. Keep this option off on ordinary game servers.

## Frozen NPC accounts

Provision the integrated roster **once per Platform-V database**, before
opening the world to players. The isolated lab supplies its own contacts.
Use a dedicated test platform if fictional accounts should stay out of
other worlds' player searches. PV's social directory is platform-wide.

| PVID | PV nickname | Role |
| --- | --- | --- |
| 2 | `[NPC]Aurora` | Snow Patrol leader |
| 3 | `[NPC]Birch` | North Star leader |
| 5, 6 | `[NPC]Cedar`, `[NPC]Flint` | Guild applicants |
| 810001–810010 | `[NPC]Ranger01` through `[NPC]Ranger10` | Snow Patrol members |
| 810011–810020 | `[NPC]Ranger11` through `[NPC]Ranger20` | North Star members |

The guild screen asks PV for the member IDs returned by the world.
These ordinary frozen accounts provide nicknames and PV's default portrait.
Only the tagged names are claimed. Existing nickname filters still apply.
Likes, blocking and friend requests follow normal PV rules. Requests remain
pending until cancelled or otherwise removed. No bot accepts them. Never
unfreeze or link these identities. They receive no login token, visit,
activity record or world save. Raw account totals include them.

### Build the one-time tool

The **PV operator** runs this step. Keep the platform database and storage
key on the trusted host. Never give either to a world owner or mount them
in the game container. Use a disposable source copy of the exact PV revision
running on that host. The command reuses PV's own storage and nickname code.
Tested with Platform-V `1532fe3` and Go 1.27.4. Recheck the schema when upgrading.

From the Fixture World root, with a sibling Platform-V clone and a POSIX shell:

```sh
set -eu
work=$(mktemp -d)
git -C ../platformv archive 1532fe3 > "$work/pv.tar"
tar -xf "$work/pv.tar" -C "$work"
mkdir "$work/cmd/fixture-npcs" "$work/internal/fixturenpc"
cp internal/npc/roster.go "$work/internal/fixturenpc/"
cp integration/npc-accounts/main.go.txt "$work/cmd/fixture-npcs/main.go"
cp integration/npc-accounts/main_test.go.txt "$work/cmd/fixture-npcs/main_test.go"
(cd "$work" && go test -count=1 ./cmd/fixture-npcs &&
  CGO_ENABLED=0 go build -trimpath -o fixture-npcs ./cmd/fixture-npcs)
```

### Provision and verify

Initialize both databases with the matching services first. Keep player
traffic off during initial setup. Take a consistent backup. Run the binary
on the PV host under the database owner's UID. It needs read access to the
world database for the collision check. When hosting separately, coordinate
a check against an up-to-date, access-controlled copy on the trusted host.
Substitute your local paths.

```sh
set -- -db /path/to/accounts.db -world-db /path/to/world.db
"$work/fixture-npcs" "$@"
# Review the counts before the write. A fresh installation should have 24 missing.
"$work/fixture-npcs" "$@" -key-file /path/to/accounts-storage.key -apply
"$work/fixture-npcs" "$@"
```

Expect 24 existing and zero missing after the write. A conflicting name,
reserved ID, or existing world save stops provisioning. Never reclaim an
erased ID or overwrite a player. Resolve collisions in the source roster
and all corresponding game references first. The tool inserts all missing
accounts in one transaction and verifies frozen state through PV's account
reader. Repeating it preserves existing accounts and their social data.

Set `WORLD_NPC_PROFILES=true` for the game container after verification.
Recreate Fixture World and check Snow Patrol's details, leader portrait
and hunter list before joining. This switch enables the fixed NPC hunter
details in integrated mode. It never grants access to a player's save.
Rangers are permanent members, even before a player joins or registers
for Blitz. A platform with all 24 frozen identities needs no new accounts.
The tool checks for unexpected game sessions and creates none. It uses
the current PV schema, so run the matching PV upgrade before its preflight.

Ordinary friend progress still requires a PV-approved friendship and a
save in the same world. To roll back the world, disable the flag and
revert its image. Leave the PV identities frozen so existing references
continue to resolve.

## Boundaries to test before release

Each protected gameplay request uses one PV validation call with world context. Friend data is requested only on paths that need it. No X-Fixture
extensions or local display socket are used. The lobby uses PV VIP and
the local free balance. The lab purchase probe and local VIP tickets are
disabled. Platform Manda stays off. Supply rewards do not award platform VIP.

Player detail and progress show only eligible friends with existing saves.
The frozen NPC roster has its own read-only hunter details.
The mission list uses the fallback photo. NPCs, guilds, arena and multiplayer
simulations remain fixtures. World mail supports `local_ap_coupon` for fuel
coupons and `FMD1` for free Manda. On claim, the quantity of `FMD1` increases
only this world's free balance. The wallet update and the unique grant
receipt commit together. Unknown items, overflow and missing saves reject
the whole grant. Check the balance after reconnecting if the client has
not refreshed its currency display.
The receiver is a source copy of PV pkg/mailgrant. Keep its wire format and
transaction semantics aligned on upgrades.

Confirm the real client can return after spending, switch worlds, render
missing friends, refresh inventory after redemption and resume after an
outage. No native acceptance is implied by the loopback tests.

## Stock equipment promotion

Configure Transport's `worlds` entry with the exact public hostname, PV registry ID and mTLS backend. Use the updated PV platform login adapter and give it the matching URI in PV's `transport_identities`. The session service needs `binding:platform` for the login adapter and `binding:world:ID` for each authorized game adapter, replacing ID with the decimal world number. The gateway must set the trusted Host. Omit `groups.game` to use the full catalog. The world table selects the backend, even for a single world.

The stock client omits `otp` on `/card_handler/RankUpEquipment`. After verifying the adapter certificate, the game forwards that operation and its opaque session alias to PV on this request only. This works immediately after a bound login, across replicas and after protected renewal. A cold exchange or pre-upgrade OTP without an association requires login for this operation. An explicit blank or invalid OTP fails. The game never stores an OTP or remembers the previous caller.

Deploy matching revisions together. Integrated readiness requires `validation_version: 3` in `world-ready`. PV serves `POST /internal/accounts/v1/resolve-player-context` for both OTP and session proofs. Account binding still needs a real login check. A missing alias produces the `missing_session_binding` category. Never log headers, OTPs or bindings.

## Private instance identifiers

Opening the world database assigns each existing save without a namespace a random 128-bit `instance_namespace` in one atomic update, including saves of inactive players. New saves get theirs on the first successful write. Deck slots, inventory IDs and the next allocation counter remain unchanged. The private reference consists of this namespace and the local instance number. A restored save keeps its namespace. A newly created save receives a fresh one. Gameplay responses and native requests retain the existing integer IDs. These references do not authenticate players or authorize mutations.

## Activity Supply

Players can collect 45 fuel once in each local window, from 08:00 to 12:00,
12:00 to 16:00, 16:00 to 20:00 and 20:00 to midnight. The end time belongs
to the next window. Missed deliveries expire. Each day starts with no
delivery until 08:00. The 28-day sign-in calendar stays on UTC.

An integrated world uses the current PV `world_context.activity_clock`.
PV supplies the offset for the native `GetExtra.local_time` gauge and
five absolute `boundaries_utc` timestamps. The world uses the latter for
eligibility, claims and the next refresh. Standalone games and accounts
without a zone use UTC. An expired clock cannot authorize a claim.

Zone changes take effect at the current schedule's next midnight.
Old saves keep their existing receipts. A repeated local date cannot
reopen claimed windows. A client already running through a zone or DST
change may need a new sign-in to refresh its gauge. The server rechecks
every claim. The separate public profile flag has no effect on timing.

The client shows the base fuel and the earned bonuses separately. The
server credits their sum. For example, a Guru 3 with a +4 guild benefit
receives 45 + 15 + 4 = 64 fuel. Four claims yield 256 fuel.

| Veteran tier | First XP threshold | Extra fuel per delivery |
| --- | ---: | ---: |
| Unranked | 0 | 0 |
| Beginner | 1,000 | 0 |
| Professional | 4,000 | 5 |
| Expert | 7,000 | 10 |
| Guru | 10,000 | 15 |
| Legendary | 13,000 | 20 |

Each named tier has three sub-ranks spaced 1,000 XP apart. The same
bonus applies throughout that tier. In integrated mode PV supplies
`vip_exp`. A delivery never awards veteran XP. Only joined guild members
qualify for the guild bonus. Total guild contributions of 1,000, 5,000,
10,000 and 15,000 unlock +1, +2, +3 and +4 fuel respectively.

These thresholds and the tier progression are fixture settings. Edit
[the reference generator](../../tools/activity-benefits.mjs) to tune them.
Regenerate the private tables with `py tools/reference.py` before upgrading
from the two-delivery version. Deploy the new tables with the server and
restart the client to refresh its references. Existing saves retain their
first two delivery receipts until midnight.

## Searching Hunter

The [ordinary search map](../../internal/world/search_map.go) follows the
30 portraits from the village to the summit. Fixture World orders the
`/explore/GetRef` rows and numbers their display serials from 1 to 30.
Lapis keeps tutorial reference `017`. Joy precedes Locke at the turn.
The complete catalog still supplies recruitment and trace exchanges.
Existing exported tables work without regeneration.

After an update, restart the client to reload the map. A battle already
underway can finish before the next lobby entry. If its hunter has left
the map, entering the lobby abandons the unfinished battle so the player
can start missions again. Spent capsules stay spent. Helper use and target
limits follow the normal daily reset. The server never collects host
bonuses automatically. Past clears stay in the save and only current
targets appear on the map.

## Cruise stages

Regenerate the reference tables with `py tools/reference.py` and release
them with the matching World build. Have players restart the client so
a cached chest ID cannot refer to a different area. An existing save keeps
its stage IDs and claimed chest positions. The newly added areas start
unclaimed. No player reset is needed.

The area selector lists 50 destinations of ten stages each. Midgard
Snowfields is `Z001` (1–10), followed by Glacier (11–20) and Red Rock
(21–30). The client hides `Z000` and uses it for the tutorial. A guided
stage has its own map link but credits the same battle, stars and
first-clear drops as its regular counterpart. Stage 500 is the last
destination on `Z050`.

The [catalog generator](../../tools/expedition.mjs) extends the first
190 reference stages with 310 fixture encounters. The new regions reuse
existing scenery and enemy groups. Their names, strength and quantities
are provisional.

Each area has chests at 10, 20 and 30 stars. The first four areas preserve
the introductory rewards. Starting with area five, a seeded shuffle deals
supplies, materials and recruitment tickets from separate pools. Every
item in a pool appears before it is reshuffled. The first two tiers also
award Rupees. The third includes 30 free Manda. Everyone sees the same
preview for a given chest and each player can collect it once. Reopening
the map or restarting the service does not reroll it.

## Abyss Excavation

Regenerate the reference tables with `py tools/reference.py` before
starting World. Build 28010 uses **area type 3** and **area serials 0–4**
to place the markers. Each map needs its own background and eight stage
links numbered 1–8. The selector uses separate artwork. A wrong type or
serial can close the app when the player opens a map.

| Abyss | Opens on UTC days | Victory rewards |
| --- | --- | --- |
| Cryogenic | Sun, Mon, Thu | Broken Shell, Invincible Shell, Metron Crystal |
| Electric | Sun, Tue, Fri | Rusty Metal Piece, Unusual Metal Piece, Metron Crystal |
| Volcanic | Sun, Wed, Sat | Cold Flamestone, Scorching Flamestone, Metron Crystal |
| Golden | Sun, Mon, Wed, Fri | Withered Herb, Fruit-Bearing Herb, Rupees |
| Metron | Sun, Tue, Thu, Sat | Metron Fragment |

After 17 expedition clears, the client displays all five maps from
`/reference/GetAbyss`. Only open maps have counters in `/lobby/GetAbyss`.
Zero attempts on an open map shows the refill control. Each map tracks
its own attempts, stage clears and three chest claims. A battle started
before midnight can finish afterward. The last settlement can be retried
without granting its rewards again.

These are test settings. A win grants two of each distinct material.
Metron's three preview slots produce one fragment stack. Golden also
credits 100 Rupees per stage number directly to the balance. Each map
allows three attempts per open day and one refill for 500 Rupees. Chests
still require 3, 6 and 9 stars. The Sunday schedule is inferred from the
first weekday label. Enemy waves, quantities, costs and guaranteed drops
are provisional.

## Mirage Ruins

After 25 expedition clears, enter Mirage through Search. The client
reveals stages in groups of three. Floors 1-20 have three battles,
21-40 have six and 41-250 have nine. Build 28010 numbers the rows
and labels the final one LAST STAGE. Chest grades 1-3 select bronze,
silver and gold artwork. Grade zero leaves the center of the row empty.
Each third stage pays Mirage Fragments alongside the usual Rupees.
Only a successful claim advances the board.

Each attempt enrolls the strongest available copy of each hunter with
full HP. The main team supplies the initial formation. Fainted hunters
need first aid or a new attempt. A restart or weekly rotation preserves
the current encounter and its five ordered health values. A battle
issued by the older single-opponent fixture keeps that opponent through
settlement. The next stage uses the new lineups.

The retry button becomes available at the next player midnight supplied
by PV, with UTC as the standalone fallback. The client counts 24 hours
from `begin_ltime`, so World projects the deadline into the client clock
and stores the actual start separately. An unfinished run survives the
deadline. Claim any outstanding victory before retrying.

`/mirage/GetNextFloor` previews a destination. Accept it with
`/mirage/GetInfo` using `reset=1, stay=0`, or restart the current floor
with `reset=1, stay=1`. Clearing the floor allows an unrestricted jump
toward the team's strength, at least one floor deeper until floor 250.
An unfinished floor offers a retreat bounded at floor 1. Moving grants
no rewards for skipped floors. The highest cleared floor remains on
record even after retreat.

The provisional target is the mean combat power of the strongest five
distinct eligible hunters (or all if fewer), divided by 75 and rounded
down. Teams rotate on Monday UTC. Current Tips shows this week's and
next week's boosted hunters on a separate four-week cycle. The roster
order, 15% bonus, score conversion, opponent strength and rewards are
fixture choices in `internal/world/mirage_catalog.go`. Regenerate the
local reference data after updating.

## Guild Blitz schedule

Fixture World follows the weekly UTC schedule by default. Both Compose
files accept `WORLD_BLITZ_MODE=weekly` or an unset variable. The client
uses the dates from `/gvg/GetRef` to select the current phase.

| Starts (UTC) | Phase |
| --- | --- |
| Monday 00:00 | Preview of the new week |
| Wednesday 00:00 | Registration |
| Thursday 00:00 | Matching and automatic enrollment |
| Thursday 12:00 | Defense setup |
| Friday 12:00 | Attack |
| Sunday 12:00 | Score calculation |
| Sunday 13:00 | Results |
| Sunday 23:00 | Closed until Monday |

Joining a guild alone does not enroll a player. Confirm a team on
Wednesday or enable automatic participation before registration
closes. The next player request after Monday's rollover clears the
prior event and keeps the automatic participation preference.
Leaving the guild clears both.

For registration testing, set `WORLD_BLITZ_MODE=registration`.
Each calendar refresh pushes matching four weeks beyond the normal
cutoff. Entries stay in place across Mondays. The countdown can grow.
There is no automatic enrollment, deployment, combat or prize claim
while registration is held. Returning to weekly mode keeps the current
week's entries and expires older ones. After changing the setting,
recreate the world container and relaunch test clients to refresh
their cached dates.

Each built-in guild has 11 permanent members including its captain.
Joining brings the count to 12. Confirming a Blitz entry never changes
that count. Once the player has ten stage clears and a qualifying entry,
their guild fields the player and the first nine Rangers. Ranger10 or
Ranger20 sits out for the home team. The opposing guild fields all ten
Rangers. The captains stay out. Only participants contribute Blitz power,
defend camps and appear in the results. After the event closes the guild
members remain available for profile lookups. Player-created guilds do
not gain artificial members.
