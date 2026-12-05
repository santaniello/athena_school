# Phase 8.1 — Study Plan: Domain and Persistence

## Goal

Give the user a free-form, yearly **study plan**: one plan per calendar year, holding **topics**
with a month range, a status, an ordered **subtopic** checklist and the **materials** used to study
them (course, book, article…, with an optional link). This spec covers the domain rules, the use
cases and the SQLite storage; the screen is [02-study-plan-screen.md](02-study-plan-screen.md).
Visual reference: the approved [mockup](mockup/).

## Decisions

1. **Independent from the rest of the app.** A plan never links to folders, sessions, quizzes, labs
   or Progress, and nothing in them reads the plan. It is a planning aid the user fills in freely;
   the plan and Progress may disagree (a topic marked Done while its session still needs
   reinforcement) and that is expected, not a bug.
2. **One plan per calendar year** (January to December). A plan is identified by its year, unique.
   Topics live inside their plan's year. Nothing is copied from one year to the next: an unfinished
   topic of 2027 stays in 2027.
3. **A topic has a month range**, `StartMonth` and `EndMonth` (1–12, `StartMonth <= EndMonth`),
   inside the plan's year. Month precision only, no days.
4. **The status is set by the user**: `NOT_STARTED`, `IN_PROGRESS`, `DONE`, `DROPPED`. The checklist
   never changes it on its own. `DROPPED` records a topic the user gave up on without deleting it.
