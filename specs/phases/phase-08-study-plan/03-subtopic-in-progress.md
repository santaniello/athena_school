# Phase 8.3 — Subtopic In Progress

## Goal

Show **what is being studied right now** in each topic. A subtopic can be marked **In progress**, at
most one per topic, and the timeline bar of the topic shows its name. Builds on
[01-plan-domain-and-persistence.md](01-plan-domain-and-persistence.md) and
[02-study-plan-screen.md](02-study-plan-screen.md); visual reference: the timeline bar of the
mockup's "Proposta v2" artboard (only the bar label is part of this spec).

## Decisions

1. **A subtopic has a status** set by the user: `PENDING`, `IN_PROGRESS` or `DONE`. It replaces the
   `Done` flag of 8.1 decision 6; "done" in 8.1 now means `DONE`.
2. **At most one `IN_PROGRESS` subtopic per topic.** A topic may have none. Several topics may each
   have their own in-progress subtopic at the same time.
3. **Starting a subtopic** sets it to `IN_PROGRESS` and turns the topic's previous in-progress
   subtopic, if any, back to `PENDING`. Starting a `DONE` subtopic reopens it as `IN_PROGRESS`.
   Starting the one already in progress changes nothing.
4. **Stopping** the in-progress subtopic sets it back to `PENDING`, leaving the topic with none.
5. **Checking** (the checkbox of 8.2) sets a `PENDING` or `IN_PROGRESS` subtopic to `DONE`;
   **unchecking** a `DONE` subtopic sets it to `PENDING`. Checking the in-progress subtopic
   therefore leaves the topic with none in progress; the user starts the next one.
6. **The completion suggestion is unchanged** (8.1 decision 7): it is raised when a check makes every
   subtopic `DONE` and the topic is `NOT_STARTED` or `IN_PROGRESS`.
7. **The topic's status is never changed by its subtopics** (8.1 decision 4 still holds): starting a
   subtopic of a `NOT_STARTED` topic does not make the topic `IN_PROGRESS`.
8. **Order and position are independent of status**: the in-progress subtopic does not move, and
   moving it up or down keeps its status.
9. **The plan view carries the in-progress subtopic** of each topic (its id and title, or none), so
   the screen renders it without deriving anything (AGENTS.md: no business logic in React).
10. **Existing data migrates**: `done = 1` becomes `DONE`, `done = 0` becomes `PENDING`; no subtopic
    starts `IN_PROGRESS`.

## Domain

`internal/domain/studyplan/`:

```go
type SubtopicStatus string // PENDING, IN_PROGRESS, DONE

type Subtopic struct {
    ID, TopicID string
    Title       string
    Status      SubtopicStatus // replaces Done
    Position    int
}

func StartSubtopic(t Topic, subtopicID string) (Topic, error) // decision 3
func StopSubtopic(t Topic, subtopicID string) (Topic, error)  // decision 4; a subtopic not in progress is unchanged
func CurrentSubtopic(t Topic) (Subtopic, bool)                // the IN_PROGRESS one, if any
```

`ToggleSubtopic` follows decision 5; `Progress` counts `DONE`; `AddSubtopic` appends `PENDING`.

## Application, bindings and SQLite

- `Service.StartSubtopic(ctx, topicID, subtopicID)` and `Service.StopSubtopic(...)`, through the
  same read-change-save of the checklist as the other subtopic changes.
- `TopicView` gains the in-progress subtopic (decision 9).
- Wails bindings `StartStudyPlanSubtopic(topicID, subtopicID)` and
  `StopStudyPlanSubtopic(topicID, subtopicID)`; `StudyPlanSubtopicDTO` gets `status` in place of
  `done`, and `StudyPlanTopicDTO` gets `currentSubtopic` (`{id, title}` or `null`).
- Migration: `study_plan_subtopics` gets `status TEXT NOT NULL` with a `CHECK` on the three values,
  filled from `done` (decision 10), and `done` is dropped. A partial unique index on `topic_id`
  where `status = 'IN_PROGRESS'` enforces decision 2 in the database too.

## Screen

- **Timeline bar:** the in-progress subtopic's name is written inside the topic's bar ("▶ Ingress"),
  truncated with an ellipsis when the bar is short and shown whole on hover (`title`). No text when
  the topic has none in progress.
- **Checklist:** the in-progress subtopic is highlighted with an **In progress** badge and a
  **Stop** button; every other subtopic that is not `DONE` has a **Start** button. The checkbox
  works as before (decision 5).
- New strings in the `studyPlan` namespace (en/pt): In progress / Em andamento, Start / Começar,
  Stop / Parar.

## Tasks

- [x] Domain: subtopic status, `StartSubtopic`, `StopSubtopic`, `CurrentSubtopic`, toggle and
      progress on the status, every branch of decisions 2–5
- [x] SQLite: migration from `done` (decision 10), partial unique index, repository on `status`
- [x] Application + bindings: start/stop use cases and bindings, current subtopic in the view and DTO
- [x] Frontend: subtopic name in the timeline bar, In progress badge, Start/Stop, strings en/pt, tests
- [x] Docs: CHANGELOG (`Added`), README, specs index

## Acceptance Criteria

- Starting "Ingress" in Kubernetes shows "Ingress" in Kubernetes's bar and the In progress badge on
  it; starting "Helm" afterwards moves both to "Helm" and turns "Ingress" back to pending.
- Kubernetes and Inglês can each have their own in-progress subtopic at the same time.
- Checking the in-progress subtopic marks it done and leaves the bar without a subtopic name.
- Stopping the in-progress subtopic leaves the topic with none; the topic's own status never
  changes because of its subtopics.
- A plan saved before this spec opens with its done subtopics still done and none in progress.
- The database refuses a second `IN_PROGRESS` subtopic in the same topic.
- `go test -race ./...`, coverage ≥ 80%, `make mutation-go` clean for the changed domain/application
  code, `npm test`, `npx prettier --check .` and the Stryker run on the changed frontend files pass.

## Out of scope

The "Estudando agora" block, linking a subtopic to a material, an automatic "next subtopic", and
any change of the topic's status driven by its subtopics. They stay ideas from the "Proposta v2"
mockup for later increments.
