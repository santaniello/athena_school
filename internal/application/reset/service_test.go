package reset_test

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/santaniello/athena/internal/application/reset"
	resetappmocks "github.com/santaniello/athena/internal/application/reset/mocks"
	domainbackup "github.com/santaniello/athena/internal/domain/backup"
	domainconfig "github.com/santaniello/athena/internal/domain/config"
	configmocks "github.com/santaniello/athena/internal/domain/config/mocks"
	"github.com/santaniello/athena/internal/domain/knowledge"
	knowledgemocks "github.com/santaniello/athena/internal/domain/knowledge/mocks"
	profilemocks "github.com/santaniello/athena/internal/domain/profile/mocks"
	domainreset "github.com/santaniello/athena/internal/domain/reset"
	resetmocks "github.com/santaniello/athena/internal/domain/reset/mocks"
)

func TestResetLocalData_clearsStorageThenEmptiesTheVectorIndex(t *testing.T) {
	// Given a resetter that succeeds and a vector store ready to be replaced
	resetter := resetmocks.NewMockResetter(t)
	resetter.EXPECT().Reset(context.Background(), domainreset.ScopeContent).Return(nil).Once()
	vectorStore := knowledgemocks.NewMockVectorStore(t)
	vectorStore.EXPECT().ReplaceAll(context.Background(), []knowledge.Chunk(nil)).Return(nil).Once()
	service := reset.NewService(resetter, vectorStore, freeIndex(t, nil), nil, nil, nil)

	// When resetting local data
	err := service.ResetLocalData(context.Background())

	// Then it succeeds
	require.NoError(t, err)
}

func TestResetLocalData_propagatesResetterError_withoutTouchingTheVectorIndex(t *testing.T) {
	// Given a resetter that fails
	resetter := resetmocks.NewMockResetter(t)
	resetter.EXPECT().Reset(context.Background(), domainreset.ScopeContent).Return(assert.AnError).Once()
	vectorStore := knowledgemocks.NewMockVectorStore(t)
	service := reset.NewService(resetter, vectorStore, freeIndex(t, nil), nil, nil, nil)

	// When resetting local data
	err := service.ResetLocalData(context.Background())

	// Then the error is surfaced unchanged, and the vector store is never touched
	assert.ErrorIs(t, err, assert.AnError)
}

func TestResetLocalData_succeedsEvenWhenTheVectorIndexFailsToClear(t *testing.T) {
	// Given a resetter that succeeds but a vector store that fails to clear,
	// after the durable delete has already happened
	resetter := resetmocks.NewMockResetter(t)
	resetter.EXPECT().Reset(context.Background(), domainreset.ScopeContent).Return(nil).Once()
	vectorStore := knowledgemocks.NewMockVectorStore(t)
	vectorStore.EXPECT().ReplaceAll(context.Background(), []knowledge.Chunk(nil)).Return(assert.AnError).Once()
	var logged bytes.Buffer
	service := reset.NewService(resetter, vectorStore, freeIndex(t, nil), nil, nil, nil, reset.WithLogger(slog.New(slog.NewTextHandler(&logged, nil))))

	// When resetting local data
	err := service.ResetLocalData(context.Background())

	// Then it still succeeds, and the failed clearing is a WARN in the log
	assert.Contains(t, logged.String(), "level=WARN")
	assert.Contains(t, logged.String(), "clearing the vector index failed")
	assert.Contains(t, logged.String(), "operation=reset_local_data")
	// and it still succeeds — the caller reloads the UI regardless, since
	// SQLite is already durably empty and stale UI would be worse than a
	// briefly stale in-memory index
	require.NoError(t, err)
}

// hasDeadline matches the bounded context every wait of a reset runs under.
func hasDeadline() any {
	return mock.MatchedBy(func(ctx context.Context) bool {
		_, ok := ctx.Deadline()
		return ok
	})
}

// freeIndex is an index guard whose reservation is free; events, when not
// nil, records when it is taken and released.
func freeIndex(t *testing.T, events *[]string) *resetappmocks.MockIndexGuard {
	t.Helper()
	index := resetappmocks.NewMockIndexGuard(t)
	index.EXPECT().AwaitMutation(hasDeadline()).RunAndReturn(func(context.Context) error {
		if events != nil {
			*events = append(*events, "reserve index")
		}
		return nil
	}).Once()
	index.EXPECT().EndMutation().Run(func() {
		if events != nil {
			*events = append(*events, "release index")
		}
	}).Once()
	return index
}

