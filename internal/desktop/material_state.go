package desktop

// reloadMaterials reads the library's reading documents, material groups and
// memberships into the app. It does not open or prepare any playback.
func (a *app) reloadMaterials() error {
	documents, err := a.store.Documents()
	if err != nil {
		return err
	}
	groups, err := a.store.Groups()
	if err != nil {
		return err
	}
	memberships, err := a.store.Memberships()
	if err != nil {
		return err
	}
	covers, err := a.store.MaterialCovers()
	if err != nil {
		return err
	}
	a.documents, a.groups, a.memberships, a.covers = documents, groups, memberships, covers
	return nil
}
