# Automatic Munyun Machine — Project Context

> Current state for contributors and future development sessions.

**Version:** 13.1.1
**Active release branch:** `v13.1.1`
**Platforms:** Windows, macOS, Linux
**Last refreshed:** 2026-12-11

Keyword collection recognizes hiring.cafe Apply redirects and stores them separately from employer URLs. Direct-only runs use exact saved posting identities or confirmed Greenhouse/Lever API records. Both and listing runs can retain jobs with only a listing URL. During a locked scrape the dashboard reads profile-scoped counts from `data/keyword-progress.json`.

### v13.1.0 keyword CSV link choices

Keyword scrape requests accept `csvLinks` (`direct`, `listing`, or `both`). The worker stores the selection in `funnel.csvLinks` for current and archived CSV exports. Older snapshots keep their original CSV layouts.

### v13.0.3 simple CSV exports

- `format=csv-simple` on guarded GET `/api/export` selects the four-column Job Title / Company / Direct Apply Link / Keyword CSV, including `archive=<id>` and catalog scope/filter options. `loadExport('csv-simple', archiveId)` returns a `.csv` filename and `format:'csv'`; TXT, full CSV, XLSX and delivery formats retain their existing behavior.
- `simpleExportRows` preserves each snapshot's `q`/keyword (batch keyword fallback). Exact saved application/listing/source identities may fill missing company/direct URL; no matching by title/company, no network reads or archive rewrites, and no listing-URL fallback in the direct-link column. CSV uses BOM/CRLF, quoted cells and formula escaping. Simple exports do not load description files. Smart Match shares the builder and joins all original keywords with semicolons.
- My matches adds **Simple CSV — links only**, Previous scrapes adds a Simple CSV download, and opening an archived scrape keeps Export scoped to it. Smart Match adds a Simple CSV download beside the detailed CSV/XLSX controls.

### v13.0.2 CSV readiness and live sample repairs

- `description-enrichment.mjs` now reuses the shared employer-first review loader, including company-board feed sharing, with bounded concurrent rows and no AI calls. An individual source throttle cannot mark unattempted rows unavailable. `enrichment.ids` scopes counted pulls to their published exact application identities; scanned extra rows remain in collection history. Valid configured profile names with spaces are accepted.
- `batch-description-api.mjs` reports actual current-batch CSV coverage using `withCatalogDescriptions` and reconciles worker status. Guarded GET `/api/batch/descriptions` and POST `/api/batch/descriptions/retry` relay `batch-descriptions-get` and `batch-descriptions-retry <json:{profile,generatedAt}>`. Retry checks both profile and batch timestamp before queueing. My matches polls this status, clearly labels partial CSV downloads and exposes retry without running AI.
- AI audit coverage describes evaluated rows independently of the overall queue state. The salary parser ignores bare 401k retirement-benefit mentions while retaining actual currency-denominated salaries. Existing archived salary snapshots are historical; new scoring uses the corrected parser.
- `ingestImport` reads the catalog once for description identities and calls `saveCatalogDescriptions` once, avoiding a full-history rewrite per CSV row. Source cooldowns skip HiringCafe requests until expiry while unrelated employer reads continue. Branded Greenhouse source IDs must match `gh_jid`; scoped employer main content requires a matching job heading.
- Live native-window QA on November 13 collected 100 unique direct application URLs for “cloud engineer” across two pages in about 30 seconds. The first CSV exposed the throttling bug (one full JD); repaired background loading reached 94, then saved-list review recovered the remaining six. All 100 descriptions and decisions were saved. The review run took 209.39 seconds including import: 99 new decisions, one reused, zero awaiting, zero applied. This is a 100-job sample, not a five-minute guarantee for thousands of jobs.
- Reimporting the actual downloaded 100-description CSV completed in 8.563 seconds, reused all 100 decisions, added zero duplicate records and made zero new AI reviews. Exact exported description text matched all 100 catalog files. Config/resume hashes and unrelated reviews remained unchanged. The earlier CI/CD review was paused for this test and retains its progress.

### v13.0.1 throughput and browser recovery

- Review preparation prioritizes existing full-text records, checkpoints descriptions/errors/reuse in groups through `saveCatalogDescriptions`, and packs ready rows across preparation windows. Failed rows no longer cause one-job AI calls. Production uses eight description workers, four review batches and up to 100 jobs per batch. Pause/failure drains completed peer work; no scoring context/schema settings change.
- `ai-rerank.mjs` supports compact column output for catalog reviews. All existing rubric values, reasons and exclusions are normalized back to the existing validated ratings, including explicit job-index order/count validation. Other matching/resume consumers keep their existing object schema. Included subscription allowance checks and no-API-fallback behavior remain in effect for each batch. The connection is preserved rather than changed to API billing.
- `review-description-loader.mjs` shares browser initialization per generation and recovers closed contexts with bounded restarts. Infrastructure failures stop the run rather than poisoning the remaining catalog with page-level errors. Exact full company-board descriptions (Greenhouse, Lever, Ashby) are preferred, with in-flight board request reuse in `employer-description.mjs`; individual source/employer fallbacks remain available.
- `dev/live-chatgpt-match.mjs <install-folder> [count] [--compact]` benchmarks actual subscription calls using saved public descriptions and a synthetic resume without changing the installed catalog. Counts are bounded to 100 per explicit probe. The November 13 baseline was 40 jobs in 74.7 seconds; a compact 100-job probe took 121 seconds. These measure single model calls, not whole-list completion guarantees or actual user resume scores.

