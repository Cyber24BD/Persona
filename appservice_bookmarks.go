package main

import (
	"persona/internal/app"
	"persona/internal/modules/bookmarks"
)

// BookmarksService exposes link bookmarks, collections, highlights, metadata
// fetching, link checks, import/export and dashboard facets to the UI.
type BookmarksService struct {
	rt *app.Runtime
}

func NewBookmarksService(rt *app.Runtime) *BookmarksService {
	return &BookmarksService{rt: rt}
}

func emitBookmarkChanged(action string, id int64) {
	emitChanged("bookmarks", action, id)
}

// --- Collections ---

func (s *BookmarksService) ListCollections() ([]bookmarks.Collection, error) {
	return s.rt.Bookmarks.ListCollections()
}

func (s *BookmarksService) GetCollection(id int64) (bookmarks.Collection, error) {
	return s.rt.Bookmarks.GetCollection(id)
}

func (s *BookmarksService) CreateCollection(in bookmarks.CollectionInput) (bookmarks.Collection, error) {
	c, err := s.rt.Bookmarks.CreateCollection(in)
	if err != nil {
		return bookmarks.Collection{}, err
	}
	emitBookmarkChanged("collection_created", c.ID)
	return c, nil
}

func (s *BookmarksService) UpdateCollection(in bookmarks.CollectionInput) (bookmarks.Collection, error) {
	c, err := s.rt.Bookmarks.UpdateCollection(in)
	if err != nil {
		return bookmarks.Collection{}, err
	}
	emitBookmarkChanged("collection_updated", c.ID)
	return c, nil
}

func (s *BookmarksService) DeleteCollection(id int64) error {
	if err := s.rt.Bookmarks.DeleteCollection(id); err != nil {
		return err
	}
	emitBookmarkChanged("collection_deleted", id)
	return nil
}

// --- Bookmarks ---

func (s *BookmarksService) ListBookmarks(filter bookmarks.BookmarkFilter) ([]bookmarks.Bookmark, error) {
	return s.rt.Bookmarks.ListBookmarks(filter)
}

func (s *BookmarksService) GetBookmark(id int64) (bookmarks.BookmarkDetail, error) {
	return s.rt.Bookmarks.GetBookmark(id)
}

func (s *BookmarksService) CreateBookmark(in bookmarks.BookmarkInput) (bookmarks.Bookmark, error) {
	b, err := s.rt.Bookmarks.CreateBookmark(in)
	if err != nil {
		return bookmarks.Bookmark{}, err
	}
	emitBookmarkChanged("created", b.ID)
	return b, nil
}

func (s *BookmarksService) UpdateBookmark(in bookmarks.BookmarkInput) (bookmarks.Bookmark, error) {
	b, err := s.rt.Bookmarks.UpdateBookmark(in)
	if err != nil {
		return bookmarks.Bookmark{}, err
	}
	emitBookmarkChanged("updated", b.ID)
	return b, nil
}

func (s *BookmarksService) DeleteBookmark(id int64) error {
	if err := s.rt.Bookmarks.DeleteBookmark(id); err != nil {
		return err
	}
	emitBookmarkChanged("deleted", id)
	return nil
}

func (s *BookmarksService) BulkUpdateBookmarks(in bookmarks.BulkInput) (bookmarks.BulkResult, error) {
	res, err := s.rt.Bookmarks.BulkUpdateBookmarks(in)
	if err != nil {
		return bookmarks.BulkResult{}, err
	}
	emitBookmarkChanged("bulk_"+in.Action, 0)
	return res, nil
}

func (s *BookmarksService) SetBookmarkFavorite(id int64, favorite bool) (bookmarks.Bookmark, error) {
	b, err := s.rt.Bookmarks.SetFavorite(id, favorite)
	if err != nil {
		return bookmarks.Bookmark{}, err
	}
	emitBookmarkChanged("favorite", b.ID)
	return b, nil
}

