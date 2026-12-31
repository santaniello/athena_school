package backup_test

import (
	"context"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/santaniello/athena/internal/application/backup"
	domainbackup "github.com/santaniello/athena/internal/domain/backup"
	backupdomainmocks "github.com/santaniello/athena/internal/domain/backup/mocks"
	domainconfig "github.com/santaniello/athena/internal/domain/config"
	"github.com/santaniello/athena/internal/domain/secret"
)

const (
	folderID   = "folder-1"
	folderName = "Athena Backups"
)

var (
	background  = context.Background()
	credentials = domainbackup.RemoteCredentials{ClientID: "123-abc.apps.googleusercontent.com", ClientSecret: "shh"}
	connected   = domainconfig.GoogleDrive{Connected: true, Enabled: true, FolderName: folderName, FolderID: folderID}
)

// memoryConfig is an in-memory config.Store.
type memoryConfig struct {
	cfg              domainconfig.Config
	loadErr, saveErr error
	saves            int
}

func (m *memoryConfig) Load() (domainconfig.Config, error) { return m.cfg, m.loadErr }

func (m *memoryConfig) Save(cfg domainconfig.Config) error {
	if m.saveErr != nil {
		return m.saveErr
	}
	m.saves++
	m.cfg = cfg
	return nil
}

type remoteFixture struct {
	account *backupdomainmocks.MockRemoteAccount
	store   *backupdomainmocks.MockRemoteStore
	archive *backupdomainmocks.MockArchive
	config  *memoryConfig
	service *backup.RemoteService
}

func newRemoteFixture(t *testing.T, drive domainconfig.GoogleDrive) *remoteFixture {
	t.Helper()
	f := &remoteFixture{
		account: backupdomainmocks.NewMockRemoteAccount(t),
		store:   backupdomainmocks.NewMockRemoteStore(t),
		archive: backupdomainmocks.NewMockArchive(t),
		config:  &memoryConfig{cfg: domainconfig.Config{OpenRouterKey: "key", GoogleDrive: drive}},
	}
	f.service = backup.NewRemoteService(f.account, f.store, f.archive, f.config)
	return f
}

func TestRemoteStatus_readsOnlyTheConfig(t *testing.T) {
	// Given a connected config, when asking the status
	got, err := newRemoteFixture(t, connected).service.Status()

	// Then it is what the config says; the mocks prove the keychain was not read
	require.NoError(t, err)
	assert.Equal(t, connected, got)
}

func TestRemoteStatus_withoutAConfigFileOrWithABrokenOne(t *testing.T) {
	// Given no config file
	f := newRemoteFixture(t, domainconfig.GoogleDrive{})
	f.config.loadErr = os.ErrNotExist

	// When asking the status, then it is not connected
	got, err := f.service.Status()
	require.NoError(t, err)
	assert.False(t, got.Connected)

	// and a config that cannot be read is an error
	f.config.loadErr = assert.AnError
	_, err = f.service.Status()
	assert.ErrorIs(t, err, assert.AnError)
}

func TestRemoteConnect_logsInPreparesTheFolderAndTurnsTheCopyOn(t *testing.T) {
	// Given a login that works; the pasted values have spaces around them
	f := newRemoteFixture(t, domainconfig.GoogleDrive{})
	f.account.EXPECT().Connect(background, credentials).Return(nil).Once()
	f.store.EXPECT().EnsureFolder(background, folderName).Return(folderID, nil).Once()

	// When connecting
	err := f.service.Connect(background, domainbackup.RemoteCredentials{
		ClientID: " " + credentials.ClientID + "\n", ClientSecret: " shh ",
	}, " "+folderName)

	// Then the config says so and keeps the rest
	require.NoError(t, err)
	assert.Equal(t, domainconfig.Config{OpenRouterKey: "key", GoogleDrive: connected}, f.config.cfg)
}