### v13.0.0 saved-list and CSV Smart Match

- `hcafe-descriptions.mjs` supports cache-only collection (`fetchMissing:false`) so keyword and Smart Match search traversal never waits for JD pages. Keyword publication launches `description-enrichment.mjs`, a profile-bound background loader with its own process lock and durable run.enrichment progress. It yields while the global foreground scrape lock is active and makes no AI calls. Actual `#job-description` reads remain paced and bounded; search summaries never count as full JDs. `saveCollectedDescriptions` rejects stale source hashes. `withCatalogDescriptions` overlays exact-identity saved text for CSV downloads/import previews without rewriting batches; already downloaded files remain snapshots. CSV includes company, HiringCafe link, JD and status; TXT/XLSX stay compact. Read-only probes: `dev/live-hcafe-descriptions.mjs` checks full-text reuse; `dev/live-hcafe-search.mjs <keyword> 100` measures fast links without description requests.

- `scoring.ai.connection` is profile-scoped (`api` for backward compatibility, or `chatgpt`). `aiConnection()` routes all matching and resume analysis. `codex-subscription.mjs` discovers the local official CLI, checks ChatGPT auth, and uses isolated ephemeral structured-output runs with user config/rules, shell tools and web search disabled. The CLI inherits saved sign-in through Codex; API credentials and endpoint overrides are stripped from its environment and ChatGPT-only auth is enforced. No token files are copied or returned. Subscription mode never invokes the HTTP API transport; allowance errors pause catalog review.
- Guarded `/api/smart-match/connection` and `/api/smart-match/connect` expose safe sign-in status and the official browser login flow. Smart Match lets users explicitly select subscription versus API billing. Saved model decisions ignore billing-transport changes in their fingerprint, preserving existing reviews. Subscription batches now use the bounded review pool described above, with an included-allowance check before each request.
- Before starting collection/review and before each subscription batch, the local account/rate-limits endpoint verifies that included allowance remains. Exhausted windows block new turns even if purchased Codex credits exist; AMM never consumes rate-limit resets. `dev/live-chatgpt-match.mjs <install-folder>` checks actual subscription matching with a synthetic resume and three saved public descriptions, no HTTP API transport and no installed catalog writes.
- `catalog-review.mjs` uses four bounded description workers and three concurrent AI batches of up to 40 jobs, overlapping preparation and scoring. Same-process catalog writes queue before acquiring the cross-process lock. Completed peer batches and partial successes are saved before surfacing an error. Pause stops new work and drains active requests.
- Runs record `workerPid`, `heartbeatAt` and checked/error/active-worker progress. Catalog APIs reconcile stopped workers (legacy runs use the scrape-lock lease), so an exited worker cannot leave the UI showing Reviewing. Continue review retains completed decisions. No new profile settings or scoring-fingerprint changes are introduced.
- Employer loading tries exact Greenhouse/Lever posting APIs and JSON-LD JobPosting descriptions before bounded browser fallback. Isolated browser initialization is shared across workers, HTTP requests have absolute deadlines, and blocked pages fail immediately. DNS pinning and private-network guards apply to fast reads, redirects and browser subresources.
- Saved-list imports reuse fresh full-text entries from `description-cache.json` by exact listing/application identity and preserve full descriptions embedded in saved batches. Summary entries never count as full descriptions. The HiringCafe reader uses separate pages per worker with shared pacing and no three-attempt loop for unavailable descriptions.
- `scripts/job-import.mjs` parses CSV (BOM, quoted multiline fields, comma/tab/semicolon), normalizes exact application identities, creates durable profile-scoped `job-imports/<uuid>.json` previews and ingests resumable import runs. There is no row-count ceiling; upload size is 20 MB. CSV scores/applied fields do not become trusted review state. Minimal imports preserve richer saved metadata and description caches; changed description hashes invalidate old scores.
- `scripts/job-import-api.mjs` prepares current/archived batches or temporary CSV uploads, validates the captured profile/resume/AI connection, acquires the global scrape lock for ingestion and starts a profile-bound detached review worker. Commands: `smart-import-prepare <archive?>`, `smart-import-csv <temporary-file> <original-name>`, `smart-import-review <json:{id|run,profile}>` through dashboard-api. Guarded POST routes: `/api/smart-match/prepare`, `/api/smart-match/import`, `/api/smart-match/review`. Uploaded originals are removed after parsing; normalized receipts remain local.
- `AMM_SMART_MATCH_RUN=<import-run-uuid>` skips collection and reviews only that run’s saved job IDs, preserving the original last-batch and suppressing automatic delivery. Continue review can target an imported run. Regular exhaustive and all-history review paths retain their existing behavior. A competing scrape can leave an imported run pending, which is resumable.
- `scripts/employer-description.mjs` reads full descriptions from public employer pages in an isolated browser when a HiringCafe detail link is unavailable. Browser requests use DNS-validated, pinned public IPv4 connections, bounded response sizes, timeouts, GET-only requests and no user cookies. Redirects and subresources are checked; sockets are blocked. Structured JobPosting data and scoped description elements are preferred. Missing/expired/blocked descriptions remain pending rather than receiving title-only scores. Optional CSV Description text avoids page loading.
- My matches offers **Smart match this list** for the whole visible batch (independent of table search/filter); Smart Match offers **Import CSV** and **Use My matches** with a preview before API work. Results/exclusions/history/exports and progress can be scoped to the imported run. Trends labels imported receipts separately from new scrapes.
- Opt-in `node dev/live-job-import.mjs <install-folder>` validates two employer postings from an existing saved batch, a synthetic resume, actual provider decisions, CSV re-import/cache reuse, scoped exports and original-batch preservation in a separate temporary runtime. It passes the saved key in memory and does not copy real resumes or secret files. On 2026-11-11, both postings completed with Sol and both unchanged decisions were reused on import.

