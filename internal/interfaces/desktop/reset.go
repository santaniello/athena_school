package desktop

// ResetLocalData permanently deletes every study session, user-created
// folder, knowledge item and Architecture Lab challenge (with its attempts),
// then reloads the app so every piece of UI
// state (folder tree, topic tree, review badges) reflects the empty state
// — see specs/phases/phase-01-desktop-mvp/13-reset-local-data.md. The
// OpenRouter key and onboarding profile are untouched, and the app window
// never closes: only a failed reset returns without reloading.
func (a *App) ResetLocalData() error {
	if err := a.reset.ResetLocalData(a.ctx); err != nil {
		return err
	}
	a.reloadApp(a.ctx)
	return nil
}

// FactoryReset does what ResetLocalData does and also erases the onboarding
// profile, the usage history and the OpenRouter key, so the app comes back
// on the key gate and onboarding — see
// specs/phases/phase-01-desktop-mvp/16-factory-reset.md. The live LLM client
// forgets its key too, then the app reloads; a failure returns without
// reloading.
func (a *App) FactoryReset() error {
	if err := a.reset.FactoryReset(a.ctx); err != nil {
		return err
	}
	a.apiKeyUpdater.SetAPIKey("")
	a.reloadApp(a.ctx)
	return nil
}