func newFactoryResetter(t *testing.T) *resetmocks.MockResetter {
	t.Helper()
	resetter := resetmocks.NewMockResetter(t)
	resetter.EXPECT().Reset(context.Background(), domainreset.ScopeFactory).Return(nil).Once()
	return resetter
}

func emptyVectorStore(t *testing.T) *knowledgemocks.MockVectorStore {
	t.Helper()
	vectorStore := knowledgemocks.NewMockVectorStore(t)
	vectorStore.EXPECT().ReplaceAll(context.Background(), []knowledge.Chunk(nil)).Return(nil).Once()
	return vectorStore
}

// suspendingLLM is a live LLM client whose calls suspend; events records, in
// order, the suspension, the live key being emptied and the resumption.
func suspendingLLM(t *testing.T, events *[]string) *resetappmocks.MockLiveLLM {
	t.Helper()
	llm := resetappmocks.NewMockLiveLLM(t)
	llm.EXPECT().SuspendCalls(hasDeadline()).RunAndReturn(func(context.Context) (func(), error) {
		*events = append(*events, "suspend")
		return func() { *events = append(*events, "resume") }, nil
	}).Once()
	llm.EXPECT().SetAPIKey("").Run(func(string) { *events = append(*events, "live key") }).Maybe()
	return llm
}

func TestFactoryReset_clearsStorageThenTheProfileThenOnlyTheKey(t *testing.T) {
	// Given a config with a key and preferences, and a profile
	profiles := profilemocks.NewMockStore(t)
	configStore := configmocks.NewMockStore(t)
	configStore.EXPECT().Load().Return(domainconfig.Config{
		OpenRouterKey: "sk-or-secret",
		Models:        domainconfig.ModelSettings{Study: "model-a"},
		PassScore:     70,
	}, nil).Once()
	var order []string
	resetter := resetmocks.NewMockResetter(t)
	resetter.EXPECT().Reset(context.Background(), domainreset.ScopeFactory).RunAndReturn(func(context.Context, domainreset.Scope) error {
		order = append(order, "storage")
		return nil
	}).Once()
	profiles.EXPECT().Delete().RunAndReturn(func() error {
		order = append(order, "profile")
		return nil
	}).Once()
	configStore.EXPECT().Save(domainconfig.Config{
		Models:    domainconfig.ModelSettings{Study: "model-a"},
		PassScore: 70,
	}).RunAndReturn(func(domainconfig.Config) error {
		order = append(order, "key")
		return nil
	}).Once()
	service := reset.NewService(resetter, emptyVectorStore(t), freeIndex(t, &order), profiles, configStore, suspendingLLM(t, &order))

	// When running the factory reset
	err := service.FactoryReset(context.Background())

	// Then it succeeds with the LLM calls suspended throughout, the storage
	// is cleared while the index is reserved against imports, the profile
	// is deleted before the key, the live client forgets the key before its
	// calls resume, and every other config setting was written back untouched
	require.NoError(t, err)
	assert.Equal(t, []string{"suspend", "reserve index", "storage", "release index", "profile", "key", "live key", "resume"}, order)
}

func TestFactoryReset_stopsBeforeTheProfileWhenTheStorageResetFails(t *testing.T) {
	// Given a resetter that fails, so profile and config must not be touched
	resetter := resetmocks.NewMockResetter(t)
	resetter.EXPECT().Reset(context.Background(), domainreset.ScopeFactory).Return(assert.AnError).Once()
	var events []string
	service := reset.NewService(resetter, knowledgemocks.NewMockVectorStore(t), freeIndex(t, nil),
		profilemocks.NewMockStore(t), configmocks.NewMockStore(t), suspendingLLM(t, &events))

	// When running the factory reset
	err := service.FactoryReset(context.Background())

	// Then the error is surfaced, nothing was erased, and the calls resume
	// with the live key untouched
	assert.ErrorIs(t, err, assert.AnError)
	assert.NotErrorIs(t, err, reset.ErrRegistrationNotErased)
	assert.Equal(t, []string{"suspend", "resume"}, events)
}