func TestRemoteConnect_refusesInvalidInputBeforeTheLogin(t *testing.T) {
	// Given a service whose account must not be called
	f := newRemoteFixture(t, domainconfig.GoogleDrive{})

	// When connecting with a bad folder, then with a bad client
	folderErr := f.service.Connect(background, credentials, "a/b")
	clientErr := f.service.Connect(background, domainbackup.RemoteCredentials{ClientID: "x"}, folderName)

	// Then both are refused
	assert.ErrorIs(t, folderErr, domainbackup.ErrInvalidFolderName)
	assert.ErrorIs(t, clientErr, domainbackup.ErrInvalidClientID)
}

func TestRemoteConnect_aFailedLoginChangesNothing(t *testing.T) {
	// Given a user who denies the access
	f := newRemoteFixture(t, domainconfig.GoogleDrive{})
	f.account.EXPECT().Connect(background, credentials).Return(domainbackup.ErrConsentDenied).Once()

	// When connecting, then the config is not written
	assert.ErrorIs(t, f.service.Connect(background, credentials, folderName), domainbackup.ErrConsentDenied)
	assert.Zero(t, f.config.saves)
}

func TestRemoteConnect_staysConnectedWhenOnlyTheFolderFails(t *testing.T) {
	// Given a project whose Drive API is off
	f := newRemoteFixture(t, domainconfig.GoogleDrive{})
	f.account.EXPECT().Connect(background, credentials).Return(nil).Once()
	f.store.EXPECT().EnsureFolder(background, folderName).Return("", domainbackup.ErrRemoteAPIDisabled).Once()

	// When connecting
	err := f.service.Connect(background, credentials, folderName)

	// Then the reason is returned and the user can save the folder later
	require.ErrorIs(t, err, domainbackup.ErrRemoteAPIDisabled)
	assert.Equal(t, domainconfig.GoogleDrive{Connected: true, Enabled: true, FolderName: folderName}, f.config.cfg.GoogleDrive)
}

func TestRemoteConnect_undoesTheLoginWhenTheConfigCannotBeSaved(t *testing.T) {
	// Given a config that cannot be written
	f := newRemoteFixture(t, domainconfig.GoogleDrive{})
	f.config.saveErr = assert.AnError
	f.account.EXPECT().Connect(background, credentials).Return(nil).Once()
	f.store.EXPECT().EnsureFolder(background, folderName).Return(folderID, nil).Once()
	f.account.EXPECT().Disconnect(background).Return(domainbackup.ErrNotRevoked).Once()

	// When connecting, then no credential is left behind
	err := f.service.Connect(background, credentials, folderName)
	assert.ErrorIs(t, err, assert.AnError)
	assert.ErrorIs(t, err, domainbackup.ErrNotRevoked)
}

func TestRemoteReconnect(t *testing.T) {
	// Given a connected account, and one that never was
	f := newRemoteFixture(t, connected)
	f.account.EXPECT().Reconnect(background).Return(nil).Once()
	never := newRemoteFixture(t, domainconfig.GoogleDrive{})

	// When reconnecting, then only the first logs in, and its settings stay
	require.NoError(t, f.service.Reconnect(background))
	assert.Equal(t, connected, f.config.cfg.GoogleDrive)
	assert.ErrorIs(t, never.service.Reconnect(background), domainbackup.ErrNotConnected)
}

func TestRemoteDisconnect_clearsTheConfig(t *testing.T) {
	for name, result := range map[string]error{"revoked": nil, "not revoked": domainbackup.ErrNotRevoked} {
		t.Run(name, func(t *testing.T) {
			// Given a connected account
			f := newRemoteFixture(t, connected)
			f.account.EXPECT().Disconnect(background).Return(result).Once()

			// When disconnecting
			err := f.service.Disconnect(background)

			// Then the section is empty, the key stays and the result is told
			assert.ErrorIs(t, err, result)
			assert.Equal(t, domainconfig.Config{OpenRouterKey: "key"}, f.config.cfg)
		})
	}
}

