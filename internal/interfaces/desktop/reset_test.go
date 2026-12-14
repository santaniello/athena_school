package desktop

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	applicationreset "github.com/santaniello/athena/internal/application/reset"
	domainconfig "github.com/santaniello/athena/internal/domain/config"
	configmocks "github.com/santaniello/athena/internal/domain/config/mocks"
	"github.com/santaniello/athena/internal/domain/knowledge"
	knowledgemocks "github.com/santaniello/athena/internal/domain/knowledge/mocks"
	llmmocks "github.com/santaniello/athena/internal/domain/llm/mocks"
	profilemocks "github.com/santaniello/athena/internal/domain/profile/mocks"
	domainreset "github.com/santaniello/athena/internal/domain/reset"
	resetmocks "github.com/santaniello/athena/internal/domain/reset/mocks"
)

func newTestResetApp(
	t *testing.T,
	resetter *resetmocks.MockResetter,
	vectorStore *knowledgemocks.MockVectorStore,
) (app *App, reloaded *bool) {
	t.Helper()
	service := applicationreset.NewService(resetter, vectorStore, nil, nil)
	app = NewApp(nil, nil, nil, nil, nil, nil, nil, nil, nil, service)
	app.Startup(context.Background())
	reloaded = new(bool)
	app.reloadApp = func(context.Context) { *reloaded = true }
	return app, reloaded
}

func TestApp_ResetLocalData_resetsStorageThenReloadsTheApp(t *testing.T) {
	// Given an App backed by a resetter and vector store that both succeed
	resetter := resetmocks.NewMockResetter(t)
	resetter.EXPECT().Reset(context.Background(), domainreset.ScopeContent).Return(nil).Once()
	vectorStore := knowledgemocks.NewMockVectorStore(t)
	vectorStore.EXPECT().ReplaceAll(context.Background(), []knowledge.Chunk(nil)).Return(nil).Once()
	app, reloaded := newTestResetApp(t, resetter, vectorStore)

	// When resetting local data
	err := app.ResetLocalData()

	// Then it succeeds and the app is reloaded
	require.NoError(t, err)
	assert.True(t, *reloaded)
}

func TestApp_ResetLocalData_reloadsTheAppEvenWhenTheVectorIndexFailsToClear(t *testing.T) {
	// Given an App whose resetter succeeds but whose vector store fails to
	// clear, after the durable delete has already happened
	resetter := resetmocks.NewMockResetter(t)
	resetter.EXPECT().Reset(context.Background(), domainreset.ScopeContent).Return(nil).Once()
	vectorStore := knowledgemocks.NewMockVectorStore(t)
	vectorStore.EXPECT().ReplaceAll(context.Background(), []knowledge.Chunk(nil)).Return(assert.AnError).Once()
	app, reloaded := newTestResetApp(t, resetter, vectorStore)

	// When resetting local data
	err := app.ResetLocalData()

	// Then it still succeeds and reloads — SQLite is already durably empty,
	// so a stale UI would be worse than a briefly stale in-memory index
	require.NoError(t, err)
	assert.True(t, *reloaded)
}

func TestApp_ResetLocalData_propagatesError_withoutReloadingTheApp(t *testing.T) {
	// Given an App backed by a resetter that fails
	resetter := resetmocks.NewMockResetter(t)
	resetter.EXPECT().Reset(context.Background(), domainreset.ScopeContent).Return(assert.AnError).Once()
	vectorStore := knowledgemocks.NewMockVectorStore(t)
	app, reloaded := newTestResetApp(t, resetter, vectorStore)

	// When resetting local data
	err := app.ResetLocalData()

	// Then the error is surfaced unchanged and the app is never reloaded
	assert.ErrorIs(t, err, assert.AnError)
	assert.False(t, *reloaded)
}

func newTestFactoryResetApp(
	t *testing.T,
	resetter *resetmocks.MockResetter,
	profiles *profilemocks.MockStore,
	configStore *configmocks.MockStore,
	keys *llmmocks.MockAPIKeyUpdater,
) (app *App, reloaded *bool) {
	t.Helper()
	vectorStore := knowledgemocks.NewMockVectorStore(t)
	vectorStore.EXPECT().ReplaceAll(context.Background(), []knowledge.Chunk(nil)).Return(nil).Maybe()
	service := applicationreset.NewService(resetter, vectorStore, profiles, configStore)
	app = NewApp(nil, profiles, configStore, nil, nil, nil, nil, keys, nil, service)
	app.Startup(context.Background())
	reloaded = new(bool)
	app.reloadApp = func(context.Context) { *reloaded = true }
	return app, reloaded
}

func TestApp_FactoryReset_erasesRegistrationEmptiesTheLiveKeyAndReloadsTheApp(t *testing.T) {
	// Given an App whose storage, profile and config resets all succeed
	resetter := resetmocks.NewMockResetter(t)
	resetter.EXPECT().Reset(context.Background(), domainreset.ScopeFactory).Return(nil).Once()
	profiles := profilemocks.NewMockStore(t)
	profiles.EXPECT().Delete().Return(nil).Once()
	configStore := configmocks.NewMockStore(t)
	configStore.EXPECT().Load().Return(domainconfig.Config{OpenRouterKey: "k"}, nil).Once()
	configStore.EXPECT().Save(domainconfig.Config{}).Return(nil).Once()
	keys := llmmocks.NewMockAPIKeyUpdater(t)
	keys.EXPECT().SetAPIKey("").Once()
	app, reloaded := newTestFactoryResetApp(t, resetter, profiles, configStore, keys)

	// When running the factory reset
	err := app.FactoryReset()

	// Then it succeeds, the live client forgot its key and the app reloads
	require.NoError(t, err)
	assert.True(t, *reloaded)
}

func TestApp_FactoryReset_propagatesError_withoutReloadingOrTouchingTheLiveKey(t *testing.T) {
	// Given an App whose storage reset fails
	resetter := resetmocks.NewMockResetter(t)
	resetter.EXPECT().Reset(context.Background(), domainreset.ScopeFactory).Return(assert.AnError).Once()
	app, reloaded := newTestFactoryResetApp(t, resetter, profilemocks.NewMockStore(t),
		configmocks.NewMockStore(t), llmmocks.NewMockAPIKeyUpdater(t))

	// When running the factory reset
	err := app.FactoryReset()

	// Then the error is surfaced and nothing reloads
	assert.ErrorIs(t, err, assert.AnError)
	assert.False(t, *reloaded)
}