### v12.3.0 Smart Match catalog and Trends

- `scripts/job-catalog.mjs` owns profile-local `job-catalog.json` (version 1: jobs, exact source/direct-link aliases, per-run/page receipts, pause state) and separate `job-descriptions/{id}.json` files. Atomic writes and a catalog lock serialize dashboard actions with scraping. Retry receipts replace a page rather than counting it twice. Distinct openings at the same company are not merged by company/title.
- `scripts/catalog-review.mjs` persists descriptions and each completed 20-job AI review batch. It retains pending jobs after description/API errors, supports pause/continue, and reuses unchanged decisions. Context fingerprints cover the enriched resume, provider model, filters and profile preferences, excluding API keys. Description hashes determine content changes; source changes or a 24-hour refresh require checking the description again. Manual overrides and applied state survive review updates.
- Smart Match defaults to exhaustive collection when AI is enabled (`scoring.ai.collectAll !== false`). The source’s public `requisition_id` builds a working HiringCafe detail link; search SSR data supplies direct employer URLs. Collection uses no page/shortlist ceiling and reports incomplete traversal. `AMM_SMART_MATCH=1` selects this mode; `AMM_SMART_MATCH_RESUME=1` skips collection and retries saved pending reviews. Plain keyword pulls also populate collection history without AI.
- New profile settings in `scoring.ai`: `collectAll`, `rememberJobs`, `onlyNew`, `excludeConsultantRoles`, `excludeLeadRoles`, `excludeSalesRoles`. All default true; `enabled` remains opt-in. `rememberJobs` and `onlyNew` control decision reuse, not deletion of the audit catalog. Match floor and the existing 35/65 blend are unchanged. Full review never uses local fallback as an AI-verified decision.
- `scripts/smart-match-api.mjs` provides paginated catalog views, actions, detailed CSV/XLSX exports and Trends analytics. Guarded Go routes `/api/smart-match`, `/api/smart-trends`, `/api/smart-match/action` delegate business logic to Node. `/api/export?catalog=results|excluded|history` exports the current filtered catalog view. Applied writes also update the existing application ledger; collection does not mark or save jobs on the source account.
- Opt-in `node dev/live-smart-catalog.mjs [install-folder]` validates three actual HiringCafe descriptions, Sol decisions, review reuse and CSV/XLSX exports in a separate temporary runtime. It does not replace the installed batch or catalog. `dev/live-smart-match.mjs` retains its synthetic provider-only contract probe.
- Trends counts collection hits from page receipts and unique jobs by first collection date, graded with their current review. Keyword attribution can overlap; global totals deduplicate. Exclusions and applied are statuses that overlap score bands. Old batch-history snapshots remain delivered-only and are not backfilled as raw collection counts. Quick setup merges only allowed AI toggles while preserving existing scoring weights/floors and other profiles.

- OpenAI keys select `gpt-6.1-sol` for Smart Match and resume analysis through the shared structured-output transport. Existing saved keys authenticate the requests. The Chat Completions endpoint and strict JSON schema remain compatible with this workload.

### v12.2.0 keyword collection