func TestRemoteDisconnect_staysConnectedWhileTheKeychainKeepsTheSecret(t *testing.T) {
	// Given a keychain that is locked
	f := newRemoteFixture(t, connected)
	f.account.EXPECT().Disconnect(background).Return(secret.ErrUnavailable).Once()

	// When disconnecting, then the user can try again
	assert.ErrorIs(t, f.service.Disconnect(background), secret.ErrUnavailable)
	assert.Equal(t, connected, f.config.cfg.GoogleDrive)
}

func TestRemoteDisconnect_reportsAConfigThatCannotBeSaved(t *testing.T) {
	// Given a config that cannot be written, when disconnecting, then it is told
	f := newRemoteFixture(t, connected)
	f.config.saveErr = assert.AnError
	f.account.EXPECT().Disconnect(background).Return(nil).Once()
	assert.ErrorIs(t, f.service.Disconnect(background), assert.AnError)
}

func TestRemoteDisconnect_aConfigFailureIsNotTakenForAMissingRevocation(t *testing.T) {
	// Given a revocation and a config that both fail
	f := newRemoteFixture(t, connected)
	f.config.saveErr = assert.AnError
	f.account.EXPECT().Disconnect(background).Return(domainbackup.ErrNotRevoked).Once()

	// When disconnecting
	err := f.service.Disconnect(background)

	// Then it is a failure, since the config still says connected, and its text
	// still tells about the revocation
	require.ErrorIs(t, err, assert.AnError)
	assert.NotErrorIs(t, err, domainbackup.ErrNotRevoked)
	assert.ErrorContains(t, err, domainbackup.ErrNotRevoked.Error())
}

func TestRemoteDisconnect_doesNothingWhenNotConnected(t *testing.T) {
	// Given a config without Drive, when disconnecting, then nothing is called
	f := newRemoteFixture(t, domainconfig.GoogleDrive{})
	require.NoError(t, f.service.Disconnect(background))
	assert.Zero(t, f.config.saves)
}

func TestRemoteSetEnabled(t *testing.T) {
	// Given a connected account
	f := newRemoteFixture(t, connected)

	// When turning the copy off
	require.NoError(t, f.service.SetEnabled(false))

	// Then only that changed
	want := connected
	want.Enabled = false
	assert.Equal(t, want, f.config.cfg.GoogleDrive)

	// and it needs a connection
	never := newRemoteFixture(t, domainconfig.GoogleDrive{})
	assert.ErrorIs(t, never.service.SetEnabled(true), domainbackup.ErrNotConnected)
	assert.Zero(t, never.config.saves)
}

func TestRemoteSetFolder(t *testing.T) {
	// Given a connected account with the copy off
	drive := connected
	drive.Enabled = false
	f := newRemoteFixture(t, drive)
	f.store.EXPECT().EnsureFolder(background, "Other").Return("folder-2", nil).Once()

	// When changing the folder
	require.NoError(t, f.service.SetFolder(background, " Other "))

	// Then the new one is used and the copy stays off
	assert.Equal(t, domainconfig.GoogleDrive{Connected: true, FolderName: "Other", FolderID: "folder-2"}, f.config.cfg.GoogleDrive)
}

func TestRemoteSetFolder_failuresKeepTheCurrentFolder(t *testing.T) {
	// Given a Drive that cannot be reached
	f := newRemoteFixture(t, connected)
	f.store.EXPECT().EnsureFolder(background, "Other").Return("", domainbackup.ErrRemoteUnavailable).Once()

	// When changing the folder, with a good and a bad name, and unconnected
	assert.ErrorIs(t, f.service.SetFolder(background, "Other"), domainbackup.ErrRemoteUnavailable)
	assert.ErrorIs(t, f.service.SetFolder(background, ""), domainbackup.ErrInvalidFolderName)
	never := newRemoteFixture(t, domainconfig.GoogleDrive{})
	assert.ErrorIs(t, never.service.SetFolder(background, "Other"), domainbackup.ErrNotConnected)

	// Then nothing changed
	assert.Equal(t, connected, f.config.cfg.GoogleDrive)
}

