# Target Features

## Core Infrastructure

- [x] Cookie-based authentication (stored in SQLite, loaded at startup)
- [x] HTTP client with cookie jar, CSRF token tracking, and `h`-param capture
- [x] SQLite persistence via GORM (sessions, villages, world config, farm targets)
- [x] TOML config loading with per-action delay ranges
- [x] Sequential scheduler with min-heap timer queue and random human-like delays
- [x] Engine orchestrator (periodic village sync, action enqueuing, re-auth on expiry)
- [x] Session expiry detection with re-authentication prompt
- [x] Re-authentication recovery at startup (expired cookie prompts for new one instead of crashing)
- [ ] Transient HTTP error retry logic (network timeouts, 5xx responses)
- [ ] Multi-language support (currently Dutch-only due to locale-specific regexes)
- [ ] `--debug` CLI flag (replace TUI debug toggle)
- [x] Cooperative mode — allow parallel browser play while bot runs (Python TWB)
- [ ] Automatic config reload on file change (Python TWB)
- [ ] User-Agent customization (Python TWB)

---

## Village Discovery & Sync

- [x] Auto-discovery of all player villages from the overview page
- [x] Per-village detail sync (buildings, resources, population, units)
- [x] Periodic re-sync of village state
- [x] World config parsing from `/interface.php` (speed, unit stats, world flags)
- [ ] Automatic addition of newly conquered villages to the managed set (Python TWB)

---

## Parsers

- [x] Village overview parser (`screen=overview_villages`)
- [x] Per-village detail parser (JS variable extraction: resources, buildings, units)
- [x] World config XML parser (`/interface.php?func=get_config` + `get_unit_info`)
- [x] Map village parser (`/map/village.txt` — barbarian village discovery)
- [x] Build queue timer parser (detects in-progress construction)
- [x] Training queue timer parser
- [x] Unit counts parser (`screen=place&mode=units`)

---

## Actions

### Building
- [x] Template-driven building queue (ordered list of `building level` steps)
- [x] Lookahead to skip blocked steps and find something buildable
- [x] Farm auto-insert when free population drops below 20%
- [x] Storage auto-insert when next build exceeds current capacity

### Troop Training
- [x] Stage-based recruitment (unlock stages by building level)
- [x] Multi-screen training (barracks, stable, garage)
- [x] Target-quantity maintenance (trains up to configured counts)
- [ ] Academy/smithy research — upgrade unit stats automatically (Python TWB)
- [ ] Knight management (training, skill assignment) (ideas.md)

### Scavenging
- [x] Auto-select highest unlocked scavenging option
- [x] Template-driven unit selection for scavenging
- [x] Detects in-progress scavenge and waits for completion

### Farming
- [x] Barbarian village auto-discovery from world map
- [x] Configurable farm radius and points filter
- [x] Attack dispatch sorted by distance (nearest first)
- [x] Stage-aware farm templates (unit composition from active troop stage)
- [x] Stale target pruning (targets not seen in 24h are removed)
- [ ] Farm cooldown per target (skip recently attacked villages)
- [ ] Report-based farm feedback — skip targets that have defended (Python TWB)

### Defence
- [ ] Defensive troop positioning / rally point management (Python TWB)
- [ ] Incoming attack detection and response (Python TWB)

### Market
- [ ] Automatic resource trading between own villages (Python TWB)
- [ ] Premium market automation (free premium currency) (Python TWB)

### Noble / Snob
- [ ] Automatic noble/snob creation (Python TWB)
- [ ] Village conquest flow (send noble trains) (Python TWB)

### Other
- [ ] Quest completion — collect rewards when resources/space allow (ideas.md)
- [ ] Relic management (ideas.md)
- [ ] Flag management (Python TWB / ideas.md)
- [ ] Church/paladin management (world-dependent)

---

## Intelligence & Reports

- [ ] Report parsing — battle outcomes, losses, loot (Python TWB)
- [ ] Scout dispatch for unknown farm targets
- [ ] Loot tracking per target (adjust attack template based on haul history)

---

## TUI

- [x] Bubble Tea TUI with tab switching (Dashboard / Logs)
- [x] Live village dashboard (resources, population)
- [x] Per-action countdown timers on the dashboard
- [x] Scrollable log view with colour-coded severity
- [x] Dispatcher (decoupled event forwarding from engine to TUI)
- [ ] Village detail view (buildings, troop counts)
- [ ] Pending-action queue view
- [ ] Selectable/filterable log view

---

## Security & Anti-Detection

- [ ] CAPTCHA detection and handling via browser cookie session (Python TWB)
- [x] Random delays between actions (human-like timing)
- [ ] Request rate limiting / back-off on HTTP errors