func TestFactoryReset_erasesNothingWhenTheRunningCallsDoNotStop(t *testing.T) {
	// Given running LLM calls that do not return in time
	llm := resetappmocks.NewMockLiveLLM(t)
	llm.EXPECT().SuspendCalls(hasDeadline()).Return(nil, context.DeadlineExceeded).Once()
	service := reset.NewService(resetmocks.NewMockResetter(t), knowledgemocks.NewMockVectorStore(t), resetappmocks.NewMockIndexGuard(t),
		profilemocks.NewMockStore(t), configmocks.NewMockStore(t), llm)

	// When running the factory reset
	err := service.FactoryReset(context.Background())

	// Then the error is surfaced and the storage, profile and key are untouched
	assert.ErrorIs(t, err, context.DeadlineExceeded)
	assert.NotErrorIs(t, err, reset.ErrRegistrationNotErased)
}

func TestFactoryReset_stopsBeforeTheKeyWhenDeletingTheProfileFails(t *testing.T) {
	// Given a profile store that fails to delete
	profiles := profilemocks.NewMockStore(t)
	profiles.EXPECT().Delete().Return(assert.AnError).Once()
	var events []string
	service := reset.NewService(newFactoryResetter(t), emptyVectorStore(t), freeIndex(t, nil), profiles, configmocks.NewMockStore(t), suspendingLLM(t, &events))

	// When running the factory reset
	err := service.FactoryReset(context.Background())

	// Then the error says the content is gone but the registration is not,
	// and the key is left alone, on disk and in the live client
	assert.ErrorIs(t, err, assert.AnError)
	assert.ErrorIs(t, err, reset.ErrRegistrationNotErased)
	assert.Equal(t, []string{"suspend", "resume"}, events)
}

func TestFactoryReset_succeedsWhenThereIsNoConfigFileToClear(t *testing.T) {
	// Given a config that was never written
	profiles := profilemocks.NewMockStore(t)
	profiles.EXPECT().Delete().Return(nil).Once()
	configStore := configmocks.NewMockStore(t)
	configStore.EXPECT().Load().Return(domainconfig.Config{}, fmt.Errorf("configfile: reading config file: %w", os.ErrNotExist)).Once()
	var events []string
	service := reset.NewService(newFactoryResetter(t), emptyVectorStore(t), freeIndex(t, nil), profiles, configStore, suspendingLLM(t, &events))

	// When running the factory reset
	err := service.FactoryReset(context.Background())

	// Then there is no key to clear and it succeeds
	assert.NoError(t, err)
}

func TestFactoryReset_reportsAConfigThatCannotBeRead(t *testing.T) {
	// Given a config that fails to load for another reason
	profiles := profilemocks.NewMockStore(t)
	profiles.EXPECT().Delete().Return(nil).Once()
	configStore := configmocks.NewMockStore(t)
	configStore.EXPECT().Load().Return(domainconfig.Config{}, assert.AnError).Once()
	var events []string
	service := reset.NewService(newFactoryResetter(t), emptyVectorStore(t), freeIndex(t, nil), profiles, configStore, suspendingLLM(t, &events))

	// When running the factory reset
	err := service.FactoryReset(context.Background())

	// Then the error is surfaced, since the key may still be on disk, and
	// the live client keeps the key too
	assert.ErrorIs(t, err, assert.AnError)
	assert.ErrorIs(t, err, reset.ErrRegistrationNotErased)
	assert.Equal(t, []string{"suspend", "resume"}, events)
}

func TestFactoryReset_reportsAKeyThatCannotBeSavedBack(t *testing.T) {
	// Given a config whose save fails
	profiles := profilemocks.NewMockStore(t)
	profiles.EXPECT().Delete().Return(nil).Once()
	configStore := configmocks.NewMockStore(t)
	configStore.EXPECT().Load().Return(domainconfig.Config{OpenRouterKey: "k"}, nil).Once()
	configStore.EXPECT().Save(domainconfig.Config{}).Return(assert.AnError).Once()
	var events []string
	service := reset.NewService(newFactoryResetter(t), emptyVectorStore(t), freeIndex(t, nil), profiles, configStore, suspendingLLM(t, &events))

	// When running the factory reset
	err := service.FactoryReset(context.Background())

	// Then the error is surfaced and the live client keeps the key
	assert.ErrorIs(t, err, assert.AnError)
	assert.ErrorIs(t, err, reset.ErrRegistrationNotErased)
	assert.Equal(t, []string{"suspend", "resume"}, events)
}