5. **Overdue is derived, never stored.** A topic is overdue when its end month has finished (today is
   on or after the first day of the month after `EndMonth` of the plan's year, in local time) and its
   status is neither `DONE` nor `DROPPED`. A plan of a past year follows the same rule, so its
   unfinished topics stay overdue.
6. **Subtopics are a checklist without dates.** Each has a title, a done flag and a position; the
   order is the user's sequence ("Cache before Parallelism") and can be changed by moving a subtopic
   up or down. Positions stay contiguous (0..n-1) after a delete or a move. The topic shows its
   progress as `done/total`.
7. **Completion suggestion.** Checking a subtopic returns whether it completed the checklist. The
   suggestion to mark the topic as Done is raised only when that check made **every** subtopic done
   **and** the topic is `NOT_STARTED` or `IN_PROGRESS`. Unchecking, or completing the checklist of a
   `DONE`/`DROPPED` topic, never raises it. Declining changes nothing.
8. **Materials belong to a topic.** Kind (`COURSE`, `BOOK`, `ARTICLE`, `VIDEO`, `OTHER`), title and an
   optional URL. The same book used by two topics is registered twice; there is no shared catalog.
   No progress is tracked per material. A subtopic does not reference a material: "Cache — DDIA ch. 5"
   is plain text in its title.
9. **URL validation in the domain.** An empty URL is accepted. Otherwise it must parse as an absolute
   URL with scheme `http` or `https` and a non-empty host; anything else (`javascript:`, `file:`,
   relative paths) is rejected.
10. **Titles are required.** Topic, subtopic and material titles are trimmed; an empty title is an
    error.
11. **Topic order:** by `StartMonth`, then `EndMonth`, then creation time.
12. **The domain is pure and isolated** (ADR-001). `internal/domain/studyplan` imports no other domain
    package. "Today" is injected into the application service (a `now` function, as in the other
    services), so the overdue rule is tested with fixed dates.
13. **Reset wipes every plan**, like every other user content.
14. **A whole plan can be deleted.** Deleting a plan removes its topics, subtopics and materials for
    good (no archive, no undo); the year then has no plan and a new one can be created for it. Any
    year, past, current or future, can have its plan created or deleted.

## Domain

`internal/domain/studyplan/`:

```go
type Status string // NOT_STARTED, IN_PROGRESS, DONE, DROPPED
type MaterialKind string // COURSE, BOOK, ARTICLE, VIDEO, OTHER

type Plan struct {
    ID        string
    Year      int
    Topics    []Topic // ordered by decision 11
    CreatedAt time.Time
}

type Topic struct {
    ID, PlanID          string
    Title               string
    StartMonth, EndMonth int // 1..12
    Status              Status
    Subtopics           []Subtopic // ordered by Position
    Materials           []Material
    CreatedAt           time.Time
}

type Subtopic struct {
    ID, TopicID string
    Title       string
    Done        bool
    Position    int
}

type Material struct {
    ID, TopicID string
    Kind        MaterialKind
    Title       string
    URL         string // "" or absolute http/https
}

func ValidateTopic(t Topic) error            // title, month range, status
func ValidateMaterial(m Material) error      // title, kind, URL (decision 9)
func IsOverdue(t Topic, year int, today time.Time) bool
func Progress(t Topic) (done, total int)

type ToggleResult struct {
    Topic             Topic
    SuggestCompletion bool // decision 7
}
func ToggleSubtopic(t Topic, subtopicID string) (ToggleResult, error)
func MoveSubtopic(t Topic, subtopicID string, direction Direction) (Topic, error) // UP, DOWN; no-op at the edges
func RemoveSubtopic(t Topic, subtopicID string) (Topic, error)                   // re-packs positions
func AddSubtopic(t Topic, id, title string) (Topic, error)                       // appended last
func RenameSubtopic(t Topic, subtopicID, title string) (Topic, error)
func SortTopics(topics []Topic)                                                  // decision 11

type Repository interface {
    GetPlan(ctx, year) (Plan, error); CreatePlan(ctx, Plan) error; DeletePlan(ctx, year) error
    GetTopic(ctx, id) (Topic, error); CreateTopic(ctx, Topic) error; UpdateTopic(ctx, Topic) error; DeleteTopic(ctx, id) error
    SaveSubtopics(ctx, topicID, []Subtopic) error // replaces the whole checklist atomically
    CreateMaterial(ctx, Material) error; UpdateMaterial(ctx, Material) error; DeleteMaterial(ctx, id) error
}
```

Sentinel errors: `ErrPlanExists`, `ErrPlanNotFound`, `ErrTopicNotFound`, `ErrSubtopicNotFound`,
`ErrMaterialNotFound`, `ErrEmptyTitle`, `ErrInvalidMonthRange`, `ErrInvalidStatus`,
`ErrInvalidMaterialKind`, `ErrInvalidURL`, `ErrInvalidDirection`.

## Application

`internal/application/studyplan.Service`, built with the repository (`now` and `newID` are
injectable for tests). Every checklist change reads the topic, applies the domain function and saves
the whole checklist. No operation is logged: they are plain local CRUD (Phase 6.3 logs only the
relevant, long-running operations).

- `GetPlan(ctx, year)` → the plan view of that year, or "no plan" (not an error).
- `CreatePlan(ctx, year)` → `ErrPlanExists` if the year already has one.
- `DeletePlan(ctx, year)` → `ErrPlanNotFound` if the year has no plan; cascades every topic,
  subtopic and material (decision 14).
- `CreateTopic`, `UpdateTopic` (title, months, status), `DeleteTopic` (cascades its subtopics and
  materials).
- `AddSubtopic` (appended at the end), `RenameSubtopic`, `DeleteSubtopic`, `MoveSubtopic`,
  `ToggleSubtopic` (returns the `SuggestCompletion` flag).
- `AddMaterial`, `UpdateMaterial`, `DeleteMaterial`.

The plan view returned to the interface carries, per topic, the values derived on read:
`overdue` (decision 5, with `Clock.Now()`) and `done`/`total`.

## SQLite

New tables (migration in `migrations.go`), all owned by the plan through `ON DELETE CASCADE`:

```sql
study_plans           (id TEXT PK, year INTEGER NOT NULL UNIQUE, created_at)
study_plan_topics     (id TEXT PK, plan_id → study_plans, title, start_month, end_month, status, created_at)
study_plan_subtopics  (id TEXT PK, topic_id → study_plan_topics, title, done, position, UNIQUE(topic_id, position))
study_plan_materials  (id TEXT PK, topic_id → study_plan_topics, kind, title, url, created_at)
```

`CHECK` constraints mirror the domain (months 1–12, `start_month <= end_month`, status and kind
values). Saving a checklist deletes and re-inserts the topic's subtopics inside one transaction, so a
move or delete never leaves a gap or a duplicate position. The resetter deletes the four
tables (children first).

## Tasks

- [ ] Domain: validation (titles, month range, status, kind, URL schemes), `IsOverdue` (end month
      not finished, finished, December, past year, `DONE`/`DROPPED` never overdue), `Progress`,
      `ToggleSubtopic` with every branch of decision 7, `MoveSubtopic` (edges, contiguous positions),
      `RemoveSubtopic` re-packing positions, topic ordering
- [ ] SQLite: migration, repository, cascades (topic and whole plan), unique year, position swap in a
      transaction, reset
- [ ] Application: every use case, "no plan" for an empty year, overdue with an injected clock
- [ ] Docs: CHANGELOG (`Added`)

## Acceptance Criteria

- A year has at most one plan; creating a second one fails with `ErrPlanExists`.
- A topic Feb–Apr 2026 `IN_PROGRESS` is overdue on 2026-05-01 and not on 2026-04-30; the same topic
  `DONE` or `DROPPED` is never overdue; a topic ending in December 2026 is not overdue on 2026-12-31.
- A topic with 5 subtopics, 3 done, shows `3/5`; checking the last pending one of an `IN_PROGRESS`
  topic returns `SuggestCompletion = true` and leaves the status `IN_PROGRESS`.
- Checking the last pending subtopic of a `DONE` or `DROPPED` topic, or unchecking any, returns
  `SuggestCompletion = false`.
- Moving the first subtopic up, or the last down, changes nothing; deleting the second of three
  leaves positions 0 and 1.
- A material with URL `javascript:alert(1)`, `file:///etc/passwd` or `example.com` is rejected; an
  empty URL and `https://example.com/x` are accepted.
- Deleting a topic deletes its subtopics and materials; resetting local data deletes every plan.
- Deleting the 2027 plan deletes all its topics, subtopics and materials and leaves the 2026 plan
  untouched; afterwards `GetPlan(2027)` returns "no plan" and `CreatePlan(2027)` succeeds. Deleting a
  year without a plan fails with `ErrPlanNotFound`.
- A plan can be created for 2028 while 2026 and 2027 have their own.
- `go test -race ./...`, coverage ≥ 80%, `make mutation-go` clean for the changed domain/application
  code, lint and vulnerability checks pass.

## Out of scope

The screen (8.2), LLM-generated plans, any link to folders, sessions or Progress, copying unfinished
topics to the next year, dates per subtopic, a shared material catalog, progress per material,
archiving or undoing a deleted plan.