- Settings offers **Pull all** or a custom positive whole-number count. The guarded keyword scrape endpoint accepts `limit: "all"` or a numeric string. Pull all follows available result pages until the end is verified or pagination is interrupted. It keeps unique direct apply destinations and publishes `funnel.pullAll: true` with a null target for an exhaustive request. Existing counted batches keep their numeric targets.
- Keyword collection reads HiringCafe's explicit last-page indicator. If the site's reported count exceeds the number of returned listings, the dashboard shows both counts and keeps the direct links from all available pages.
- `node dev/live-hcafe-search.mjs linux all` exercises the full traversal in an isolated browser without publishing a dashboard batch or marking jobs seen. On 2026-11-09 it reached page 36, the last available page, and collected 2,059 unique direct apply links from 2,062 distinct listings. The site reported 3,492 matches.

### v12.1.3 keyword direct application links

- `scripts/hcafe-apply-links.mjs` reads employer `apply_url` values from the actual `__NEXT_DATA__.props.pageProps.ssrHits` search result records, retaining each record's ID, title, and company and excluding unrelated recommendations. This avoids opening every job page. If embedded results are unavailable, rendered cards fall back to resolving `props.pageProps.job.apply_url` with three browser pages, shared one-second pacing, and server-directed backoff. JSON parsing decodes escaped query separators. Expired jobs, listing fallbacks, malformed URLs, and duplicate apply destinations do not count toward the requested target.
- New keyword batches set `funnel.directApplyLinks: true` and populate every job's `directUrl`. Their dashboard buttons and TXT/CSV/XLSX exports use direct employer/ATS URLs. Existing archived listing collections retain their original labeling. `crawlSearch` supports an asynchronous per-page processor and a resolved-target counter so reaching 1,000 raw listings cannot stop a direct-link collection early.
- The live probe's optional target now resolves and saves direct apply URLs in `data/live-keyword-links.txt`; it still does not publish a batch or mark jobs seen.
- Profile-scoped `apply-link-cache.json` retains resolved URLs for 24 hours (up to 5,000 entries). It checkpoints progress every 25 resolutions so an interrupted retry can reuse links for candidates still present in the current search. The live probe uses a separate cache and progress file under `data/`.
- Live validation on 2026-10-30 collected exactly 1,000 distinct off-site employer/ATS apply URLs from 13 result pages. All 1,000 were associated with their own embedded search job records; TXT, CSV, and XLSX exports use these destinations without listing fallbacks.

### v12.1.2 continuous keyword collection

- Search traversal follows the actual Next page URL or numbered result-page links, excluding company carousel arrows. A missing pager cannot verify exhaustion when the displayed count indicates more jobs. Retries retain already collected rows. Keyword runs stop on the requested count of valid distinct listing paths, distinguish `targetReached` from exhaustive `complete` coverage, and preserve separate postings with matching company/title. The dashboard shows the target, pages visited, and any early stop reason.
- `node dev/live-hcafe-search.mjs "cloud engineer" 1000` validates the production crawler and keyword builder in an isolated browser, writing only `data/live-keyword-collection.json` and `data/live-keyword-links.txt`; it does not publish a batch or mark jobs seen.
- Live validation on 2026-10-30 traversed 13 result pages for Remote “cloud engineer” and saved exactly 1,000 distinct listing URLs, stopping with `targetReached: true`.

### v12.1.1 Windows update repair

- The v12.1.0 installer could fail with exit code 5 if AMM reopened while files were copying, leaving the new `package.json` beside the old `AMM.exe`. The dashboard updater now compares both versions and offers the release again when the executable is older. The Windows installer copies `AMM.exe` last and stops running AMM processes immediately before replacing it.

### v12.1 custom batch and keyword collection

- Settings offers 50/100/150/200 ranked-batch presets plus an uncapped custom positive whole number beneath them. A separate one-off keyword collection searches hiring.cafe for one typed term and publishes up to 1,000 unique listing links without resume scoring, AI, or seen-job filtering. `scripts/keyword-collection.mjs` validates and deduplicates those results. The guarded `/api/scrape` route accepts `mode: keyword`, `term`, and `limit` for this manual run. It is archived and exportable; scheduled batches retain the ranked path.

### v12 simplified first run and dashboard

- First run has three steps: resume and search suggestions, work preferences, and job feed. Dice can run without a browser warmup; choosing both sources requires preparing hiring.cafe first. Telegram and email are available later under Connections.
- Resume suggestions can be supplemented with a manual search term during setup. New installs default to no salary floor or experience cap and no clearance exclusion.
- Settings keeps schedule, batch size, recency, workplace, and location visible. Less common matching filters and optional Smart Match are behind disclosures. Searches uses disclosures for blocked companies and company boards.
- The dashboard has a lighter visual system, clearer primary navigation, and refreshed responsive layout while retaining all existing views and guarded APIs.
- `dev/dashboard-harness/v12-preview.mjs` checks the quick-start request with synthetic data and captures the review images. The Windows wrapper Makefile now reads the package version without POSIX-only redirection, so local builds embed `12.0.0` correctly.
- A skipped first run can be resumed without resetting other profiles or optional configuration: the dashboard hydrates visible choices, sends only touched fields, and `mergeSetupConfig` merges them into the active profile. After setup is complete, the Setup shortcut opens Settings.

