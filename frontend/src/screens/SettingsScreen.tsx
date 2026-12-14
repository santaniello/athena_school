import { useEffect, useState } from 'react'
import { Button } from '@/components/ui/button'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { ModelSettingsSection } from '@/components/model-settings-section'
import { PassScoreSection } from '@/components/pass-score-section'
import { OpenRouterKeyForm } from '@/components/openrouter-key-form'
import { ResetLocalDataDialog, type ResetScope } from '@/components/reset-local-data-dialog'
import { hasOpenRouterKey } from '@/lib/openrouterKey'
import { FactoryReset, ResetLocalData } from '../../wailsjs/go/desktop/App'

// Lets the user pick the model behind each AI feature, set the minimum
// passing score of a challenge, edit the OpenRouter key and reset local data or the whole app. The profile fields live in ProfileScreen. See
// specs/phases/phase-01-desktop-mvp/08-settings.md.
function SettingsScreen() {
  const [hasKey, setHasKey] = useState<boolean | null>(null)
  const [isResetDialogOpen, setIsResetDialogOpen] = useState(false)
  const [isResetting, setIsResetting] = useState(false)
  const [resetError, setResetError] = useState('')

  useEffect(() => {
    void hasOpenRouterKey().then(setHasKey)
  }, [])

  async function handleReset(scope: ResetScope) {
    setResetError('')
    setIsResetting(true)
    try {
      // On success the app reloads (see ResetLocalData and FactoryReset in
      // internal/interfaces/desktop/reset.go), so there is nothing to
      // update here — this component is about to be torn down.
      await (scope === 'factory' ? FactoryReset() : ResetLocalData())
    } catch (err) {
      setResetError(err instanceof Error ? err.message : 'Failed to reset.')
      setIsResetting(false)
    }
  }

  return (
    <div className="thin-scroll mx-auto flex w-full max-w-2xl flex-col gap-8 overflow-y-auto pr-2">
      <ModelSettingsSection />

      <div className="border-t border-border pt-8">
        <PassScoreSection />
      </div>

      <div className="flex flex-col gap-4 border-t border-border pt-8">
        <h2 className="font-heading text-lg font-semibold text-foreground">OpenRouter key</h2>
        {hasKey !== null && (
          <p className="text-sm text-muted-foreground">
            {hasKey
              ? 'A key is already configured. For security, it is never shown again — enter a new one below to replace it.'
              : 'No key configured yet.'}
          </p>
        )}
        <OpenRouterKeyForm onSaved={() => setHasKey(true)} />
      </div>

      <div className="flex flex-col gap-4 border-t border-border pt-8">
        <h2 className="font-heading text-lg font-semibold text-destructive">Danger zone</h2>
        <p className="text-sm text-muted-foreground">
          Permanently delete your study data, or erase the app back to its first launch. You will
          see what each option deletes and keeps before anything runs.
        </p>
        {resetError && (
          <Alert variant="destructive">
            <AlertDescription>{resetError}</AlertDescription>
          </Alert>
        )}
        <Button
          type="button"
          variant="destructive"
          className="self-start"
          onClick={() => setIsResetDialogOpen(true)}
        >
          Reset data…
        </Button>
      </div>

      <ResetLocalDataDialog
        open={isResetDialogOpen}
        pending={isResetting}
        onCancel={() => setIsResetDialogOpen(false)}
        onConfirm={(scope) => void handleReset(scope)}
      />
    </div>
  )
}

export default SettingsScreen
