# Study Plan — Approved Mockup

Visual reference for Phase 8, approved on 2026-12-05. It follows the specs of this phase with
fictional data and the app's own theme (warm dark background, gold accent, Cinzel headings, Nunito
body). Its copy is in Portuguese, as the screen will show with the profile language `pt`.

- **Interactive version:** https://claude.ai/artifact/6bgnN2G6fMfHg3cSV9fr9g (private to the owner)
- **Source:** [`study-plan.dc.html`](study-plan.dc.html), a Design Component file. It needs the canvas
  runtime (`support.js`) and does not open on its own in a browser; read it for layout, copy and the
  sample data.

## States it shows (plan 2026, today = December 2026)

| Topic | Demonstrates |
|---|---|
| Kubernetes (Feb–Apr) | In progress, 3/5, **Overdue**; checking the two pending subtopics opens the completion dialog |
| System Design (Mar–Jun) | Done, subtopics as book chapters and course modules, a book without a link |
| Inglês para entrevistas (Jan–Dec) | In progress, not overdue because December has not finished |
| Concorrência em Go (Aug–Oct) | Dropped: hatched bar, never overdue |
| Observabilidade (Nov–Dec) | Not started |
| Year 2025 / 2027 / 2028 | Empty state; **Criar plano {year}** creates an empty plan ("Nenhum assunto ainda") |
| **Excluir plano** (header) | Confirmation with the year and topic count; **Excluir** brings the year back to the empty state, other years untouched |

Interactive in the mockup: selecting a topic, changing its status, checking and reordering
subtopics, the completion dialog, the year switch, creating a plan for an empty year and deleting a
plan. The add, edit and delete buttons of topics, subtopics and materials and the month selects are
layout only.

The mockup is a reference, not a contract: where it and the specs disagree, the specs win.
