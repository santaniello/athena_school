package desktop

import (
	"errors"

	applicationreset "github.com/santaniello/athena/internal/application/reset"
)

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
// specs/phases/phase-01-desktop-mvp/16-factory-reset.md. A failure before
// anything is erased returns without reloading. Once the study data is gone
// the app always reloads, so the UI never shows deleted data: a failure to
// erase the registration after that is logged, and running the factory
// reset again finishes it.
func (a *App) FactoryReset() error {
	err := a.withoutDriveLogin(func() error { return a.reset.FactoryReset(a.ctx) })
	if err != nil && !errors.Is(err, applicationreset.ErrRegistrationNotErased) {
		return err
	}
	if err != nil {
		a.events().Error("factory reset left the registration in place", "error", err)
	}
	a.reloadApp(a.ctx)
	return nil
}
