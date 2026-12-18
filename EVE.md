# Household Phase 4 · Kitchen · 3.0.2 prepared

3.0.1 is accepted and retained for wireless rollback. Build only the app with
`scripts/kitchen/build 3.0.2`. The supervised child reads the installed
terminal identity through the pinned client for household requests. The
supervisor still owns enrollment, configuration, heartbeat and updates.
No HA secrets enter the app. Glass uses confirmed observations, local
notification acknowledgements and on-demand camera stills. The voice
unavailable atlas cell is transparent. Hardware and software mute retain
their own captions. Voice processing remains off. See Core
`docs/KITCHEN.md` for deployment and acceptance.

## Phase 3 · installed pair

The original pair used `scripts/kitchen/build 3.0.0 initial`. Use a new version without `initial` for application-only releases.
The native build reuses the pilot compositor with `eve_native` and no
`eve_synthetic` tag. The existing lanovod service runs the network group,
holds the management lock and supervises one application. The child owns
touch, display, motion, speaker and buttons. It does not launch the component registry. Local preferences are separate
from network state. The app defaults to muted. The switch can only restrict permission
and voice processing remains off.

The original Phase 2 binary and native helper are pinned in the installer.
See `/opt/eve/core/docs/KITCHEN.md` for installation and rollback. Preserve upstream licensing and offer
corresponding source from this checkout to users of the modified version.

# Household Phase 2 · 2026-12-17

The connectivity-only Penghu build runs in the existing lanovod init slot.
LANovo supervises Wi-Fi, DHCP and clock, then EVE uses the household terminal
client. The display helper and P3F interface are preserved but this build
does not launch a UI. The administrator verified authenticated heartbeats
without USB. Cold startup and interruption recovery were also verified and accepted.

At commit `e883df3`, reproduce the verified binary with Go 1.27.0 from the repository root.

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -trimpath -buildvcs=false \
  -ldflags '-X github.com/ygelfand/LANovo/internal/layout.BuildDate=2026-12-17T00:00:00Z' \
  -tags eve_household,eve_connectivity -o /tmp/lanovod-phase2 ./cmd/eve-connect
