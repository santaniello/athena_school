package desktop

// FolderResult is the desktop-facing DTO for a Folder.
type FolderResult struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	ArchLabEnabled bool   `json:"archLabEnabled"`
}

// CreateFolder creates a new folder named name.
func (a *App) CreateFolder(name string) (FolderResult, error) {
	ctx, done := a.beginOperation()
	defer done()
	f, err := a.folder.CreateFolder(ctx, name)
	if err != nil {
		return FolderResult{}, err
	}
	return FolderResult{ID: f.ID, Name: f.Name}, nil
}

// RenameFolder renames the folder with the given id.
func (a *App) RenameFolder(id, name string) error {
	ctx, done := a.beginOperation()
	defer done()
	return a.folder.RenameFolder(ctx, id, name)
}

// DeleteFolder deletes the folder with the given id and every session
// inside it — nothing in the folder survives.
func (a *App) DeleteFolder(id string) error {
	ctx, done := a.beginOperation()
	defer done()
	return a.folder.DeleteFolder(ctx, id)
}

// SetFolderArchLabEnabled switches the Architecture Lab on or off for the
// folder with the given id. It only gates generating new challenges from the
// folder's sessions.
func (a *App) SetFolderArchLabEnabled(id string, enabled bool) error {
	ctx, done := a.beginOperation()
	defer done()
	return a.folder.SetArchLabEnabled(ctx, id, enabled)
}

// ListFolders returns every folder.
func (a *App) ListFolders() ([]FolderResult, error) {
	folders, err := a.folder.ListFolders(a.ctx)
	if err != nil {
		return nil, err
	}
	results := make([]FolderResult, len(folders))
	for i, f := range folders {
		results[i] = FolderResult{ID: f.ID, Name: f.Name, ArchLabEnabled: f.ArchLabEnabled}
	}
	return results, nil
}