### v11 profile workspace and scoring truth

- Profile names accept single spaces between words (for example `Cloud DevOps`) while continuing to reject path separators and punctuation that would make profile directories unsafe.
- The top bar switches complete profile-scoped job hunts. Profiles retain separate resumes, queries, filters, source routing, scoring, histories, and VA delivery recipients.
- The unattended morning runner executes every profile with `schedule.enabled !== false` sequentially via `scheduled-batches.mjs`; `AMM_PROFILE` selects profile state without changing the dashboard's saved active profile.
- Ranked jobs exposes that active profile's `schedule.enabled` value as a compact **Auto on / Auto off** switch. It is profile-scoped, synchronized with Settings, and never disables the manual **Scrape now** action.
- The Resume page renders the exact extracted text local scoring reads, recognized skills and employment, suggested roles, and how much Smart Match receives (up to 24,000 characters).
- Jobs and batch diagnostics distinguish AI-verified scores from local-only scores. `scoring.ai.requireForDelivery` defaults true, holding unaudited jobs back during partial provider failures instead of silently padding the batch.

### v11.1 AI resume analysis

- `ai-resume-analysis.mjs` sends up to 24,000 extracted resume characters through the configured Gemini, Anthropic, or OpenAI provider using the shared strict structured-output transport in `ai-rerank.mjs`.
- The profile's `cv-parsed.json` stores the provider, model, timestamp, resume-content hash, summary, seniority, evidence-backed skills, target roles, and search keywords. A changed resume hash invalidates stale analysis.
- AI-generated skills enter local matching only when their returned evidence is a literal phrase in the scanned resume. Suggested roles guide searches but are not treated as prior employment.
- Resume upload analyzes automatically when Smart Match is enabled and configured. `/api/resume/analyze` provides an explicit guarded refresh; provider failures preserve the local parser and its suggestions.

### v11.2 historical ranked dashboard

- Previous-scrape **View** loads the archived `last-batch.json` snapshot into the same client-side ranked-jobs state and renderer as the current batch, preserving its jobs, funnel, AI coverage, score journeys, requirements, sources, and generated timestamp.
- Historical mode scopes `.txt`, `.csv`, and `.xlsx` links to the selected archive and disables live-only Save, Applied, and Exclude actions. Individual application links, Why details, search, score bands, sorting, archive exports, Email, and Open jobs remain available.
- The historical-mode banner provides an explicit return to the latest batch. Background scrape completion announces the new batch without silently replacing the snapshot being inspected.
- **Open jobs**, toolbar **Email**, and downloads are archive-aware: each action targets the saved scrape currently displayed. Open jobs offers 50/100/150/200 presets and a custom 1–200 amount, capped to the jobs available. Live-only mutations (Save, Applied, and Exclude) remain hidden for immutable snapshots.

### v10.2 search/scoring changes

- `hcafe-pagination.mjs`: rendered-page retry traversal and company-card carousel extraction. Search sends `dateFetchedPastNDays:-1`, `sortBy:date`, configured workplace types. `scoring.searchAllPages` defaults true (5,000-page guard); false retains `maxPagesPerQuery`. Coverage snapshots in profile `search-coverage.json` record last completed and next zero-based page, not a cross-day resume token: searches restart against the changing live index.
- `ai-rerank.mjs`: Gemini `responseJsonSchema`, strict per-job validation. Caller splits truncated/malformed batches, preserves prior successful blends, and exposes partial/failure status. Strong-target stopping uses max(70, configured floor); weaker jobs remain allowed only by configured floor when evaluation ends.
- Actual `#job-description` only, two load attempts, profile `description-cache.json` (24 hours, 5,000 entries).
- `hcafe-save-queue.mjs`: profile `hcafe-save-queue.json`, selected jobs only, idempotent Saved verification after reload. `scoring.syncSavedJobs` defaults true; gated by accountDedup. Failed saves remain queued for later scrapes. No automatic Applied action.
- Local seen persistence immediately follows publication; optional delivery cannot cancel it. Last batch/archive funnel records AI, coverage, Saved and delivery outcomes. History adds `runs` (500 retained) without changing daily trends' `days` contract.
- Live probes: `node dev/live-smart-match.mjs <install-root>` uses configured secret with synthetic data only; `node dev/live-hcafe-search.mjs [term]` visits two pages in an isolated browser, without batch/seen writes.

## Product

