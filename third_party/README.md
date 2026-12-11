# Third-party notices

LemonGate release bundles redistribute an unmodified AuthCrunch v1.7.0 executable. Its Go build inventory identifies 182 modules, including the AuthCrunch main module. `modules.json` records exact module versions, official Go module-proxy source URLs, source archive hashes and the licence/notice documents collected from those archives. The corresponding text is under `licenses/`.

`toolchains.json` records Go licences and bundled vendor notices for the AuthCrunch compiler version (Go 1.26.11) and the initial LemonGate build toolchain (Go 1.27.4). Later builds must retain appropriate notices for their toolchain too. LemonGate does not incorporate these modules into its own Go module: they are present in the separate upstream executable.

The upstream AuthCrunch archive's own licence is also included separately in each bundle. These notices preserve upstream attribution and do not replace the original licence terms. Updating the redistributed executable requires refreshing its inventory and corresponding notices.

`browser-components.json` preserves licence texts for the identified Materialize, cash-dom, animejs, React and React DOM components embedded in upstream assets. This is an identified-component notice inventory, not a complete browser-application SBOM. Unsupported upstream application routes remain unavailable through LemonGate.

The login, sandbox and portal templates in `internal/runtime/ui/` are adapted from `greenpau/go-authcrunch` v1.6.0 (the library in AuthCrunch v1.7.0), under its retained Apache-2.0 licence in `licenses/github.com_greenpau_go-authcrunch__v1.6.0/`. Changes provide LemonGate branding and remove unsupported login navigation; AuthCrunch retains authentication handling.
