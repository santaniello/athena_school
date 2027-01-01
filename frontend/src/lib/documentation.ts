// The in-app manual. Content lives here rather than inside the screen's JSX
// so it stays readable, testable, and editable without touching layout.
//
// Sections carry a status because the manual documents the Knowledge Engine
// before it ships: describing an unbuilt feature as if it already worked
// would mislead the reader, so the screen renders a visible marker instead.

export type DocStatus = 'available' | 'planned'

export interface DocTopic {
  term: string
  description: string
}

export interface DocSection {
  id: string
  title: string
  status: DocStatus
  summary: string
  body: string[]
  topics: DocTopic[]
}

const DOCUMENTATION: DocSection[] = [
  {
    id: 'what-is-athena',
    title: 'Why Athena exists',
    status: 'available',
    summary: 'A study companion that knows who you are and keeps what you learn.',
    body: [
      'Asking a chatbot to explain something works fine once. The trouble starts the second time. A general-purpose assistant meets you as a stranger every session: it does not know your field, your level, or that you covered this exact topic last week. It answers in walls of text when you would learn more from a question. And nothing you work through together survives closing the window.',
      'Athena is built for the opposite. It knows your background, teaches by asking rather than lecturing, and accumulates — so your tenth session starts from everything the first nine established.',
    ],
    topics: [
      {
        term: 'It runs on your machine',
        description:
          'Your account, study history, notes and knowledge base are files on your own computer. There is no Athena server holding your data.',
      },
      {
        term: 'Your own OpenRouter key',
        description:
          'Athena reaches language models through OpenRouter with your key, so you see what each session costs and are never locked to one model vendor.',
      },
      {
        term: 'Your knowledge comes first',
        description:
          'Once you have given it your notes, Athena checks them before asking a model anything. Your own material outranks whatever the model would have improvised.',
      },
      {
        term: 'Nothing becomes truth by itself',
        description:
          'Models are confidently wrong sometimes, so Athena never turns a conversation into knowledge on its own. What it consults is the documents you chose to import.',
      },
    ],
  },
  {
    id: 'study-sessions',
    title: 'Study sessions',
    status: 'available',
    summary: 'The core of the app: a Socratic conversation about a topic you choose.',
    body: [
      'Before your first session Athena asks who you are — your name, what to call the assistant, your field, experience level, goals, preferred study style, and whether the assistant should speak English or Portuguese. That profile is rebuilt into the instructions behind every reply, so the same question gets a different answer depending on who is asking. Change any of it in Profile and the next message reflects it.',
      'Sessions live in folders in the sidebar, like a file explorer. Create a folder for the topic you want to study before starting a session — there is no catch-all folder, so every session lives somewhere you chose on purpose. Drag sessions between folders, and deleting a folder permanently deletes every session inside it, so double-check before confirming. Any session reopens at any time with its full history.',
      'A session starts with you naming a topic. Athena opens with a short greeting and one focused question — no lecture, no summary. It is finding out where you actually are before deciding what to teach. From there it is a real back-and-forth: you answer, it gives brief feedback, then asks a follow-up that builds on it. Replies stay short by design; ask for the long version and only then does it go deep.',
    ],
    topics: [
      {
        term: 'Personalised replies',
        description:
          'Your field, level, goals and study style shape every answer. Set your level to beginner and explanations start from the ground; set it to advanced and Athena skips the preamble.',
      },
      {
        term: 'Folders and history',
        description:
          'Conversations grouped by subject in the sidebar tree, reopenable at any time with everything that was said.',
      },
      {
        term: 'Streaming answers',
        description:
          'Replies arrive word by word rather than all at once, and render as proper Markdown: headings, lists, tables and syntax-highlighted code.',
      },
      {
        term: 'Careful spending',
        description:
          'Athena picks a model to match the task instead of always reaching for the most expensive one, and records the tokens and cost of every call. If your credit runs out mid-session it retries once against a free model and tells you.',
      },
    ],
  },
  {
    id: 'knowledge-engine',
    title: 'The Knowledge Engine',
    status: 'planned',
    summary:
      'Your notes become searchable, and each session answers from the documents you gave it.',
    body: [
      'Study sessions already work, but they forget. Close the app and next week Athena has no idea what you covered, and the notes you have kept for years sit in a folder it has never opened. The Knowledge Engine fixes that.',
      'Each study session owns the documents you import into it. Athena reads a Markdown or text file and splits it into passages it can find again later. Finding is by meaning, not wording: ask "how does Go handle parallelism?" and it surfaces your note that says "the scheduler multiplexes M:N" — not one shared word, exactly the right passage. That is why old, messily written notes are still worth importing.',
      "From then on that session consults its documents first, and every reply shows which ones it drew on. A session never searches another session's documents, and deleting a session, or the folder that holds it, deletes its documents with it.",
      'A reply that used your documents marks each claim with a small numbered citation, matching the order of the "Local sources" list underneath it. Hover one to preview which document and passage it came from; click it (or a row in the Sources panel) to open that document and jump straight to the exact passage, briefly highlighted.',
    ],
    topics: [
      {
        term: 'Import notes',
        description:
          "Add a Markdown or text file from a session's Sources panel. Athena reformats it and shows you the result, and the chunks it will create, before anything is saved — confirm to import, or cancel and nothing changes. Re-importing later skips a file that has not changed and never duplicates anything, and removing one only affects that session.",
      },
      {
        term: 'Search by meaning',
        description:
          'Finds the passage that is about your question even when it shares no words with it, so you do not depend on having used the right vocabulary when you wrote the note.',
      },
      {
        term: 'Cited sources',
        description:
          'Replies list the documents they used, and how closely each matched, so you can tell what came from your material and what did not. Each claim is numbered inline, matching that list.',
      },
      {
        term: 'Document viewer',
        description:
          'Click a citation number or a "Local sources" entry to open the source document at the exact passage it came from, scrolled into view and briefly highlighted.',
      },
      {
        term: 'Source modes',
        description:
          'Choose where an answer may come from: notes fills gaps with the model, strict-notes answers only from your material and says so when it finds nothing, and web ignores your notes entirely.',
      },
      {
        term: 'One session, its own documents',
        description:
          'Documents belong to the session they were imported into, so one subject never bleeds into another and nothing is left behind when a session is deleted.',
      },
    ],
  },
  {
    id: 'architecture-lab',
    title: 'Architecture Lab',
    status: 'available',
    summary: 'Architecture challenges generated from what you studied.',
    body: [
      'The Architecture Lab has two lists, chosen in the submenu under it in the left menu. Interview lists the classic system-design problems you register with New problem (a name, a summary, a level, what the system must do and the scale of each difficulty; Fill with AI can fill the form from a name and an optional link). They need no study session. Saving a problem also generates its interview at its own level (it can take a minute and you can cancel; the problem stays saved if it fails or is cancelled). Export saves the definitions of your problems to a JSON file and Import registers the problems of such a file on another machine or after a reset: a name that already exists is skipped, an invalid problem is reported, and nothing is generated until you press Start (challenges, attempts and History do not travel). Start asks for the difficulty (preselected from your profile) and, the first time you start a problem at a difficulty that is not generated yet, Athena generates the interview (it can take a minute and you can cancel); afterwards the same interview opens again with no wait, and History lists the finished attempts of every difficulty of that problem. Practice lists the challenges Athena writes from a study session you already had, so it practises what you actually studied. Practice challenges are generated only from folders where you turned the lab on: open the menu of the folder in the study tree and choose Enable Arch Lab (a flask marks the folder; every folder starts with it off, and Disable Arch Lab turns it off again without touching the challenges you already have). Use Generate practice, pick a session of an enabled folder, a difficulty (preselected from your profile) and what you want to practice, and the challenge joins the list. In a folder with the lab off the tutor does not offer exercises either.',
      'Each row shows the title, topic, difficulty, time limit, how many attempts you made and your status, never the scenario itself. Start opens the rules of the exam: the time limit, the minimum passing score and what leaving means. The exam draws in the diagram editor (draw.io), which needs an internet connection to load.',
      "During the exam you see the statement, the board, the tutor and the rubric. The clock has no pause and the attempt is never saved, so leaving discards it. Finish and evaluate asks for confirmation and sends the diagram; when time runs out a diagram with content is sent as it is and an empty board is discarded. The diagram is then evaluated in the same screen: the model picks a level per rubric criterion from a summary of your components and connections, a decision you did not draw is flagged as not enough evidence instead of guessed, and the app computes the score. If the evaluation fails, Try evaluating again runs it again. The tutor then asks you 5 questions about your choices, one at a time, each aimed at a rubric criterion (first the decisions your diagram did not show), with no time limit and no feedback until the end. Answer in free text or press I don't know. After the last answer a second evaluation measures what you understood, and the exam ends with the result: Passed or Failed, both scores, the minimum used and, when failed, the reasons; the statement, each criterion with its weight, level, justification and evidence (a criterion that was not judged says so instead of showing 0), the strengths, gaps and recommendations, your answers and the diagram, locked. Leaving during the questions discards the attempt; a finished one is kept and never removed. A challenge with finished attempts shows History, which lists them newest first and opens the same result later; the locked diagram needs an internet connection like the exam.",
      'You can also ask for an exercise from a study session: say that you want to practice and the tutor answers with an offer, Accept or Decline (Aceitar or Recusar when your assistant speaks Portuguese), with a Difficulty choice that starts at your experience level, so you pick Beginner, Intermediate or Advanced before accepting. The tutor never offers on its own. While the offer is pending the message box is disabled, even after you reopen the app. Decline removes the offer and keeps the conversation as it was. Accept asks what you want to practice, generates a practice challenge on it at the chosen difficulty and links it to the session; it does not start the exam by itself: the offer is replaced by an exercise card under the same message, with the challenge title, difficulty, time limit and progress (Not started, In progress, Needs improvement or Completed, as in the catalog). The card stays with the session, even after you reopen it or restart the app. Open in Architecture Lab opens the exam rules and the exam in the same window, linked to the session. When the exam ends, or you leave it, you come back to the same study session and the card shows the result: how many attempts you finished and the latest outcome, Passed or Failed, with the diagram and understanding scores. From then on the button reads Start again and a History button lists the finished attempts. If the generation fails the offer stays, with the error and Accept available again.',
    ],
    topics: [
      {
        term: 'Search and filters',
        description:
          'Search by title, topic or scenario, and filter by status, difficulty and topic; they combine.',
      },
      {
        term: 'Status',
        description:
          'Not started, In progress, Needs improvement or Completed. One passed attempt completes a challenge for good.',
      },
      {
        term: 'Exam',
        description:
          'One sitting: no pause, no resume. Closing the app or leaving discards the attempt, and a finished attempt is kept, graded by the diagram evaluation and the questions of the tutor.',
      },
      {
        term: 'Generate practice',
        description:
          'Needs a study session. It can be cancelled while it runs, and a failure stores nothing so you can try again.',
      },
    ],
  },
  {
    id: 'interactive-test',
    title: 'Interactive Test',
    status: 'available',
    summary: 'Tests of multiple-choice and true/false questions about what you studied.',
    body: [
      'The Interactive Test makes an exam from a study session you already had. Use Generate test with AI, pick the session, the number of questions (3 to 20) and the difficulty (preselected from your experience level), and Athena writes the questions from that session in your assistant language. The tests are listed newest first with the session, difficulty, number of questions and your latest grade out of 10, or Not taken yet.',
      'Take opens the test one question at a time, with a numbered strip that shows which ones are answered. You can change or clear an answer, but nothing is saved until you press Finish, so leaving discards the attempt and Athena asks before you go. The Finish button only appears once every question is answered, and it disappears again if you clear an answer. The grade is computed by the app, never by the model: correct answers over total, on a scale from 0 to 10.',
      'The result shows the grade, then every question with your answer, the correct one and an explanation, with a filter for the questions you missed. The answer key only appears here, at the end. Each test keeps its attempts: History lists them and opens any result, and Take again starts a new attempt.',
      'You can also ask for a test from a study session: say, for example, quiz me or give me a test, and the tutor answers with an offer, Accept or Decline (Aceitar or Recusar when your assistant speaks Portuguese), with the number of questions and the difficulty to choose before accepting. The tutor never offers on its own. While the offer is pending the message box is disabled, even after you reopen the app. Decline removes the offer. Accept writes the test and replaces the offer with a card under the same message, with the difficulty, the number of questions and your latest grade, which stays with the session. Take test opens the test in the same window; when it ends, or you leave it, you come back to the same study session (the result ends with Back to study session) and the card shows the new grade. If the test cannot be written the offer stays, with the error and Accept available again.',
    ],
    topics: [
      {
        term: 'Always tied to a session',
        description:
          'A test is written from one study session. It keeps the session title, so it stays in your list even if you delete the session; only deleting the test removes it.',
      },
      {
        term: 'No pass or fail',
        description:
          'The grade is only shown out of 10. Colors help you read it, but nothing is blocked or unlocked by it.',
      },
    ],
  },
  {
    id: 'mind-map',
    title: 'Mind Map',
    status: 'available',
    summary: 'A visual summary of a study session that you can edit, update and delete.',
    body: [
      "The Mind Map makes a map of the ideas in a study session you already had. Use Generate mind map with AI, pick the session, and Athena draws the map from that session's summary and notes, in your assistant language, with the topic at the center and its main ideas around it.",
      'Open shows the map in the draw.io editor, which needs an internet connection. You can move, rename, add and remove anything by hand and press Save; Athena asks before you leave with changes that are not saved. Update from session draws the map again from what the session contains now, which is useful after you studied more, and asks first because the changes you made by hand are lost. Delete removes the map.',
      "You can also ask for a mind map from a study session: say, for example, make a mind map, and the tutor answers with an offer, Accept or Decline (Aceitar or Recusar when your assistant speaks Portuguese). The tutor never offers on its own, and asking for a quiz or an exercise never produces a mind map offer. Accepting draws the map and leaves a card under the tutor's message with Open mind map, and Back to study session in the editor brings you back to the conversation.",
    ],
    topics: [
      {
        term: 'Stays after its session',
        description:
          'A mind map is drawn from a session but is kept on its own: deleting the session or its folder does not delete it. Use Delete on the map to remove it.',
      },
      {
        term: 'Needs the internet to edit',
        description:
          'The editor is the draw.io online embed, the same one the Architecture Lab uses. When the browser reports that it is offline, Athena says the editor needs an internet connection. If the browser reports a connection but the editor does not load, Athena only says that loading takes longer than usual. The rest of the app keeps working.',
      },
    ],
  },
  {
    id: 'reference',
    title: 'Quick reference',
    status: 'available',
    summary: 'Every capability in one line.',
    body: [
      'A scannable index of what the app does. Items belonging to the Knowledge Engine are described above as planned.',
    ],
    topics: [
      { term: 'Local account', description: 'Your data stays on your machine.' },
      {
        term: 'Profile',
        description: 'Area, level and study style shape every reply; edit them in the Profile tab.',
      },
      { term: 'Folders', description: 'Conversations grouped by subject, reopenable any time.' },
      { term: 'Socratic study', description: 'Opens with a question and keeps turns short.' },
      {
        term: 'Settings',
        description:
          'Choose the model behind each AI feature, set the minimum passing score for challenges, change your key, or reset: Reset local data erases your sessions, folders and knowledge but keeps your key, profile and usage history, while Factory reset also erases the key, profile and usage history so Athena starts over (the dialog lists what each deletes and keeps before anything runs); it applies immediately.',
      },
      {
        term: 'Backup',
        description:
          'Save your study content, usage history and preferences to a file and restore it later; your profile and OpenRouter key are never included, and a restore keeps them as they are. Connect Google Drive there to keep a copy of every backup in a folder you name, and to restore from it.',
      },
      {
        term: 'Architecture Lab',
        description:
          'Challenges generated from your study sessions, with progress at a glance and a History of every finished attempt.',
      },
      { term: 'Import notes', description: 'Athena reads your Markdown and text files.' },
      { term: 'Meaning search', description: 'Finds the right passage regardless of wording.' },
      { term: 'Source modes', description: 'Decide whether the model may fill gaps.' },
      { term: 'Session documents', description: 'Each session searches only its own documents.' },
    ],
  },
]

// plannedSectionIds reports which sections describe features that are
// specified but not yet built, so the screen can mark them.
function plannedSectionIds(): string[] {
  return DOCUMENTATION.filter((section) => section.status === 'planned').map(
    (section) => section.id,
  )
}

export { DOCUMENTATION, plannedSectionIds }
