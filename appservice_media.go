package main

import (
	"persona/internal/app"
	"persona/internal/modules/media"
)

// MediaService exposes the personal watch/read library (books, movies, series,
// anime, documentaries and learning), progress, history and online metadata
// search to the UI.
type MediaService struct {
	rt *app.Runtime
}

func NewMediaService(rt *app.Runtime) *MediaService {
	return &MediaService{rt: rt}
}

func emitMediaChanged(action string, id int64) {
	emitChanged("media", action, id)
}

func (s *MediaService) ListEntries(filter media.MediaFilter) ([]media.MediaEntry, error) {
	return s.rt.Media.ListEntries(filter)
}

func (s *MediaService) GetEntry(id int64) (media.MediaEntryDetail, error) {
	return s.rt.Media.GetEntry(id)
}

func (s *MediaService) CreateEntry(in media.MediaEntryInput) (media.MediaEntry, error) {
	e, err := s.rt.Media.CreateEntry(in)
	if err != nil {
		return media.MediaEntry{}, err
	}
	emitMediaChanged("created", e.ID)
	return e, nil
}

func (s *MediaService) UpdateEntry(in media.MediaEntryInput) (media.MediaEntry, error) {
	e, err := s.rt.Media.UpdateEntry(in)
	if err != nil {
		return media.MediaEntry{}, err
	}
	emitMediaChanged("updated", e.ID)
	return e, nil
}

func (s *MediaService) DeleteEntry(id int64) error {
	if err := s.rt.Media.DeleteEntry(id); err != nil {
		return err
	}
	emitMediaChanged("deleted", id)
	return nil
}

func (s *MediaService) SetEntryStatus(id int64, status, dropReason string) (media.MediaEntry, error) {
	e, err := s.rt.Media.SetStatus(id, status, dropReason)
	if err != nil {
		return media.MediaEntry{}, err
	}
	emitMediaChanged("status", e.ID)
	return e, nil
}

func (s *MediaService) SetEntryFavorite(id int64, favorite bool) (media.MediaEntry, error) {
	e, err := s.rt.Media.SetFavorite(id, favorite)
	if err != nil {
		return media.MediaEntry{}, err
	}
	emitMediaChanged("favorite", e.ID)
	return e, nil
}

func (s *MediaService) SetEntryRating(id int64, rating int) (media.MediaEntry, error) {
	e, err := s.rt.Media.SetRating(id, rating)
	if err != nil {
		return media.MediaEntry{}, err
	}
	emitMediaChanged("rating", e.ID)
	return e, nil
}

func (s *MediaService) RefreshEntryMetadata(id int64) (media.MediaEntry, error) {
	e, err := s.rt.Media.RefreshEntryMetadata(id)
	if err != nil {
		return media.MediaEntry{}, err
	}
	emitMediaChanged("metadata", e.ID)
	return e, nil
}

func (s *MediaService) SearchOnline(query, mediaType string) ([]media.SearchResult, error) {
	return s.rt.Media.SearchOnline(query, mediaType)
}

func (s *MediaService) Summary() (media.MediaSummary, error) {
	return s.rt.Media.Summary()
}