func TestRemoteFiles_useTheConfiguredFolder(t *testing.T) {
	// Given a connected account
	f := newRemoteFixture(t, connected)
	infos := []domainbackup.Info{{Name: restoreName}}
	f.store.EXPECT().List(background, folderID).Return(infos, nil).Once()
	f.store.EXPECT().Download(background, folderID, restoreName, io.Discard).Return(assert.AnError).Once()
	f.store.EXPECT().Trash(background, folderID, restoreName).Return(domainbackup.ErrNotFound).Once()

	// When listing, downloading and deleting
	got, err := f.service.List(background)
	downloadErr := f.service.Download(background, restoreName, io.Discard)
	deleteErr := f.service.Delete(background, restoreName)

	// Then each went to that folder and its result is returned
	require.NoError(t, err)
	assert.Equal(t, infos, got)
	assert.ErrorIs(t, downloadErr, assert.AnError)
	assert.ErrorIs(t, deleteErr, domainbackup.ErrNotFound)
}

func TestRemoteFiles_needAConnection(t *testing.T) {
	// Given no connection
	f := newRemoteFixture(t, domainconfig.GoogleDrive{})

	// When using the folder, then every use case says so
	_, listErr := f.service.List(background)
	assert.ErrorIs(t, listErr, domainbackup.ErrNotConnected)
	assert.ErrorIs(t, f.service.Upload(background, restoreName), domainbackup.ErrNotConnected)
	assert.ErrorIs(t, f.service.Download(background, restoreName, io.Discard), domainbackup.ErrNotConnected)
	assert.ErrorIs(t, f.service.Delete(background, restoreName), domainbackup.ErrNotConnected)
}

type closeRecorder struct {
	io.Reader
	closed bool
}

func (c *closeRecorder) Close() error { c.closed = true; return nil }

func TestRemoteUpload_sendsTheStoredFile(t *testing.T) {
	// Given a stored backup
	f := newRemoteFixture(t, connected)
	content := &closeRecorder{Reader: strings.NewReader("zip")}
	info := domainbackup.Info{Name: restoreName, SizeBytes: 3}
	f.archive.EXPECT().Read(restoreName).Return(&domainbackup.Stored{Info: info, Content: content}, nil).Once()
	f.store.EXPECT().Upload(background, folderID, info, content).Return(assert.AnError).Once()

	// When uploading it
	err := f.service.Upload(background, restoreName)

	// Then the result is returned and the file is closed
	assert.ErrorIs(t, err, assert.AnError)
	assert.True(t, content.closed)
}

func TestRemoteUpload_reportsAMissingLocalBackup(t *testing.T) {
	// Given a backup that is gone, when uploading it, then it is not found
	f := newRemoteFixture(t, connected)
	f.archive.EXPECT().Read(restoreName).Return(nil, domainbackup.ErrNotFound).Once()
	assert.ErrorIs(t, f.service.Upload(background, restoreName), domainbackup.ErrNotFound)
}

func TestRemoteUploadNew_onlyWhenTheCopyIsOn(t *testing.T) {
	// Given the copy off, no connection, and the copy on
	off := connected
	off.Enabled = false
	on := newRemoteFixture(t, connected)
	on.archive.EXPECT().Read(restoreName).Return(nil, domainbackup.ErrNotFound).Once()
	unreadable := newRemoteFixture(t, connected)
	unreadable.config.loadErr = assert.AnError

	// When a backup is made, then only the last one tries to upload it
	assert.NoError(t, newRemoteFixture(t, off).service.UploadNew(background, restoreName))
	assert.NoError(t, newRemoteFixture(t, domainconfig.GoogleDrive{Enabled: true}).service.UploadNew(background, restoreName))
	assert.ErrorIs(t, on.service.UploadNew(background, restoreName), domainbackup.ErrNotFound)
	assert.ErrorIs(t, unreadable.service.UploadNew(background, restoreName), assert.AnError)
}
