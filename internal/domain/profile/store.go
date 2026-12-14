package profile

// Store persists the local UserProfile.
type Store interface {
	Save(profile UserProfile) error
	Load() (UserProfile, error)
	// Delete removes the stored profile. Deleting a profile that does not
	// exist is not an error.
	Delete() error
}