```

SHA-256 `5490bb61a7ed290ee18ef553d17ec060dfb9f97455108e846c70a81c8a41d49b`.
Keep the existing private profile and enrollment on the device. Do not
rerun provisioning to test startup.

# EVE 0.5 D–E implementation and review

Based on ygelfand/LANovo b1e0ab8 on feature/v0.5.0-eve-terminals.
Keep LICENSE, upstream attribution, notices, build scripts, native dependencies
and matching source available. Before distribution or network use provide
remote users a prominent corresponding-source offer for the modified version.
The original lab notes below describe the synthetic build only.

## Lab boundary

No EVE management service or EVE drawer entry is enabled by an ordinary build.
The eve_synthetic build tag joins internal/terminal and internal/glass through
internal/feature/gui. Use exclusively with synthetic registrations and isolated
mock voice infrastructure. The marker below is an operator interlock, without
attestation. There is no way to distinguish a household backend cryptographically.
The lab build does not use household enrollment.
LANovo runs as root (internal/parts/lanovod.rc). internal/layout documents
unencrypted /data. Root, recovery, backups and flash access can expose or
replace everything. Deletion cannot guarantee physical erasure.

Provision out of band on a trusted, stopped lab unit only after pilot approval.
Use root-controlled ancestors, a dedicated 0700 /data/misc/eve-lab, and
root-owned single-link 0600 regular files ca.pem and lab.json. Keep these
outside LANovo settings, logging, image payloads, backups and diagnostics.
The JSON object takes exactly synthetic (true), terminal_id (canonical
lowercase UUID) and origin (https://PRIVATE_IP:PORT with explicit port, no
path). Use an independent protected CA bundle, IP SAN certificate and verified
time. The LANovo clock plausibility signal does not establish trusted time.
Allow only the three Core POST routes at approved private ingress. No ingress
was configured. Recheck time, ACLs, SELinux, directory sync, locking and log
redaction on target. No hardware-backed storage is assumed.

The separate cmd/eve-lab utility accepts enroll with a single short-lived
grant through a private pipe on stdin only. Use secure delivery from the
Core operator, never command arguments, terminal echo, traces or history.
Stop the daemon first. The utility reserves authority exclusively before
sending. After any uncertain outcome revoke server-side, stop the client,
run the utility with reset-local, rotate for a new grant, and enroll again.
Never replay. Reset removes authority, cache and abandoned pending files.
It does not revoke Core authority. Disabled registrations require new
registration. Repeat reset and fresh issuance after recovery or origin,
CA or UUID changes. Never copy credentials across devices.

The daemon loads one credential and validated settings under an exclusive
directory lock. Files use a SHA-256 scope fingerprint of UUID, origin and CA
to prevent accidental reuse. This is not a MAC. Temp file sync, rename and
directory sync protect replacement. A crash can leave private pending files.
401/403 stop the loop and replace authority with a rejection marker, falling
back to unlink on write failure. Storage failure still requires isolation and
operator intervention before restart. A 401 can also mean closed admission.
409 stops as incompatible. Invalid JSON, schema, stale settings or TLS
verification failure require correction. A higher schema is incompatible.

HTTPS uses explicit roots only, TLS 1.2 minimum, no proxy or redirect, one
request at a time, 3 s dial and TLS handshake limits, 10 s total and 8 KiB
body and header limits. Full configuration is fetched before first heartbeat,
again after outages and on higher revision. Identical settings avoid writes.
Same revision mutations and rollback fail closed. Reset after witnessed restore.
Interval defaults to 30 s under Core v1, with validated 15–300 s scheduling
after completion. Transient retries use jitter from 2–4 s to 150–300 s and
honor numeric Retry-After up to 300 s. No enrollment retry. Unknown switch
or implausible clock suppresses network work. Heartbeat uses actual switch,
build version, process-relative uptime and revision. Health stays unknown
where no verified probe exists. No audio, text, human grant or HA credentials.
Config cannot change trust, network, code, wake words or follow-up. Brightness
and dim durations are validated and cached but local controls retain precedence.

## Screen and checks

Open EVE from the native drawer in the lab build. Preserve existing boot,
idle, lock, device settings and rollback screens. The EVE settings route calls
the existing lock gate. HA subscription and current turn phase are sampled
separately from Core. Shown triggers redraw only. Lab presentation drops text
and suppresses the normal assistant overlay while EVE is topmost. Tap the
microphone to start slot zero, Stop cancels the turn directly. The mute guide
uses the hardware slider. Validate actual capture cutoff and pipeline mapping
before pilot. Replying is a pipeline phase. Speaker.Playing is a shared output
anchor and cannot prove assistant audibility. Speaking and private confirmation
are currently model inputs for tests. No new action path or session logic.
The design, measurements and PNGs are in the sibling Core docs/design tree.

From this checkout with Go 1.27.0 on PATH and a private writable cache:

```sh
export GOPROXY=off GOTOOLCHAIN=local
go test -race -count=1 ./internal/terminal ./internal/glass
go vet ./internal/terminal ./internal/glass ./cmd/eve-preview
go vet -tags eve_synthetic ./cmd/eve-lab
go test -bench . -benchmem ./internal/glass
out=$(mktemp -d)
go build -o "$out/preview" ./cmd/eve-preview
(cd "$out" && ./preview)
export GOOS=linux GOARCH=arm GOARM=7 CGO_ENABLED=0
go test -c -o "$out/terminal.arm" ./internal/terminal
go test -c -o "$out/glass.arm" ./internal/glass
go build -tags eve_synthetic -o "$out/lab.arm" ./cmd/eve-lab
```

## Proposed Stage G isolation only

Use fresh disposable Linux amd64 builders with identical pinned base digest,
paths, Go 1.27.0, make, host C/C++ tools and CI NDK 30.0.16248370 mounted
at /ndk. Prepare a reviewed module cache against go.sum in a separately
authorized fetch step. Include libcountertop v0.1.1-0.20261208182750-61a2eb9aba8b.
Use offline unprivileged source copies at /src, with no host devices, secrets,
Docker socket or networking. First use unmodified b1e0ab8, then the reviewed
snapshot including new files. Record actual source digest separately. Run
twice per input with the same metadata and compare hashes. Use TAGS empty
on baseline and eve_synthetic only for the lab snapshot.

```sh
cd /src
export ANDROID_NDK_HOME=/ndk GOTOOLCHAIN=local GOPROXY=off GOMODCACHE=/modules
export GOFLAGS='-trimpath -buildvcs=false' TZ=UTC SOURCE_DATE_EPOCH=1797033600
go mod verify
go test ./...
make BOARD=penghu test-native
# Lab copy only
go test -tags eve_synthetic ./internal/feature/gui ./internal/feature/assistant
# Set TAGS to empty for the unmodified baseline
make BOARD=penghu TAGS=eve_synthetic VERSION=0.0.13-lab GIT_COMMIT=b1e0ab8-lab BUILD_DATE=2026-12-12T00:00:00Z PACK= dist
sha256sum bin/lanovod bin/lanovo
```

Make selects Android API 27, builds SurfaceFlinger, camera/shim, ASR, Pryon
and AirPlay helpers, embeds them into Linux ARMv7 lanovod and embeds that
payload in the host CLI. No UPX, release, manifest upload or install step.
Before any single-device synthetic pilot verify exact board, independent
recovery image and hashes, data handling, restore procedure and flash approval.

## Stage E2 · lab only

The administrator approved the D–E visual direction. The E2 additions remain
under review. No changes to terminal authority or the HA transport. Only the
eve_synthetic adapter and host harness opt into the demo model. No app data
is loaded from disk or the network. The synthetic badge stays visible on
the lab view. Fixture timestamps, online status, activity, percentages and
resolution belong exclusively to the demo.

Use the bell to load three events or Settings to reload and toggle simulated
app connectivity. Tap the clock notification body for its app and the count
for the center. Tap the source in the center to open the same app. The Apps
tab lists ten built-in tiles. Litter-Robot offers Simulate empty while the
demo is online. This is a local fixture transition. Cycle unavailable has
no action. Back preserves the source page. Settings retains guarded device
settings, System, enrollment, recovery and motion controls. Stop voice is
available during interaction on secondary pages. Application routes cannot
start the voice pipeline.

internal/glass/apps.go contains the trusted app table, notification collection,
navigation, result timing and frame budget. widgets.go holds reusable native
cards, icons, indicators, actions and page layouts. View.Draw owns one
reusable RGBA buffer on the GUI thread. The renderer expects synchronous
consumption before reuse. Verify go-gui texture ownership, native touch
and cancellation on the tagged build. Warm phase updates redraw the orb
region. Adaptive 4/15/30 Hz requests use one timer and fall back after
three expensive draws. Reduced motion and static indicator suppress voice
animation. Playback, confirmation and success remain test inputs. No
amplitude or shared playback claims. Fixture event time governs banners.
Production ingestion is absent.

Use the Go commands above for tests, benchmarks and previews. The harness
now writes 31 full screens, OrbStates.png and Voice.gif into its working
directory. Published-to-workspace evidence lives under the sibling Core
docs/design/previews/E2. See docs/design/DESIGN_SYSTEM.md for measurements.
Future F validation must check tagged compilation and actual phase delivery.
Future G requires the isolated toolchain, recovery checks and explicit pilot
approval. Both stages remain outside this change.

## Stage F · host review

The earlier E2 integration notes are historical. The tagged Go runtime now compiles for host tests and ARMv7 component tests. Full distribution and device testing remain pending. See the sibling Core docs/design/EVE_VOICE.md and docs/STAGE_G_BUILD.md for source mapping, timing tables, security limits, pilot procedure and proposed offline recipe.

In eve_synthetic, Voice.Start and Heard share internal/interaction admission. Busy, unknown mute, muted, unready and voice-restricted starts fail closed. The first captured speech frame enables Listening. HA processing and TTS lead to Thinking and Replying. Only a generation-owned mixer period crossing device progress enables Speaking. Shared output cannot promote speech. Completion uses claim drain. This is software evidence. No acoustic verification. Interrupt or Glass Stop cancels through the actor. Missing transport boundaries can require reconnect. Real follow-up stays off regardless of slot settings. Only isolated NewSimulation tests enable an 8–10 s continuation. The single-turn guest model is unchanged.

The GUI publishes immutable full and orb-only snapshots. The shell drawer remains the default entry. The extra eve_glass_primary tag prepares an opt-in for a later adopted-device pilot. Keep it off pending lock, recovery, screen and GPU checks. Neither tag authorizes deployment or enrollment. Earlier standalone rendering tests exclude GUI registry allocation.

From the firmware root with Go 1.27.0, verified dependency sources, writable private caches and test loopback available, repeat the focused checks with

```sh
set -eu
export GOTOOLCHAIN=local GOPROXY=off GOFLAGS=-mod=readonly
set -- ./internal/interaction ./internal/glass ./internal/feature/voice ./internal/feature/gui ./internal/hardware/speaker
go test -race -count=1 -tags eve_synthetic "$@"
go test -race -count=1 ./internal/terminal
go vet -tags eve_synthetic "$@" ./internal/terminal ./cmd/eve-lab
go test ./internal/feature/voice ./internal/feature/gui ./internal/hardware/speaker
go test -tags eve_synthetic,eve_glass_primary ./internal/feature/gui
go test -v -count=1 -run TestScriptedLatency ./internal/interaction
go test -tags eve_synthetic -run '^$' -bench 'Benchmark(Reuse|RegistryTick)' -benchmem ./internal/glass ./internal/feature/gui
out=$(mktemp -d)
export GOOS=linux GOARCH=arm GOARM=7 CGO_ENABLED=0
for pkg in "$@" ./internal/terminal
do
  go test -c -tags eve_synthetic -o "$out/$(basename "$pkg").test" "$pkg"
