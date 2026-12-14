package reset_test

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/santaniello/athena/internal/application/reset"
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
	service := reset.NewService(resetter, vectorStore, nil, nil)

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
	service := reset.NewService(resetter, vectorStore, nil, nil)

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
	service := reset.NewService(resetter, vectorStore, nil, nil, reset.WithLogger(slog.New(slog.NewTextHandler(&logged, nil))))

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
	service := reset.NewService(newFactoryResetter(t), emptyVectorStore(t), profiles, configStore)

	// When running the factory reset
	err := service.FactoryReset(context.Background())

	// Then it succeeds, the profile is deleted before the key, and every
	// other config setting was written back untouched
	require.NoError(t, err)
	assert.Equal(t, []string{"profile", "key"}, order)
}

func TestFactoryReset_stopsBeforeTheProfileWhenTheStorageResetFails(t *testing.T) {
	// Given a resetter that fails, so profile and config must not be touched
	resetter := resetmocks.NewMockResetter(t)
	resetter.EXPECT().Reset(context.Background(), domainreset.ScopeFactory).Return(assert.AnError).Once()
	service := reset.NewService(resetter, knowledgemocks.NewMockVectorStore(t),
		profilemocks.NewMockStore(t), configmocks.NewMockStore(t))

	// When running the factory reset
	err := service.FactoryReset(context.Background())

	// Then the error is surfaced
	assert.ErrorIs(t, err, assert.AnError)
}

func TestFactoryReset_stopsBeforeTheKeyWhenDeletingTheProfileFails(t *testing.T) {
	// Given a profile store that fails to delete
	profiles := profilemocks.NewMockStore(t)
	profiles.EXPECT().Delete().Return(assert.AnError).Once()
	service := reset.NewService(newFactoryResetter(t), emptyVectorStore(t), profiles, configmocks.NewMockStore(t))

	// When running the factory reset
	err := service.FactoryReset(context.Background())

	// Then the error is surfaced and the key is left alone
	assert.ErrorIs(t, err, assert.AnError)
}

func TestFactoryReset_succeedsWhenThereIsNoConfigFileToClear(t *testing.T) {
	// Given a config that was never written
	profiles := profilemocks.NewMockStore(t)
	profiles.EXPECT().Delete().Return(nil).Once()
	configStore := configmocks.NewMockStore(t)
	configStore.EXPECT().Load().Return(domainconfig.Config{}, fmt.Errorf("configfile: reading config file: %w", os.ErrNotExist)).Once()
	service := reset.NewService(newFactoryResetter(t), emptyVectorStore(t), profiles, configStore)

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
	service := reset.NewService(newFactoryResetter(t), emptyVectorStore(t), profiles, configStore)

	// When running the factory reset
	err := service.FactoryReset(context.Background())

	// Then the error is surfaced, since the key may still be on disk
	assert.ErrorIs(t, err, assert.AnError)
}

func TestFactoryReset_reportsAKeyThatCannotBeSavedBack(t *testing.T) {
	// Given a config whose save fails
	profiles := profilemocks.NewMockStore(t)
	profiles.EXPECT().Delete().Return(nil).Once()
	configStore := configmocks.NewMockStore(t)
	configStore.EXPECT().Load().Return(domainconfig.Config{OpenRouterKey: "k"}, nil).Once()
	configStore.EXPECT().Save(domainconfig.Config{}).Return(assert.AnError).Once()
	service := reset.NewService(newFactoryResetter(t), emptyVectorStore(t), profiles, configStore)

	// When running the factory reset
	err := service.FactoryReset(context.Background())

	// Then the error is surfaced
	assert.ErrorIs(t, err, assert.AnError)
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
	service := reset.NewService(newFactoryResetter(t), vectorStore, profiles, configStore,
		reset.WithLogger(slog.New(slog.NewTextHandler(&logged, nil))))

	// When running the factory reset
	err := service.FactoryReset(context.Background())

	// Then it succeeds and the failed clearing is a WARN for this operation
	require.NoError(t, err)
	assert.Contains(t, logged.String(), "operation=factory_reset")
}
