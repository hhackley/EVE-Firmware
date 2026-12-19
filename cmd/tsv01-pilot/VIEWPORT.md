# Native scrolling viewport

Use a `glass.Viewport` for the moving part of a native screen. Keep headers,
navigation, panel backgrounds and persistent controls in the stationary
`glass.View`. Its frame key should depend only on the stationary projection.
Build or replace the content description when list data changes. Music uses
`MusicViewportContent` to refresh artwork and pagination independently of its
stationary image.

Describe immutable content in logical pixel bands. Paint each band's pixels and
use the same coordinates to register its controls with `View.hit`. Supply a
comparable band key that changes with its pixels or actions and a band identity
that stays stable for artwork-only updates. Keep the viewport and its overscan
within the 12 recycled texture slots. The current compositor also reserves
twelve slots for stationary patches with scroll-dependent visibility and one
optional placeholder while visible bands load.

Use the shared drag and coast state and request `InvalidateRender` when the
position changes. The window thread composes the bands using GLES quads and the
helper's rotation-aware scissor. One worker prepares visible bands first, then
nearby bands in the direction of travel. After upload, Go retains their hit
rectangles and drops their pixels. Hit testing uses the last acknowledged
offset and clips to the same viewport as rendering.

## Profiling on TSV-01

Create `/data/misc/eve/music-scroll.profile` before the approved supervised launch
of Kitchen 3.0.17. Scroll Music, then copy `/data/misc/eve/music-scroll.csv`. A
profile contains up to 1,200 scroll samples. Remove the marker before the next
launch to disable profiling. The next enabled launch overwrites the CSV.

The CSV records application submission intervals, touch-to-submission
latency, texture bytes and upload IPC time per frame, preparation counts and
resident band reuse. An interval or latency of `-1` indicates a missing paired
sample. A slow file writer can drop samples. The helper timing fields describe
the helper's response. Physical scanout requires separate measurement.

## Softform+ Home and Apps

Softform+ uses the same scissor, texture upload, quad and hit-test paths as
Music. Apps supplies one grid row per band and passes its category and current
tile availability into the projection. Its scroll position belongs to the
viewport on the window thread. Fixed overlays hold the category picker,
utility controls and bottom navigation.

Home needs only fixed overlays. A shared one-pixel texture supplies the canvas.
Each fixed layer has a logical rectangle and a comparable presentation key
covering its text, artwork, and actions. The paint worker reuses unchanged
tiles. A minute tick replaces the clock tile. The original Orb shader uses
the same shells, voice envelope and privacy symbols over a cream atlas.
Reduced motion uses the prepared static Orb. Call, alarm and notification
takeovers continue through the existing presentation path.

The compositor reserves twelve fixed overlay texture names. Music continues
to use its original three. Softform+ assets and licensed fonts are embedded
in the application and first opened on the painter thread.

For another Softform+ screen, give its scene a bounded `softLayerCache` per
orientation. Add the shared header and navigation in the same order so the
header texture can stay resident across routes. Register each fixed region
through `layer`, giving it a key that covers both its pixels and its controls.
For a scrolling region, supply band bounds, keys, painter and optional loading
tile on the same viewport. New routes can reuse the font, icon atlas, card,
chip and contextual palette in `internal/glass/softform.go`.
