# Phase 8.2 — Study Plan Screen

## Goal

A **Study Plan** tab where the user plans a year: a 12-month timeline of topics and, for the
selected topic, its period, status, subtopic checklist and materials. Built on the domain and use
cases of [01-plan-domain-and-persistence.md](01-plan-domain-and-persistence.md). Visual reference:
the approved [mockup](mockup/).

## Decisions

1. **Menu.** A **Study Plan** item in the side menu, right after Progress. The menu label stays in
   English, like the rest of the menu.
2. **Language.** The screen's own strings follow the profile's assistant language (`pt`/`en`)
   through a new i18next namespace `studyPlan` (`frontend/src/i18n/locales/study-plan-{en,pt}.ts`).
   `AGENTS.md` (Language section) is updated to list this screen.
3. **Year navigation.** The tab opens on the **current year**. `‹` and `›` move one year. A year
   without a plan shows an empty state with **Create plan {year}**; nothing from other years is
   offered or copied. Any year can get a plan this way, e.g. moving to 2028 and creating its plan.
4. **Delete plan.** A year with a plan shows **Delete plan** in the header. It opens a confirmation
   naming the year and how many topics will be lost ("Delete the 2027 plan and its 5 topics? This
   cannot be undone.") with **Cancel** and **Delete**. After deleting, the same year shows the empty
   state again.
5. **Timeline.** Twelve month columns, the current month highlighted when the shown year is the
   current one. One row per topic (order of 8.1 decision 11): the label (title, status pill,
   `done/total subtopics`, **Overdue** badge) and a bar spanning `StartMonth..EndMonth`, colored by
   status (`DROPPED` hatched, overdue outlined). Clicking a row selects the topic; the first topic is
   selected on open. Wide content scrolls horizontally inside its card.
6. **Topic detail** below the timeline: title, start and end month selects (months of the shown year
   only), status select, delete (with a confirmation), and an overdue notice when it applies.
7. **Subtopics.** Checklist in order, with ↑/↓ to move, × to delete and an input to add at the end.
   Checking the last pending subtopic, when the backend returns `SuggestCompletion`, opens a dialog:
   "All subtopics are done. Mark '{topic}' as Done?" with **Not now** (nothing changes) and
   **Mark as Done** (calls `UpdateTopic` with `DONE`).
8. **Materials.** List with kind, title and the link (or "No link"); edit and delete per material; a
   form with kind, title and optional link to add one. The link opens in the external browser via
   Wails `BrowserOpenURL`. The frontend never validates the URL itself: the backend's error is shown
   on the form.
9. **No business logic in React** (AGENTS.md): overdue, progress, ordering and the completion
   suggestion all come from the backend; the screen only renders them and calls the bindings.

## Interface

Wails bindings in `internal/interfaces/desktop/study_plan.go`, thin adapters over the 8.1 service:
`GetStudyPlan(year)`, `CreateStudyPlan(year)`, `DeleteStudyPlan(year)`, `CreateStudyPlanTopic`, `UpdateStudyPlanTopic`,
`DeleteStudyPlanTopic`, `AddStudyPlanSubtopic`, `RenameStudyPlanSubtopic`,
`DeleteStudyPlanSubtopic`, `MoveStudyPlanSubtopic`, `ToggleStudyPlanSubtopic` (returns only
`suggestCompletion`; like every other change, the screen reads the plan again afterwards), `AddStudyPlanMaterial`, `UpdateStudyPlanMaterial`,
`DeleteStudyPlanMaterial`. Validation errors from 8.1 reach the screen as user-facing messages.

Frontend: `frontend/src/screens/StudyPlanScreen.tsx`, components for the timeline, topic detail,
subtopic list, material list, completion dialog and delete-plan confirmation, and `frontend/src/lib/study-plan.ts` wrapping
the bindings.

## Tasks

- [x] Wails bindings + tests
- [x] Frontend: menu item, screen, timeline, topic detail, subtopics, materials, completion dialog,
      empty year, delete-plan confirmation, `studyPlan` namespace (en/pt), tests with mocked bindings
- [x] `AGENTS.md` Language section lists the Study Plan screen and its namespace
- [x] Docs: CHANGELOG (`Added`), README features, in-app manual if it lists the tabs

## Acceptance Criteria

- The **Study Plan** menu item opens the current year's plan; `‹`/`›` change the year.
- A year without a plan shows **Create plan {year}**; creating it shows an empty timeline. Moving to
  2028 and creating its plan works while 2026 and 2027 keep theirs.
- **Delete plan** asks for confirmation with the year and topic count; **Cancel** keeps everything;
  **Delete** removes the plan and the year shows the empty state again, with the other years
  untouched.
- A topic Feb–Apr with status In progress, viewed after April of that year, shows the Overdue badge
  and an outlined bar; switching it to Done or Dropped removes both.
- Checking the last pending subtopic of an In progress topic opens the completion dialog; **Not
  now** keeps the status; **Mark as Done** sets it to Done.
- ↑/↓ reorder the subtopics and the order survives reopening the app.
- A material link opens in the external browser; saving a link `ftp://x` shows the backend's error
  and adds nothing.
- With the profile language `pt`, the screen's strings are in Portuguese; the menu item stays
  "Study Plan".
- `npm test`, `npx prettier --check .`, the Go quality gate and `make mutation-frontend` (if
  configured for the changed files) pass.

## Out of scope

LLM-generated plans, any link to folders, sessions or Progress, copying unfinished topics to the
next year, drag-and-drop on the timeline, dates per subtopic.