Automatic Munyun Machine (AMM) is a local-first desktop job-search assistant. It collects jobs from hiring.cafe and optional public Greenhouse, Lever, and Ashby feeds, ranks them against a user's resume, and delivers a configurable number of jobs. A separate manual hiring.cafe keyword collection can gather direct employer application links from all available results or stop at a user-entered count, without resume matching.

The local desktop dashboard is the primary interface. Telegram and Gmail delivery are optional. AMM is profession-agnostic: resume parsing and search suggestions cover technology, healthcare, sales, finance, marketing, education, HR, administration, and skilled trades.

AMM has no hosted backend. User state is stored in `config.json` and `data/`, both gitignored.

## Current release

v10.1.1 recognizes Google's new `AQ.` Gemini authorization keys as well as
legacy `AIza` keys, keeping Smart Match compatible with keys currently issued
by Google AI Studio.

v10.1.0 makes Smart Match provider-aware and key-only. It detects direct
Google Gemini, Anthropic, and OpenAI API keys, selects a maintained default
model for the detected provider, enables Smart Match when a key is saved, and
keeps keys in the existing private local secret store. The dashboard no longer
exposes a model field.

v10.0.0 adds the profile-scoped Consultant Slop Filter. Balanced and Strict
modes classify full descriptions for consulting, professional-services,
customer-facing, and required-travel work while recognizing hands-on backend
engineering evidence. Rejected candidates are replaced from deeper in the
scraped pool and are reported separately in batch diagnostics.

v9.0.3 restores automatic post-scrape email delivery for CSV and XLSX exports
by building the attachment from the batch that was just published. Requirement
matching now canonicalizes controlled industry abbreviations and expanded names
so equivalent resume and job-description terms satisfy the same requirement.

v9.0.2 repairs one-click Windows updates when scheduled AMM helpers hold the
bundled runtime open, and records installer diagnostics for future failures.

v9.0.1 includes the v9.0 matching improvements and makes macOS DMG packaging
resilient to transient Finder mount contention during release builds.

v9.0.0 removes Smart Match's 40-job total ceiling, lazily loads a full Dice
description for every evaluated candidate, structures resume employment and
skill evidence, deduplicates the same opening across sources, makes the supply
funnel explicit, hardens local dashboard/upload handling, and moves the AI key
outside config snapshots. Applied jobs also use a profile-scoped identity ledger
so cross-source URL changes do not bring the same opening back.

v8.4.0 replaces unbounded keyword accumulation with requirement-coverage and
role-fit scoring, adaptively evaluates descriptions until the strong-match
target is filled, defaults new installs to 200 matches, and stops hiding
Viewed jobs so candidates inspected but not delivered stay available.

v8.3.0 removes random Windows terminal flashes by routing scheduled background
jobs through console-free one-shot modes in the native wrapper and migrating
legacy Task Scheduler definitions during upgrade.

v8.2.0 adds profile-scoped switches that drop management/technical-lead titles
and sales titles before scoring across every configured job source.

v6.2.0 lets users choose `.txt`, `.csv`, or `.xlsx` for each manual dashboard
email send. Both the Jobs toolbar and System email card pass the selection
through the guarded local action and reuse the existing export builders.
Automatic post-scrape email remains `.txt`.

v11.4.0 turns the original **Open All** action into an **Open jobs** menu. Users
can choose 50, 100, 150, or 200 jobs or type any custom amount from 1–200. The
guarded local action caps the request to the current or archived batch, opens
each ranked job's direct application URL, and falls back to its source listing
when necessary. Invalid links are skipped without weakening the dashboard's
loopback and CSRF protections.

v5.0 removes owner-specific defaults and expands the product beyond remote technology roles:

- Fresh installs begin with empty searches, no salary floor, no blocked companies, no title exclusions, and clearance filtering off.
- Resume parsing and role suggestions cover eight additional non-technical fields.
- Users can search Remote, Hybrid, and On-Site roles with an optional location.
- Greenhouse, Lever, and Ashby public company-board feeds can supplement hiring.cafe.
- Profile-scoped `search` and `sources` settings migrate from older top-level config locations.
- Full-description scoring, role-family checks, salary parsing, provider-aware Smart Match reranking, and score explanations remain in place.

v6.0.0 replaces the Chrome-hosted dashboard window on Windows with an
AMM-owned Win32 window embedding Microsoft WebView2. The wrapper launches a
window-host child mode so the existing tray main-thread loop remains isolated;
external links open in the system browser, and Chrome/Edge app mode remains a
fallback if WebView2 cannot initialize. macOS and Linux retain their existing
dashboard host.

## Runtime architecture