func TestFactoryReset_succeedsEvenWhenTheVectorIndexFailsToClear(t *testing.T) {
	// Given a vector store that fails after the durable delete
	vectorStore := knowledgemocks.NewMockVectorStore(t)
	vectorStore.EXPECT().ReplaceAll(context.Background(), []knowledge.Chunk(nil)).Return(assert.AnError).Once()
	profiles := profilemocks.NewMockStore(t)
	profiles.EXPECT().Delete().Return(nil).Once()
	configStore := configmocks.NewMockStore(t)
	configStore.EXPECT().Load().Return(domainconfig.Config{OpenRouterKey: "k"}, nil).Once()
	configStore.EXPECT().Save(domainconfig.Config{}).Return(nil).Once()
	var logged bytes.Buffer
	var events []string
	service := reset.NewService(newFactoryResetter(t), vectorStore, freeIndex(t, nil), profiles, configStore, suspendingLLM(t, &events),
		reset.WithLogger(slog.New(slog.NewTextHandler(&logged, nil))))

	// When running the factory reset
	err := service.FactoryReset(context.Background())

	// Then it succeeds and the failed clearing is a WARN for this operation
	require.NoError(t, err)
	assert.Contains(t, logged.String(), "operation=factory_reset")
}

func TestResetLocalData_deletesNothingWhileAnImportKeepsTheIndexReserved(t *testing.T) {
	// Given an import that keeps the index reserved past the wait
	index := resetappmocks.NewMockIndexGuard(t)
	index.EXPECT().AwaitMutation(hasDeadline()).Return(context.DeadlineExceeded).Once()
	service := reset.NewService(resetmocks.NewMockResetter(t), knowledgemocks.NewMockVectorStore(t), index, nil, nil, nil)

	// When resetting local data
	err := service.ResetLocalData(context.Background())

	// Then the error is surfaced and neither the storage nor the index is touched
	assert.ErrorIs(t, err, context.DeadlineExceeded)
}

func TestFactoryReset_disconnectsTheRemoteBackups(t *testing.T) {
	for name, tc := range map[string]struct {
		result  error
		want    error
		warning bool
	}{
		"disconnected":               {nil, nil, false},
		"not revoked at google":      {domainbackup.ErrNotRevoked, nil, true},
		"credentials still in place": {assert.AnError, reset.ErrRegistrationNotErased, false},
	} {
		t.Run(name, func(t *testing.T) {
			// Given a connected Google Drive
			profiles := profilemocks.NewMockStore(t)
			profiles.EXPECT().Delete().Return(nil).Once()
			configStore := configmocks.NewMockStore(t)
			var order []string
			remote := resetappmocks.NewMockRemoteDisconnector(t)
			remote.EXPECT().Disconnect(context.Background()).RunAndReturn(func(context.Context) error {
				order = append(order, "disconnect")
				return tc.result
			}).Once()
			configStore.EXPECT().Load().Return(domainconfig.Config{OpenRouterKey: "k"}, nil).Once()
			configStore.EXPECT().Save(domainconfig.Config{}).RunAndReturn(func(domainconfig.Config) error {
				order = append(order, "key")
				return nil
			}).Once()
			var logged bytes.Buffer
			service := reset.NewService(newFactoryResetter(t), emptyVectorStore(t), freeIndex(t, nil), profiles, configStore, suspendingLLM(t, &order),
				reset.WithRemoteBackups(remote), reset.WithLogger(slog.New(slog.NewTextHandler(&logged, nil))))

			// When running the factory reset
			err := service.FactoryReset(context.Background())

			// Then the key is erased in every case, and only credentials left
			// behind make it incomplete
			assert.ErrorIs(t, err, tc.want)
			assert.Equal(t, []string{"suspend", "disconnect", "key", "live key", "resume"}, order)
			assert.Equal(t, tc.warning, strings.Contains(logged.String(), "could not be revoked"))
		})
	}
}