func (s *BookmarksService) SetBookmarkStatus(id int64, status string) (bookmarks.Bookmark, error) {
	b, err := s.rt.Bookmarks.SetStatus(id, status)
	if err != nil {
		return bookmarks.Bookmark{}, err
	}
	emitBookmarkChanged("status", b.ID)
	return b, nil
}

func (s *BookmarksService) RecordBookmarkOpen(id int64) (bookmarks.Bookmark, error) {
	b, err := s.rt.Bookmarks.RecordOpen(id)
	if err != nil {
		return bookmarks.Bookmark{}, err
	}
	emitBookmarkChanged("opened", b.ID)
	return b, nil
}

// --- Metadata & link health ---

func (s *BookmarksService) PreviewBookmarkMetadata(url string) (bookmarks.MetadataPreview, error) {
	return s.rt.Bookmarks.PreviewMetadata(url)
}

func (s *BookmarksService) RefreshBookmarkMetadata(id int64) (bookmarks.Bookmark, error) {
	b, err := s.rt.Bookmarks.RefreshMetadata(id)
	if err != nil {
		return bookmarks.Bookmark{}, err
	}
	emitBookmarkChanged("metadata", b.ID)
	return b, nil
}

func (s *BookmarksService) CheckBookmarkLink(id int64) (bookmarks.Bookmark, error) {
	b, err := s.rt.Bookmarks.CheckBookmarkLink(id)
	if err != nil {
		return bookmarks.Bookmark{}, err
	}
	emitBookmarkChanged("link_check", b.ID)
	return b, nil
}

func (s *BookmarksService) CheckBookmarks(ids []int64, limit int) (bookmarks.LinkCheckResult, error) {
	res, err := s.rt.Bookmarks.CheckBookmarks(ids, limit)
	if err != nil {
		return bookmarks.LinkCheckResult{}, err
	}
	emitBookmarkChanged("link_checks", 0)
	return res, nil
}

// --- Highlights ---

func (s *BookmarksService) ListHighlights(bookmarkID int64) ([]bookmarks.Highlight, error) {
	return s.rt.Bookmarks.ListHighlights(bookmarkID)
}

func (s *BookmarksService) AddHighlight(in bookmarks.HighlightInput) (bookmarks.Highlight, error) {
	h, err := s.rt.Bookmarks.AddHighlight(in)
	if err != nil {
		return bookmarks.Highlight{}, err
	}
	emitBookmarkChanged("highlight_added", h.BookmarkID)
	return h, nil
}

func (s *BookmarksService) UpdateHighlight(in bookmarks.HighlightInput) (bookmarks.Highlight, error) {
	h, err := s.rt.Bookmarks.UpdateHighlight(in)
	if err != nil {
		return bookmarks.Highlight{}, err
	}
	emitBookmarkChanged("highlight_updated", h.BookmarkID)
	return h, nil
}

func (s *BookmarksService) DeleteHighlight(id int64) error {
	bookmarkID := int64(0)
	if h, err := s.rt.Bookmarks.GetHighlight(id); err == nil {
		bookmarkID = h.BookmarkID
	}
	if err := s.rt.Bookmarks.DeleteHighlight(id); err != nil {
		return err
	}
	emitBookmarkChanged("highlight_deleted", bookmarkID)
	return nil
}

// --- Import / export / facets ---

func (s *BookmarksService) ImportBookmarks(format, content string, collectionID int64) (bookmarks.ImportResult, error) {
	res, err := s.rt.Bookmarks.ImportBookmarks(format, content, collectionID)
	if err != nil {
		return bookmarks.ImportResult{}, err
	}
	emitBookmarkChanged("imported", collectionID)
	return res, nil
}

func (s *BookmarksService) ExportBookmarks(format string) (bookmarks.ExportResult, error) {
	return s.rt.Bookmarks.ExportBookmarks(format)
}

func (s *BookmarksService) Summary() (bookmarks.Summary, error) {
	return s.rt.Bookmarks.Summary()
}