```text
OS scheduler / login item
        +-- Windows one-shot jobs use `AMM.exe --scheduled-task=<job>` and a hidden Node child
        │
        ▼
Go wrapper (wrapper/)
  ├─ system tray + native app window
  │    └─ Windows: AMM.exe child hosting WebView2
  ├─ local dashboard on 127.0.0.1
  ├─ guarded dashboard API
  └─ supervises Telegram poller when Telegram is enabled

Scheduled or manual scrape
        │
        ▼
scripts/daily-batch.mjs
  ├─ hiring.cafe through Playwright
  ├─ optional Greenhouse / Lever / Ashby feeds
  ├─ built-in Dice.com search (v7.4: always-on, no toggle — reuses the user's search terms; scripts/sources/dice.mjs parses the SSR flight payload, no key/login. search.scrapeSources both|hcafe|dice + per-term queries[].engines routing via scripts/query-engines.mjs; a Dice-only scrape skips Playwright; v7.5: user filters ride the Dice URL (workplace/location/recency) + exhaustive pagination (v7.6: all pages until no new jobs, 20-page cap), and Watch mirrors Dice search pages in a visible browser. Optional Dice sign-in mirrors the hcafe flow: dice-login.mjs window + dice-auth-probe.mjs headless check + data/dice-auth.json cache, System-page card)
  ├─ filter, deduplicate, and score
  ├─ write local batch + history
  └─ optional Telegram / email delivery

scripts/watchdog.mjs
  └─ checks data/heartbeat.json and performs platform-aware recovery
```

The wrapper is a thin native shell. Business logic stays in JavaScript helpers that the Go layer executes and relays.

## Core flows

### Scrape and rank

`scripts/daily-batch.mjs`:

1. Acquires the cross-process scrape lock.
2. Probes the persistent hiring.cafe browser profile.
3. Searches every configured query and configured company source.
4. Applies workplace, location, recency, company, title, clearance, form, and experience filters.
5. Deduplicates against hiring.cafe account state when signed in and local seen-job state as a fallback.
6. Uses cards for a broad recall ranking against the resume and target roles.
7. Fetches and requirement-scores descriptions in chunks until the requested
   number clear the final floor or the candidate supply is exhausted.
8. Applies the optional Consultant Slop description classifier and replaces
   rejected customer-facing, consulting, and travel roles from later chunks.
9. Optionally invokes provider-aware Smart Match reranking only for surviving candidates.
10. Resolves direct application URLs.
11. Writes `last-batch.json`, exports, scrape status, and batch history atomically. v7.2: also archives the full batch to `data/profiles/<profile>/batch-archive/` (`scripts/batch-archive.mjs`, 30-day retention, non-fatal) — the dashboard's "Previous scrapes" section lists these via `GET /api/archive`, serves one via `GET /api/archive/batch?id=`, and downloads one via `GET /api/export?format=…&archive=<id>`.
12. Optionally delivers through Telegram and email.

### Desktop dashboard

The wrapper serves `wrapper/dashboard.html` and API routes from `wrapper/dashboard.go` / `wrapper/dashboard_actions.go`. On Windows, `AMM.exe --window-host` embeds that loopback page in WebView2 with AMM's own AppUserModelID and icon. The primary process requires a readiness-file handshake before accepting the host, so synchronous or fatal WebView2 initialization failures fall back to Chrome/Edge app mode. Foreground second instances authenticate to the running primary's guarded `/api/window/open` handoff, keeping all window children owned by the tray process for quit/update cleanup. A PID/HWND/URL marker scopes single-window activation to the current installation and dashboard. The WebView2 profile lives under `data/native-window/`; outbound apply, OAuth, and release links are validated and handed to the default browser through `ShellExecuteW`, never a command shell.

Views:

- My matches (`jobs` route)
- Searches and company sources
- My resume (`resume` route)
- Profiles
- Trends
- Connections (`system` route)
- Settings

State-changing routes use `guardPost` with a per-process CSRF token and loopback Host validation. Read-only data routes use `guardGet`.

### Telegram

`scripts/telegram-bot.mjs` polls only when Telegram is configured. It provides scrape, save, applied, explanation, export, resume, search, profile, settings, health, update, pause, and uninstall commands.

Telegram is an optional remote control, not a setup requirement.

### Email

`scripts/email.mjs` selects Gmail OAuth or App Password SMTP. OAuth tokens and SMTP credentials remain local and gitignored. Manual sends can attach `.txt`, `.csv`, or `.xlsx`; automatic post-scrape sends use the compact `.txt` attachment.

## Configuration

`config.example.json` is the shipping schema. The active profile owns:

- `queries`
- `search`
- `sources`
- `filters`
- `scoring`
- `display`
- `email`

Profile state lives under `data/profiles/<slug>/`. Shared installation settings include scheduling and integration state where appropriate.

Important v5 defaults:

- `queries: []`
- `user.salaryFloorUsd: 0`
- `user.maxYoeAcceptable: 100`
- `filters.filterClearance: false`
- `filters.filterManagementTitles: false`
- `filters.filterSalesTitles: false`
- `filters.consultantSlopMode: off` (`off | balanced | strict`)
- `filters.skipCompanies: []`
- `filters.dropTitlePatterns: []`
- `search.workplaceTypes: ["Remote"]`
- all company-board source lists empty

All `config.json` writes must go through `scripts/config-rw.mjs`.

## Important files

### Product and runtime

- `scripts/daily-batch.mjs` — collection, filtering, scoring, resolution, and delivery
- `scripts/telegram-bot.mjs` — optional Telegram polling and commands
- `scripts/dashboard-api.mjs` — dashboard helper command implementation
- `scripts/resume-parser.mjs` — PDF/DOCX/Markdown resume parsing
- `scripts/role-suggester.mjs` — profession-aware search suggestions
- `scripts/cv-keywords.json` — resume vocabulary
- `scripts/profile-store.mjs` — profile-scoped config and migration
- `scripts/hcafe-session.mjs` — hiring.cafe sign-in probe and dedup mode
- `scripts/sources/` — Greenhouse, Lever, Ashby, and remote source configuration
- `scripts/email.mjs` / `scripts/gmail-oauth.mjs` — optional email delivery
- `scripts/self-update.mjs` / `scripts/update-checker.mjs` — update flow
- `scripts/scheduler-register.mjs` / `scripts/os-paths.mjs` — platform abstractions

### Native wrapper and packaging

- `wrapper/main.go` — wrapper entry point and supervised process
- `wrapper/native_window_windows.go` — Win32/WebView2 dashboard host and external-link bridge
- `wrapper/native_window_unix.go` — non-Windows host stubs; Chromium app mode remains in use
- `wrapper/dashboard.go` — local HTTP routes and dashboard server
- `wrapper/dashboard_actions.go` — guarded actions
- `wrapper/dashboard.html` — self-contained dashboard UI
- `installer/amm.iss` — Windows installer
- `packaging/` — macOS/Linux packaging
- `.github/workflows/ci.yml` — cross-platform checks
- `.github/workflows/release.yml` — release artifact build

### Documentation

- `README.md` — concise user-facing product and setup guide
- `CHANGELOG.md` — Keep a Changelog release history
- `CLAUDE.md` / `AGENTS.md` — coding-agent conventions
- `CONTEXT.md` — this current-state document

## Commands

```bash
npm install
npm run setup
npm run daily
npm run bot
npm run login
npm run parse-resume -- "/path/to/resume.pdf"
npm run check
npm test
npm run test:ui
npm run test:e2e
npm run build:wrapper
```

The test runner uses Node's built-in `node:test` suite and also runs Go tests. The dashboard has a static contract suite and a browser harness.

Live integrations still require deliberate manual checks:

- hiring.cafe DOM and pagination
- signed-in account deduplication
- Telegram bot delivery
- Gmail OAuth/SMTP delivery
- installer and updater behavior on each platform

## Engineering rules

- Use `scripts/browser-launcher.mjs#resolveBrowser()` at every Playwright launch site.
- Use absolute paths for Windows system binaries.
- Use `scripts/config-rw.mjs` for config mutations.
- Use atomic helpers for runtime state.
- Escape user-controlled text before Telegram HTML output.
- Scrub Telegram tokens, chat IDs, email credentials, OAuth tokens, and AI keys from logs.
- Keep the Go wrapper thin; place product logic in JavaScript helpers.
- Treat `.env`, `config.json`, resumes, browser profiles, and all of `data/` as private.
- Version is sourced from `package.json`; release builds inject it into the wrapper and installer.
- Windows shortcuts and the WebView2 host must keep the `AutomaticMunyunMachine.Desktop` AppUserModelID aligned.
- Work on feature/version branches, never directly on `main`.
- Update `README.md`, `CHANGELOG.md`, `config.example.json`, and this file when user-facing behavior or schema changes.

## Release checklist

1. Confirm `package.json` and `package-lock.json` versions match.
2. Run `npm run check`.
3. Run `npm test`.
4. Run `npm run test:ui`.
5. Run `npm run test:e2e` when Chromium is available.
6. Build the wrapper and run Go tests.
7. Perform one real hiring.cafe scrape from a clean profile.
8. Verify empty-query onboarding and a resume-generated search list.
9. Confirm the release branch is merged to `main`.
10. Tag the version and verify all platform artifacts.

## 2026-07-11 documentation cleanup

- Rewrote the README around the current desktop-first v5 product.
- Removed stale claims about 16 default searches, mandatory Telegram, Windows-only operation, and v2 being current.
- Aligned fallback wrapper/installer versions and lockfile metadata with 5.2.0.
- Added missing changelog comparison links.
- Clarified stale comments around empty searches and seen-job persistence.
- Added an explicit ignore rule for local app-window browser data.
