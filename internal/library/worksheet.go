package library

// worksheetKey and worksheetProgressKey are where an episode's worksheet and
// the learner's answers to it are kept: in the settings table, like the
// difficulty verdict, so that the schema stays as older versions know it.
func worksheetKey(episodeID string) string         { return "worksheet:" + episodeID }
func worksheetProgressKey(episodeID string) string { return "worksheet-progress:" + episodeID }

// Worksheet is the stored worksheet of an episode as the text it was saved
// as, or "" when there is none.
func (s *Store) Worksheet(episodeID string) (string, error) { return s.Get(worksheetKey(episodeID)) }

// SaveWorksheet keeps the worksheet of an episode.
func (s *Store) SaveWorksheet(episodeID, encoded string) error {
	return s.Set(worksheetKey(episodeID), encoded)
}

// WorksheetProgress is the stored answers to an episode's worksheet, or "".
func (s *Store) WorksheetProgress(episodeID string) (string, error) {
	return s.Get(worksheetProgressKey(episodeID))
}

// SaveWorksheetProgress keeps the answers to an episode's worksheet.
func (s *Store) SaveWorksheetProgress(episodeID, encoded string) error {
	return s.Set(worksheetProgressKey(episodeID), encoded)
}
