// The Learning summary dialog's strings in English. They follow the profile's
// assistant language like the Session progress dialog's (see ../index.ts). The
// Portuguese file must hold exactly the same keys.
export const learningSummaryEn = {
  close: 'Close',
  title: 'Learning summary',
  description:
    'What you learned in this session so far, written by the AI from the conversation and the tutor’s observations. It may contain mistakes.',
  loading: 'Loading the learning summary...',
  loadFailed: 'Could not load the learning summary.',
  empty:
    'No learning summary yet. Generate one to see the concepts, key points and gaps of this session.',
  generate: 'Generate summary',
  regenerate: 'Regenerate',
  generating: 'Writing the summary... this can take a minute.',
  cancel: 'Cancel',
  retry: 'Try again',
  stale: 'The session moved on since this summary was written.',
  waitForReply: 'Wait for the tutor’s reply to finish.',
  generatedAt: 'Generated {{date}} with {{model}}',
  errors: {
    nothing_to_summarize: 'There is nothing to summarize yet. Talk to the tutor first.',
    invalid_generation: 'The generated summary was not valid. Try again.',
    generation_in_progress: 'A learning summary is already being generated.',
    session_not_found: 'This study session no longer exists.',
    cancelled: 'The generation was cancelled.',
    timeout: 'The request took too long. Try again.',
    generic: 'Could not generate the learning summary. Try again.',
  },
}