done
go build -tags eve_synthetic -o "$out/eve-lab" ./cmd/eve-lab
file "$out"/*
```

## P3B.1 host review

In eve_synthetic the visible animated orb samples authorized speech or uniquely attributed reply levels. Both download and stream use the existing reply evidence. No mixed-output fallback. See sibling Core docs/P3B1_REVIEW.md for limitations and validation. Run the offline eve-preview living mode in a fresh directory. Leave pilot and production gates closed.

## P3C.3 host review

The synthetic Glass bridge keeps native clock, alarm, timer and ring owners. Clock uses the shared layer cache. Timer controls wait for observed state. No new scheduler, audio path, provider or deployment. Use eve-preview clock for silent synthetic scenes. See Core docs/P3C3_REVIEW.md for offline validation and remaining gates.

## P3C.4 host review

Use the existing synthetic tags and frozen environment. Run eve-preview notifications in an empty scratch directory. The daily inbox admits public weather and generic terminal time events. Free-form native messages remain solely with the native owner. Never set Daily.SyntheticMessage in an adapter. The flag is only for explicit host examples. Local acknowledgment, dismissal and viewing do not control the underlying source. See Core docs/P3C4_REVIEW.md for tests, limitations and the private P3C.3 checkpoint.

## P3C.5 · Synthetic communication review

The communication preview mode renders isolated fixtures. Tagged Glass shows numbered Home peers with secure routes for actions. Discovery names are withheld. Native calls retain session ownership and the recorded broadcast panel accepts only explicitly selected IDs. HTTP counts report submission. No human authorization, playback confirmation or physical acceptance. See Core docs/P3C5_REVIEW.md before any later integration review.

## P3C.6 Agenda and Recipes

Glass launcher entries render source unavailability, with the terminal date
on Agenda when valid. Native Calendar and Mealie retain their existing
ownership and entry points. Calendar events have no native shared-display
visibility classification. The Glass sampler reads neither backend. The
offline `eve-preview everyday` mode supplies explicitly synthetic schedules
and recipes. Cooking step position is transient view state.

## P3C-R preservation and handoff

P3C.6 is preserved at `5446f9b972e3cef6a813ba467acf54eae67c80d3` and visually
accepted for continued development. Household functionality, live provider
and communication authorization, physical privacy and recovery acceptance
remain open. See sibling Core `docs/P3C_RECONCILIATION.md`,
`docs/EVE_ACCEPTANCE_REGISTER.md`, `docs/P3F_REFINEMENT_BACKLOG.md` and
`docs/PHYSICAL_TERMINAL_PILOT.md`. P3D Smart Home is the next checkpoint
following administrator review. Preserve P27 containment and the one-unit
TSV-01 sequence.

## P3D.1 · Smart Home host review

The existing tagged Glass lab uses the P2.5 `house.Fixture` projection and typed mock actions for Smart Home. The renderer groups authorized entities by explicit area ID and limits controls to projected capabilities. Drafts require confirmation. A mock receipt and a later synthetic observation are separate. Native Home Control, state followers, thermostat and PIN routes keep their existing ownership. Run `eve-preview smart-home` from an empty private directory with the pinned offline environment. See the sibling Core `docs/P3D1_REVIEW.md` for validation, performance and open live and physical gates.

## P3D.2 · Cameras host review

Glass Cameras uses the existing in-process pattern provider for explicitly
shared fixture metadata and a single explicitly opened stream. Opening,
first frame, interruption, stop and access withdrawal are distinct.
The shell adapter checks scope, visibility and privacy before publication.
Doorbell presentation uses an ordered host fixture with independent event
and viewing grants. Native Cameras, Doorbell, capture, settings, PIN and
recovery retain their existing owners. P27-01 containment applies to both
EVE tag combinations. Run `eve-preview cameras` in a fresh private directory
using the pinned offline environment. See sibling Core
`docs/P3D2_REVIEW.md` for native functions, tests, performance and the
separate live and physical gates.

## P3D.3 · Litter-Robot host review

Glass has a dedicated read-only appliance route. The offline renderer
`eve-preview litter-robot` uses isolated P2.5 sensor aliases and explicit
appliance associations. The ordinary tagged catalog has no appliance
bindings and renders source unavailability. A source grant, explicit room
alias and visibility checks precede projection. Litter-Robot has no command
targets or notification writes. Device model, freshness timestamps, real
capabilities, live grants and manufacturer safety integration require
separate evidence. See sibling Core `docs/P3D3_REVIEW.md` for the native
ownership map, pinned host validation, P3D status and physical gates.

### P3E.1-R Administration admission

Glass Administration presents an unavailable notice. Protected detail,
enrollment lifecycle, maintenance, update and About routes remain outside
Glass. The native PIN gate continues the admitted native action. Glass retains
no administrative grant or pending continuation. The native drawer and
same-device recovery keep their existing independence and admission policy.

The terminal management projection admits public connectivity and clock
presentation fields. Native and GUI scope owners retain room and revision
for policy checks, outside the renderer model. The architect accepted the host remediation for continued development.
Physical display disposal, native focus and independent recovery remain
separate pilot checks.


## P3E.1 · Settings and Administration host review

The synthetic Glass Settings view groups Display, Sound, Privacy, Accessibility,
Appearance, Assistant, Terminal information and Connectivity. Landscape places
categories beside their details. Portrait gives each group a dedicated page.
Native screen, idle, dashboard and mixer owners retain ordinary writes and
persistence. The existing remember slot stores reduced motion. Glass quality is a
session preference and uses the existing adaptive cadence. Drafts are revalidated
after the one-shot native device PIN callback. The native keypad still hides the
Glass frame. Stale, interrupted or duplicate continuations cannot apply a draft.

The Apps Administration tile says LANovo only. Its public page and the public
Recovery guide offer instructions. Original LANovo retains protected editors,
native PIN policy and independent same-device recovery. The Terminal projection
allows public firmware, hardware and clock information and coarse connectivity.
Native network information and protected Core configuration stay with their
owners. P27-01 media-only handoffs and tagged RTSP containment apply in both tag
combinations. P3E.2 Diagnostics and future room-aware presentation require their
own reviewed data contracts.

Run `eve-preview p3e1-settings` in an empty directory with the pinned offline
toolchain. See Core `docs/P3E1_REVIEW.md` for the rendered archive, native and
host test results, baseline launcher debt, performance and outstanding physical
checks. The architect accepted P3E.1 for continued host development. TSV-01
remains the separate physical gate.

## P3E.2 · Diagnostics security remediation checkpoint

The existing tagged Diagnostics route exposes private capture phase, HA
adoption state and timestamped Core connectivity history. Both orientations
reproduced the disclosure with offline fixtures. Hold presentation changes
until public admission, aggregation and lifecycle behavior pass the diagnostics
security gate. The Core review `docs/P3E2_REVIEW.md` records the source and
authority audit and P3E.1 preservation. Native PIN and recovery remain
independently owned. No physical or production acceptance is established.

P3E.2-R includes the reproduced live voice phase on ordinary Microphone
details. The existing Diagnostics route shows coarse Wi-Fi and Core
connectivity, privacy-gated voice readiness, microphone availability,
camera-cover state, rendering quality and requested cadence. Microphone
details shows switch availability, effective privacy and general readiness
in both Glass orientations. The Living Orb keeps its existing lifecycle.
Core `docs/P3E2R_REVIEW.md` records the baseline and host verification.
