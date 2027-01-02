# Athena

AI-powered learning assistant for people preparing for technical interviews, exams, and professional challenges.

Athena conducts adaptive study sessions, builds a personal knowledge base from your notes, identifies gaps in your understanding, and simulates realistic interviews — all personalized to your area, level, and goals.

---

## Stack

```text
Frontend         React + TypeScript
Desktop bridge   Wails v2
Core             Go (Clean/Hexagonal architecture)
Local DB         SQLite (modernc.org/sqlite — pure Go, no CGO)
Vector store     Local cosine similarity search
LLM              OpenRouter API
Auth backend     Go HTTP API (accounts + licenses)
CI/CD            GitHub Actions
Payments         Paddle
```

---

## Features (by phase)

| Phase | Feature |
|---|---|
| 0 | Repo setup, Wails scaffold, pre-commit quality gates, GitHub Actions CI/CD |
| 1 | Conversational onboarding, personalized study sessions, streaming LLM responses |
| 2 | Personal knowledge base built only from documents you import, owned per study session (deleting a session or folder deletes its knowledge), added, opened and removed from the session's own Sources panel, RAG retrieval scoped to the current session |
| 3 | Architecture Lab (challenge catalog generated from your study sessions, with search, filters and progress; diagram exam with a countdown and an AI evaluation of the diagram; the tutor's questions about your choices, a pass or fail outcome and a history of every finished attempt), gap detection, spaced repetition flashcards (SM-2) |
| 4 | Interview simulation with timer, per-answer evaluation, domain-aware feedback |
| 5 | Plan management, Paddle payments, macOS + Linux + Windows distribution |
| 6 | Voice interviews (STT + TTS) |
| 7 | Knowledge graph, architecture whiteboard, algorithm mode |

---

## Architecture

Athena uses **Hexagonal Architecture** (Clean Architecture). Dependencies point inward only — domain never depends on infrastructure or UI.

```text
┌─────────────────────────────────────────┐
│  interfaces/desktop  (Wails bindings)   │
│  ┌───────────────────────────────────┐  │
│  │  application  (use cases)         │  │
│  │  ┌─────────────────────────────┐  │  │
│  │  │  domain  (pure Go rules)    │  │  │
│  │  └─────────────────────────────┘  │  │
│  └───────────────────────────────────┘  │
│  infrastructure  (SQLite, OpenRouter)   │
└─────────────────────────────────────────┘
```

- **`domain/`** — business rules with no infrastructure dependencies; fully unit-testable
- **`application/`** — use cases that orchestrate domain and infrastructure via interfaces
- **`infrastructure/`** — adapters: SQLite repositories, OpenRouter client, vector store
- **`interfaces/desktop/`** — thin Wails bindings: validate input → call use case → return result
- **`frontend/`** — React UI that calls Wails bindings only; contains no business logic

See [ADR-001](specs/decisions/ADR-001-hexagonal-architecture.md) for the full rationale behind this choice.

---

## Getting Started

### Installing on Linux (Debian, Ubuntu, Mint)

Download `athena_<version>_amd64.deb` from the [latest release](https://github.com/santaniello/athena_school/releases) and install it with `apt`, which also pulls in the runtime libraries (`libgtk-3-0`, `libwebkit2gtk-4.1-0`) and the recommended `wmctrl`:

```bash
sudo apt install ./athena_<version>_amd64.deb
```

Athena then shows up in the applications menu, or runs as `athena`. To uninstall:

```bash
sudo apt remove athena   # or: sudo apt purge athena
```

Removing or purging the package deletes only the installed system files (`/usr/bin/athena`, the menu entry and the icon). Your data in `~/.athena/` — database, configuration with the OpenRouter key, backups and logs — is always kept; delete that folder yourself to erase it.

#### Building and installing the package from source

To build the `.deb` yourself and try it on your machine (needs the [Build](#build) prerequisites):

1. Back up your data — the installed app uses your real `~/.athena/`:
   ```bash
   cp -a ~/.athena ~/.athena.bak
   ```
2. Build the app and package it:
   ```bash
   VERSION=0.0.1-test make package-linux   # creates build/bin/athena_0.0.1~test_amd64.deb
   ```
   A pre-release suffix becomes `~` in the package version (`0.0.1-test` → `0.0.1~test`), as Debian expects.
3. Install it. Copy it to `/tmp` first: `apt` cannot read your home folder as its `_apt` user and would print a harmless `N: Download is performed unsandboxed as root` notice. The `./` or full path is required, otherwise `apt` searches the repositories:
   ```bash
   cp build/bin/athena_0.0.1~test_amd64.deb /tmp/
   sudo apt install /tmp/athena_0.0.1~test_amd64.deb   # add --reinstall to replace the same version
   which athena                                        # /usr/bin/athena
   ```
4. Open **Athena** from the applications menu (log out and back in if it does not show up yet) and check that your sessions and settings are there and that the dock shows the Athena icon.
5. If it does not open, run `athena` in a terminal and read the full error before choosing a fix. `opening database: sqlite: applying migration: ...` is printed for any migration failure, so read what follows it. A missing column (`no column named ...`, `no such column ...`) usually means the packaged binary is older than your database, because a newer Athena already migrated it: rebuild with `make package-linux` and install again. Other causes, such as a damaged database, are not fixed by reinstalling: keep your `~/.athena.bak` copy and restore from it or from a backup in the **Backup** section.
6. Uninstall and check your data was kept:
   ```bash
   sudo apt purge athena
   which athena     # prints nothing
   ls ~/.athena     # athena.db, config.yaml, backups... still there
   ```
7. Clean up: `rm -rf ~/.athena.bak build/bin/*.deb`.

### Prerequisites

- [Go 1.22+](https://golang.org/dl/)
- [Node.js 24+](https://nodejs.org/)
- [Wails v2](https://wails.io/docs/gettingstarted/installation)
- An [OpenRouter](https://openrouter.ai/) API key
- On Linux: `wmctrl` (e.g. `apt install wmctrl`) — optional, but without it the app window may open behind other windows or unfocused on GNOME/Cinnamon-family window managers; see `main.go`'s `activateLinuxWindow`

### Development

```bash
make install-hooks   # install pre-commit quality gates
make dev             # start Wails dev server with hot reload
```

### Build

```bash
make build           # produces binary in build/bin/
make package-linux   # build, then package it as build/bin/athena_<version>_amd64.deb
make deb             # package the binary already in build/bin/ (VERSION=1.2.3 make deb)
make install-app     # build, package and install (or update) athena on this machine via apt
make uninstall-app   # remove athena from this machine (keeps ~/.athena)
```

The package is described by `build/linux/nfpm.yaml` and built with [nfpm](https://nfpm.goreleaser.com/) through `go run`, so nothing extra needs installing. `VERSION` defaults to `0.0.0-dev`. The package has no maintainer scripts, so it never touches `~/.athena/`. `make install-app` asks for your `sudo` password and installs the package as version `0.0.0~dev`, replacing any installed version, including a newer release.

### Test

```bash
make test            # go test ./... with race detector
make lint            # golangci-lint run

cd frontend
npm run lint          # eslint .
npm run format:check  # prettier --check .
npm run test:coverage # vitest run --coverage (80% threshold)
```

### Mutation Testing

Coverage only proves a line *ran* during a test, not that the test would *notice* a bug on that line. Mutation testing checks this: it introduces small, deliberate bugs ("mutants" — e.g. `>` becomes `>=`) into the code and re-runs the tests against each one. A mutant that survives (all tests still pass) means the test asserts too little.

```bash
make mutation-go        # Gremlins, scoped to internal/domain, internal/application, and internal/infrastructure/vectorstore
make mutation-frontend  # StrykerJS, scoped to frontend/src
```

Both run as required CI jobs (`mutation-go`, `mutation-frontend`) on every PR, alongside the coverage gate — never in the pre-commit hook, since re-running tests per mutant is too slow for a tight TDD loop. See [ADR-002](specs/decisions/ADR-002-mutation-testing.md) for the full rationale, tool comparison, and threshold rollout plan.

---

## CI/CD

### Continuous Integration (`.github/workflows/ci.yml`)

Runs on pull requests targeting `main` or `develop`, and on direct pushes to `main`/`develop`. Feature branches are validated once their PR is open, avoiding duplicate runs for the same commit. It enforces the same quality gate as the local pre-commit hook (`make install-hooks`), so nothing that would fail locally can pass on CI:

1. `go test -race -coverprofile=coverage.out` — the root `main` package is excluded, since it only wires `wails.Run()` and can't run under `go test`
2. Coverage must be **≥ 80%**
3. No `//nosec` or `//nolint:gosec` suppression anywhere in `.go` files
4. `golangci-lint run`
5. `govulncheck ./...`

A failing step makes the job report a failing status on the PR. The workflow also builds the frontend (`npm ci && npm run build`), lints and format-checks it (`npm run lint`, `npm run format:check`), runs its tests with an 80% coverage gate (`npm run test:coverage`).

The job does *not* install the GTK/WebKit development headers: the only cgo file in the dependency tree is `wails/v2/pkg/runtime/signal_linux.go`, which includes libc headers only, and Wails' GTK-backed `internal/frontend/desktop/linux` sits behind the `desktop` build tag that `wails build` sets and `go build`/`go test` do not. Those headers are installed in `release.yml`, where `wails build` genuinely needs them.

Three more jobs run alongside `quality-gate`:

- **`mutation-go`** — [Gremlins](https://github.com/go-gremlins/gremlins) mutation testing on `internal/domain`/`internal/application`/`internal/infrastructure/vectorstore` (skipped gracefully while those packages are still empty)
- **`mutation-frontend`** — [StrykerJS](https://stryker-mutator.io/) mutation testing on `frontend/src`
- **`secret-scan`** — full git-history scan with `gitleaks`, on every push and PR
- **`commit-lint`** — validates every commit message in a PR against the Conventional Commits format (see below); runs only on `pull_request` events

Dependency updates (Go modules, npm packages, GitHub Actions) are proposed weekly by Dependabot (`.github/dependabot.yml`).

> **Checks are merge-blocking.** The repository is public, so branch protection is available on the GitHub Free plan. All five jobs above — `quality-gate`, `mutation-go`, `mutation-frontend`, `secret-scan`, `commit-lint` — are wired as *required status checks* on `main`, with `strict: true` (the branch must be up to date with `main` before merging). A red run disables the "Merge pull request" button. Force pushes and branch deletion on `main` are blocked; `enforce_admins` is off, so an admin can still override in an emergency.

### Conventional Commits

Commit messages must follow `<type>(<scope>): <description>` (scope optional), with `type` one of `feat`, `fix`, `refactor`, `test`, `docs`, `chore`, `ci`. `make install-hooks` installs a local `commit-msg` hook that rejects non-conforming messages before they're committed; the `commit-lint` CI job is the backstop for anyone who skips the hook or commits with `--no-verify`.

### Automated Code Review

CI enforces the *mechanical* gate (coverage, linters, mutants, secrets). The rules in [`AGENTS.md`](AGENTS.md) that no linter can check — business logic leaking out of `internal/domain/`, tests that skip GivenWhenThen, mocks declared in-package, a missing `CHANGELOG.md` entry — are covered by two review layers:

**[CodeRabbit](https://coderabbit.ai) — automatic, on every PR.** A GitHub App (install and authorize it for the repository once; the config alone does nothing), not a workflow, so it consumes no Actions minutes. Free on this repository under CodeRabbit's open-source plan. It posts a change walkthrough plus inline comments, and re-reviews incrementally on each new push.

The OSS plan is rate-limited rather than unlimited: reviews per hour and files per review both scale with the repository's star count. On a low-star repo, expect to trigger some reviews manually with `@coderabbitai review` when the automatic one doesn't fire.

One gap worth knowing about: **CodeRabbit's ESLint pass never runs on this repository.** `frontend/eslint.config.js` uses `eslint-plugin-react-refresh`, which is not on CodeRabbit's plugin allow-list, and an unsupported plugin makes it skip ESLint for the entire run. This is deliberate — `npm run lint` in the `quality-gate` job is a required status check, so the frontend is already linted where it blocks a merge. Do not read a clean CodeRabbit review as evidence that the frontend lints.

Configured in [`.coderabbit.yaml`](.coderabbit.yaml). CodeRabbit reads `AGENTS.md` as review criteria automatically, so the config only adds what prose can't express: per-layer instructions for the hexagonal boundaries, exclusion of generated code (`**/mocks/**`, `frontend/wailsjs/**`), and non-blocking pre-merge checks for the Conventional Commits title, the `[Unreleased]` CHANGELOG entry, and the TDD "test ships with implementation" rule.

Chat commands on any PR:

| Command | Effect |
| --- | --- |
| `@coderabbitai review` | Review the incremental changes since the last review |
| `@coderabbitai full review` | Re-review the whole PR from scratch |
| `@coderabbitai configuration` | Print the config it actually loaded — use this to verify `.coderabbit.yaml` parsed |
| `@coderabbitai pause` / `resume` | Stop / restart automatic reviews on that PR |

**`/pr-review` — on demand, before pushing.** A [Claude Code](https://claude.com/claude-code) project command ([`.claude/commands/pr-review.md`](.claude/commands/pr-review.md)) that runs the local gate (`make test`, `make lint`, plus `make mutation-go` / `make mutation-frontend` when the corresponding layer changed) and then reviews the branch diff against the `AGENTS.md` rules, catching violations before they ever reach a PR. It resolves the base branch from the open PR (or asks) instead of assuming `main`.

### Releases (`.github/workflows/release.yml`)

Triggered only by pushing a tag matching `v*` — regular pushes and PRs never create a release. It builds `wails build` on `ubuntu-latest` and `windows-latest`, packages the Linux binary as a `.deb` (`make deb`, versioned from the tag without its `v`), then publishes everything to a GitHub Release for that tag.

To cut a release:

```bash
git tag v0.1.0
git push --tags
```

This creates a GitHub Release with `athena` and `athena_0.1.0_amd64.deb` (Linux) and `athena.exe` (Windows) attached. macOS isn't in the build matrix yet — it needs an Apple Developer certificate for code signing, planned for a later phase.

---

## Project Structure

```text
athena/
├── main.go                  # Wails entrypoint (required at project root)
├── wails.json                # Wails project config
├── internal/
│   ├── domain/               # pure business rules
│   ├── application/          # use cases
│   ├── infrastructure/       # SQLite, OpenRouter, filesystem
│   └── interfaces/
│       └── desktop/          # Wails bindings (App struct)
├── frontend/                 # React + TypeScript (Vite)
├── build/                    # Wails packaging assets (icons, platform manifests)
├── server/                   # Auth + license HTTP server
├── specs/                    # Product and implementation specs
│   ├── Athena.md              # Product spec
│   ├── Planning.md            # Implementation plan (authoritative)
│   ├── phases/                # Per-phase detailed specs
│   └── decisions/             # Architecture Decision Records (ADRs)
├── go.mod
└── Makefile
```

> Note: `main.go` lives at the project root, not under `cmd/`, because Wails v2 requires the main package (and its `//go:embed all:frontend/dist` directive) to sit next to `wails.json` and `frontend/`. The real Wails bindings still live in `internal/interfaces/desktop/`, kept as thin as the hexagonal architecture rules require.

---

## Local Data

All user data is stored on-device at rest:

```text
~/.athena/
├── config.yaml        # OpenRouter key and optional per-feature model choices
├── profile.json       # User profile (name, area, level, goals)
├── athena.db          # SQLite (sessions, knowledge, flashcards, progress, embeddings)
├── backups/           # Backup files made from the Backup section (never hold the profile or the key)
└── logs/              # Structured execution logs
```

The auth server only manages accounts and licenses. Your notes and knowledge base are stored only on your machine, unless you turn on the optional [Google Drive backup](#backups-in-google-drive-optional-linux). Otherwise, your text leaves the machine only to reach OpenRouter for a reply, an embedding, or reformatting a note you are about to import: your study conversation, the note's own text while a Review dialog is preparing it (before anything is saved — see below), and the passages of a document while it is being embedded. Knowledge is never generated from a conversation — the only knowledge is the documents you import into a study session.

Embeddings live only in `athena.db` (`knowledge_chunks.embedding`, a packed float32 BLOB) — there is no separate `~/.athena/vectors/` directory. On launch, Athena loads the current chunks into an in-process, pure-Go cosine-similarity index (`internal/infrastructure/vectorstore`) in the background, so the window renders immediately behind a "Loading knowledge index..." screen instead of blocking on it; SQLite stays the single source of truth, and the in-memory index is a disposable cache rebuilt from it on every launch (and on demand via **Retry**, from the warning banner, if the initial load fails or a chunk gets isolated). See [ADR-004](specs/decisions/ADR-004-local-vector-store.md).

Picking a file in the Sources panel does not import it right away: Athena reformats it into clean Markdown and shows the result, and every chunk it will create, in a Review dialog — nothing is embedded or written until you approve it there, and cancelling leaves the knowledge base untouched. Approving persists exactly the reviewed text, which is then split into chunks and embedded, and the study session that owns it is the only one that searches them. Either the formatting or the embedding call can fail independently of the import (no OpenRouter key, offline): a formatting failure falls back to your original, unformatted text instead of blocking the review; an embedding failure can still leave a file imported-but-unsearchable, reported as "imported, but not yet searchable" instead of failing, with the in-memory index picking the chunks up on the next load. See [20-import-review-and-formatting.md](specs/phases/phase-02-knowledge-engine/20-import-review-and-formatting.md).

**Adding a web page.** Add in the Sources panel also takes a **Link**: Athena downloads that page directly from your computer (not through OpenRouter or any Athena server), keeps only its readable text, and sends it through the same Review dialog as a note before anything is saved — the page's text reaches OpenRouter for formatting and embedding exactly like a note's does. Addresses on your own machine or private network are refused, and pages that only render with JavaScript or sit behind a login come back empty. A link you merely paste into the chat is not read. See [21-add-link-source.md](specs/phases/phase-02-knowledge-engine/21-add-link-source.md).

The **Backup** section (left menu, above Profile) saves your study content, usage history and preferences to a file in `~/.athena/backups` and restores it later. A backup never includes your profile or your OpenRouter key, and restoring never changes them: the preferences are merged into your current config, which keeps your key. **Create backup** adds a zip to the list; **Restore** asks for confirmation, first saves a safety backup of what you have now, replaces the content and reloads the app; **Delete** removes a backup file. A backup made by a newer version of Athena is refused. Backups live on the same disk as your data, so copy them elsewhere to protect against losing the disk. See [17-backup.md](specs/phases/phase-01-desktop-mvp/17-backup.md).

### Backups in Google Drive (optional, Linux)

The same section can copy every new backup to a folder of your Google Drive and restore straight from there. A backup is always stored locally first, so a failed upload loses nothing: **Send to Drive** tries again. Deleting a copy in Drive moves it to the trash. Whoever has access to your Google account can read the backups, which are not encrypted.

You need your own Google OAuth client, once:

1. In the [Google Cloud console](https://console.cloud.google.com/), create a project and enable the **Google Drive API**.
2. Configure the OAuth consent screen as **External** with only the scope `https://www.googleapis.com/auth/drive.file`.
3. Publish it (**In production**). While it is in *Testing*, Google expires the access every 7 days. If the publish button is blocked, complete the **Branding** page first: app name, support email, and the public URLs of a home page and of a privacy policy. [The page of this repository](https://github.com/santaniello/athena_school) and its [privacy policy](https://github.com/santaniello/athena_school/blob/develop/PRIVACY.md) describe what Athena does; if Google does not accept them, use pages of your own.
4. Create an OAuth client of type **Desktop app** and type its client ID and client secret in **Backup → Google Drive**.

Keep that project: Athena only sees the files created through it, so another computer needs a client of the same project to find your backups.

The client and the Google access are kept only in the system keychain (GNOME Keyring or KWallet), never in `~/.athena` or in a backup; without a keychain this feature is unavailable. To see the entry, open *Passwords and Keys* (Seahorse), or run `secret-tool lookup service athena username google-drive`. **Disconnect**, and the factory reset, revoke the access and remove the entry; the backups in Drive stay. See [18-google-drive-backup.md](specs/phases/phase-01-desktop-mvp/18-google-drive-backup.md).

The models are configurable in **Settings → Models**: one per feature (study chat, conversation summary, query enrichment, note formatting, Architecture Lab, Interactive Quiz, Mind Map) plus the embedding model, each with a "Reset to default". Choices are saved immediately and apply to the next call; a missing `models:` section in `config.yaml` keeps today's defaults.

The **minimum passing score** for architecture challenges is set in **Settings → Challenges** (50 to 100, default 80, stored as `pass_score` in `config.yaml`). A challenge is passed only when both the diagram and your explanation reach it on their own, with every mandatory criterion at level 2 or higher; the value in force is frozen on each attempt when its diagram is evaluated, so changing it never affects attempts you already finished. See [06-completion-rules.md](specs/phases/phase-03-architecture-lab/06-completion-rules.md).

The **Architecture Lab** (sidebar) has two lists, chosen in the submenu under it in the left menu. **Interview** lists the classic system-design problems you register with **New problem** (name and summary in English and Portuguese, level, 2 to 4 core lines and the scale of each difficulty; nothing ships with the app, a problem cannot be edited and its name must be unique), sorted by name, with a **Delete** on each row that asks for confirmation stating how many challenges and attempts go with it (a reset of the local data deletes the problems too), with no study session involved: **Start** asks the difficulty (preselected from your profile) and, the first time, generates the interview (one model call, cancellable); afterwards the same one is reused. Its **History** lists the finished attempts of every difficulty of the problem. **Practice** lists your practice challenges with their status, attempts and best diagram score. Search matches the title, topic and scenario, and combines with the status, difficulty and topic filters. **Generate practice** writes a new practice challenge, on the concept you type, from a study session you already had, only from folders where you turned on **Enable Arch Lab** in the folder's menu in the study tree (every folder starts with it off; switching it off only blocks new challenges, nothing existing is touched; difficulty preselected from your profile, cancellable while it runs). **Start** opens the exam rules (time limit, minimum passing score, no pause, leaving discards the attempt) and then the exam: the statement, the draw.io diagram editor (loaded online, so it needs an internet connection), Tutor Athena and the rubric, with a countdown that submits your diagram when it reaches zero (an empty board is discarded). **Finish and evaluate** asks for confirmation and submits the diagram; the diagram is then evaluated in the same screen: the model picks a level per rubric criterion from a summary of your components and connections (a decision you did not draw is flagged as not enough evidence, never guessed), and the app computes the score. If the evaluation fails you can try it again. The result is not shown yet: the tutor then asks you 5 questions about your choices, one at a time, each aimed at a rubric criterion (first the decisions your diagram did not show, then the weakest ones), with no time limit and no feedback until the end. Answer in free text or press **I don't know**. After the last answer a second evaluation measures what you understood, and the exam ends with the result: **Passed** or **Failed**, both scores, the minimum used and, when failed, the reasons, followed by the statement, every criterion with its weight, level, justification and evidence (a criterion that was not judged is labeled, never shown as 0), the strengths, gaps and recommendations, your answers and the submitted diagram, locked (it needs an internet connection like the exam). Leaving during the questions discards the attempt; a finished one is kept for good, and its challenge shows **History**, which lists the finished attempts newest first and opens the same result at any time. In a study session you can also ask the tutor for an exercise: its reply shows **Accept** and **Decline** (in your assistant language); until you answer, the composer stays disabled, **Decline** just removes the offer, and **Accept** asks for the concept to practice, generates a practice challenge on it at the chosen difficulty and links it to the session, and then replaces the offer with an exercise card under the same message: the challenge title, difficulty, time limit and progress, plus the number of finished attempts and the latest result with both scores once there are any. The card is kept with the session (it is still there when you reopen it) and never shows the scenario or the rubric. **Open in Architecture Lab** (**Start again** after a finished attempt) opens the exam rules and the exam in the same window, linked to the session, **History** opens the finished attempts, and when the exam ends (**Back to study session**, **Leave** or a discard) you return to the same study session with the card showing the new result. See [07-challenge-catalog-ui.md](specs/phases/phase-03-architecture-lab/07-challenge-catalog-ui.md), [10-diagram-workspace.md](specs/phases/phase-03-architecture-lab/10-diagram-workspace.md), [11-architecture-evaluator.md](specs/phases/phase-03-architecture-lab/11-architecture-evaluator.md) and [12-architecture-defense.md](specs/phases/phase-03-architecture-lab/12-architecture-defense.md) and [13-evaluation-and-history-screen.md](specs/phases/phase-03-architecture-lab/13-evaluation-and-history-screen.md) and [14-ai-challenge-generation.md](specs/phases/phase-03-architecture-lab/14-ai-challenge-generation.md) and [15-open-lab-from-chat.md](specs/phases/phase-03-architecture-lab/15-open-lab-from-chat.md) and [17-session-exercises-ui.md](specs/phases/phase-03-architecture-lab/17-session-exercises-ui.md) and [03-canonical-interviews.md](specs/phases/phase-07-improve-arch-lab/03-canonical-interviews.md) and [04-registered-canonical-problems.md](specs/phases/phase-07-improve-arch-lab/04-registered-canonical-problems.md).

The **Interactive Test** (sidebar) makes exams from what you studied. **Generate test with AI** takes a study session, a number of questions (3 to 20) and a difficulty, and writes multiple-choice and true/false questions from that session's summary and notes, in your assistant language. **Take** opens the test one question at a time; the answers stay in memory until you finish, blank questions count as wrong and leaving discards the attempt. The grade is computed by the app, never by the model: correct answers over total, on a 0 to 10 scale. The result shows every question with your answer, the correct one and an explanation, and each test keeps the history of its attempts. You can also ask the tutor for a test from a study session ("quiz me"): it answers with an offer where you pick the number of questions and the difficulty, and the accepted test stays as a card under that message, taking you back to the session when it ends. See [21-interactive-quiz-core.md](specs/phases/phase-03-architecture-lab/21-interactive-quiz-core.md) [22-interactive-quiz-screen.md](specs/phases/phase-03-architecture-lab/22-interactive-quiz-screen.md) and [23-interactive-quiz-chat-offer.md](specs/phases/phase-03-architecture-lab/23-interactive-quiz-chat-offer.md).

The **Mind Map** (sidebar) turns a study session into a visual summary. **Generate mind map with AI** takes a study session and draws a tree of its ideas from that session's summary and notes, in your assistant language: the model only describes the tree and Athena draws it, so the layout is always valid. **Open** shows it in the draw.io editor (the same embed as the Architecture Lab, so it needs the internet), where you edit it by hand and **Save**; **Update from session** draws it again from what the session contains now (after asking, since hand edits are lost) and **Delete** removes it. You can also ask the tutor for one in a study session ("make a mind map"): it answers with an **Accept** or **Decline** offer, like the quiz, and the accepted map stays in the conversation as a card with **Open mind map**. A mind map is drawn from a session but is kept on its own: deleting the session or its folder does not delete it, so use **Delete** to remove it.

The **Progress** screen (sidebar) shows how you are doing in each subject you study. It lists the folders that have study sessions and, for the selected one, each session as a **topic** (keep one session per subject), most recently active first, with the **Quiz** score (the mean of the latest attempt of each test taken for that session), the **Arch Lab** score (the mean of the diagram and defense scores of the latest complete attempt of each challenge generated from or linked to the session) and a status: **Insufficient evidence**, **Needs reinforcement** (a score below the minimum passing score, a failed lab or a concept that needs review), **Improving** (a test or lab that rose 10 points or more between its last two attempts) or **Stable**. The header counts folders, topics and topics to review. Selecting a topic opens, on the right, its detail: the related activities, the result of each quiz and Arch Lab (a row opens the item, like the session materials panel) and the learning identified — concepts understood, difficulties (from the Tutor or from an Arch Lab criterion) and concepts only explained so far, each with its proofs on expand. Everything is computed every time you open it from what is already stored, with no model call, and it follows your assistant language. The topic detail also has an **Athena Insights** card: only when you click **Generate insights** does the model write a short analysis and up to 3 recommendations from the saved evidence (never the conversation), each citing the activities behind it. The latest one is stored and shown on every visit, and it is flagged "New activity since this analysis" when you retake a quiz, do another lab or change the assistant language. The selected folder has the same card above its topics, written from the summaries and difficulties of its topics (which are solid, which need reinforcement, what to study next): its recommendations cite topics, and a click opens the topic; it is stale when a session moves in or out of the folder or any topic has new activity. See [01-progress-dashboard.md](specs/phases/phase-05-progress/01-progress-dashboard.md), [02-topic-detail.md](specs/phases/phase-05-progress/02-topic-detail.md), [04-topic-insights.md](specs/phases/phase-05-progress/04-topic-insights.md) and [05-folder-insights.md](specs/phases/phase-05-progress/05-folder-insights.md).

The **Study Plan** screen (sidebar) is a free-form yearly plan, independent from folders, sessions and Progress. It opens on the current year; **‹** and **›** move one year, and a year without a plan offers **Create plan {year}** (nothing from other years is copied). **+ New topic** adds a topic with a title and a month range; the timeline shows one row per topic, with its status, its `done/total` subtopics and an **Overdue** badge when its end month has finished and it is neither Done nor Dropped, and a bar over its months (hatched when Dropped, outlined when overdue). Below it, the selected topic has its title, start and end months, status (Not started, In progress, Done, Dropped), an ordered subtopic checklist (check, ↑/↓, rename, remove, add) and its materials (course, book, article, video or other, with an optional `http`/`https` link that opens in your browser). Each topic can have one subtopic in progress: **Start** marks it (the previous one goes back to pending), **Stop** clears it, and its name appears inside the topic's bar on the timeline, so you see what you are studying right now. Checking the last pending subtopic asks whether to mark the topic as Done. **Delete plan** removes the year's plan with all its topics after a confirmation. The screen follows your assistant language. See [01-plan-domain-and-persistence.md](specs/phases/phase-08-study-plan/01-plan-domain-and-persistence.md), [02-study-plan-screen.md](specs/phases/phase-08-study-plan/02-study-plan-screen.md) and [03-subtopic-in-progress.md](specs/phases/phase-08-study-plan/03-subtopic-in-progress.md).

In a study session, the **Session progress** button opens what the tutor observed so far: the concepts you demonstrated, the ones it only explained, your difficulties and what to review, each with the proofs (a short note, how well you did and whether you needed help) behind it. It is the tutor's estimate, shown in your assistant language, built from what the tutor already stored, with no extra model call. See [04-evidence-and-session-summary.md](specs/phases/phase-04-tutor/04-evidence-and-session-summary.md).

The **Learning summary** button opens a summary of what you learned in the session so far, written by the model when you ask: the concepts learned with a short explanation, the key points and definitions, and your difficulties and gaps. It is built from the conversation and the tutor's observations; your notes attached to the session only help make the definitions accurate, so a concept that appears only in the notes is never listed. The latest summary is stored per session, and the dialog says when the session moved on since it was written so you can regenerate it. See [08-learning-summary-dialog.md](specs/phases/phase-04-tutor/08-learning-summary-dialog.md).

Because a chunk is tagged with the embedding model that produced it, **changing the configured embedding model leaves every existing chunk out of the index** — a stale-model vector isn't comparable to freshly embedded queries — until its document is imported again.

---

## License

Athena is licensed under the [Business Source License 1.1](LICENSE). You may use, modify, and self-host the source for development, testing, and personal/internal evaluation. Running it as a competing commercial service in production requires a commercial license from the author, and the source may not be used to train, fine-tune, or evaluate machine learning or AI models. Each release automatically converts to Apache License 2.0 four years after publication.

---

## Docs

- [Product Spec](specs/Athena.md)
- [Implementation Plan](specs/Planning.md)
- [Phase Specs](specs/phases/README.md)
- [ADR-001 — Hexagonal Architecture](specs/decisions/ADR-001-hexagonal-architecture.md)
- [ADR-002 — Mutation Testing](specs/decisions/ADR-002-mutation-testing.md)
- [ADR-003 — Mocking Strategy](specs/decisions/ADR-003-mocking-strategy.md)
- [ADR-004 — Local Vector Store](specs/decisions/ADR-004-local-vector-store.md)
