package money

import (
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
)

func normalizeCategoryInput(in CategoryInput) (CategoryInput, error) {
	var err error
	if in.Name, err = normName(in.Name, "category name", maxName); err != nil {
		return in, err
	}
	in.Kind = strings.ToLower(strings.TrimSpace(in.Kind))
	if in.Kind == "" {
		in.Kind = "expense"
	}
	switch in.Kind {
	case "expense", "income", "both":
	default:
		return in, errors.New("category kind must be income, expense or both")
	}
	in.ParentID = positiveID(in.ParentID)
	in.Color = cleanColor(in.Color, "#64748b")
	if in.Icon, err = normText(in.Icon, 40, "category icon"); err != nil {
		return in, err
	}
	return in, nil
}

type categoryIndex struct {
	byID     map[int64]Category
	children map[int64][]int64
	ordered  []Category
}

func (s *Service) loadCategoryIndex(includeArchived bool) (*categoryIndex, error) {
	rows, err := s.db.DB().Query(`SELECT id, name, kind, COALESCE(parent_id, 0), color, icon, sort_order, archived, created_at, updated_at FROM finance_categories ORDER BY sort_order, name COLLATE NOCASE, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	idx := &categoryIndex{byID: map[int64]Category{}, children: map[int64][]int64{}}
	for rows.Next() {
		var c Category
		var archived int
		if err := rows.Scan(&c.ID, &c.Name, &c.Kind, &c.ParentID, &c.Color, &c.Icon, &c.SortOrder, &archived, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		c.Archived = archived != 0
		idx.byID[c.ID] = c
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Drop parents that no longer exist (foreign keys normally prevent this) and collect child lists.
	for id, c := range idx.byID {
		if c.ParentID > 0 {
			if _, ok := idx.byID[c.ParentID]; !ok {
				c.ParentID = 0
				idx.byID[id] = c
			}
		}
	}
	for id, c := range idx.byID {
		idx.children[c.ParentID] = append(idx.children[c.ParentID], id)
	}
	for parent := range idx.children {
		ids := idx.children[parent]
		sort.SliceStable(ids, func(i, j int) bool {
			a, b := idx.byID[ids[i]], idx.byID[ids[j]]
			if a.SortOrder != b.SortOrder {
				return a.SortOrder < b.SortOrder
			}
			if !strings.EqualFold(a.Name, b.Name) {
				return strings.ToLower(a.Name) < strings.ToLower(b.Name)
			}
			return a.ID < b.ID
		})
		idx.children[parent] = ids
	}
	// Compute path and depth with cycle protection.
	var compute func(id int64, stack map[int64]bool) (string, int)
	compute = func(id int64, stack map[int64]bool) (string, int) {
		c, ok := idx.byID[id]
		if !ok {
			return "", 0
		}
		if stack[id] {
			return c.Name, 0
		}
		if c.ParentID == 0 {
			return c.Name, 0
		}
		stack[id] = true
		parentPath, parentDepth := compute(c.ParentID, stack)
		delete(stack, id)
		if parentPath == "" {
			return c.Name, 0
		}
		return parentPath + " / " + c.Name, parentDepth + 1
	}
	// Depth-first output in display order.
	var walk func(parent int64, depth int)
	walk = func(parent int64, depth int) {
		for _, id := range idx.children[parent] {
			c := idx.byID[id]
			path, realDepth := compute(id, map[int64]bool{})
			c.Path = path
			c.Depth = realDepth
			c.ChildCount = len(idx.children[id])
			idx.byID[id] = c
			if includeArchived || !c.Archived {
				idx.ordered = append(idx.ordered, c)
			}
			if depth < 32 {
				walk(id, depth+1)
			}
		}
	}
	walk(0, 0)
	// Any orphaned cycle rows not reachable from roots are still returned.
	if len(idx.ordered) < len(idx.byID) {
		seen := map[int64]bool{}
		for _, c := range idx.ordered {
			seen[c.ID] = true
		}
		for id, c := range idx.byID {
			if seen[id] {
				continue
			}
			path, depth := compute(id, map[int64]bool{})
			c.Path, c.Depth = path, depth
			c.ChildCount = len(idx.children[id])
			if includeArchived || !c.Archived {
				idx.ordered = append(idx.ordered, c)
			}
		}
	}
	return idx, nil
}

func (idx *categoryIndex) descendants(root int64, includeSelf bool) []int64 {
	out := []int64{}
	seen := map[int64]bool{}
	var walk func(int64, bool)
	walk = func(id int64, self bool) {
		if seen[id] {
			return
		}
		seen[id] = true
		if self {
			out = append(out, id)
		}
		for _, child := range idx.children[id] {
			walk(child, true)
		}
	}
	walk(root, includeSelf)
	return out
}

func (idx *categoryIndex) displayOrder() []Category {
	return append([]Category(nil), idx.ordered...)
}

func (s *Service) getCategoryRow(id int64) (Category, error) {
	if id <= 0 {
		return Category{}, errors.New("category not found")
	}
	idx, err := s.loadCategoryIndex(true)
	if err != nil {
		return Category{}, err
	}
	c, ok := idx.byID[id]
	if !ok {
		return Category{}, errors.New("category not found")
	}
	return c, nil
}

// ListCategories returns categories (and subcategories) in tree display order.
func (s *Service) ListCategories(includeArchived bool) ([]Category, error) {
	idx, err := s.loadCategoryIndex(includeArchived)
	if err != nil {
		return nil, err
	}
	return idx.displayOrder(), nil
}

// GetCategory returns one category.
func (s *Service) GetCategory(id int64) (Category, error) {
	return s.getCategoryRow(id)
}

func kindCompatible(parentKind, childKind string) bool {
	if parentKind == "both" {
		return true
	}
	return parentKind == childKind
}

// validateCategoryStructure checks parent existence, cycles, depth, kind
// compatibility and, for updates, that existing children remain valid.
func validateCategoryStructure(idx *categoryIndex, id, parentID int64, kind string) error {
	if parentID > 0 {
		parent, ok := idx.byID[parentID]
		if !ok {
			return errors.New("parent category not found")
		}
		if id > 0 && parentID == id {
			return errors.New("a category cannot be its own parent")
		}
		if !kindCompatible(parent.Kind, kind) {
			return fmt.Errorf("a %s subcategory cannot sit under a %s category", kind, parent.Kind)
		}
		// Walk ancestors to reject cycles and excessive depth.
		depth := 1
		cursor := parent
		seen := map[int64]bool{}
		for {
			if cursor.ParentID == 0 {
				break
			}
			if id > 0 && cursor.ParentID == id {
				return errors.New("a category cannot be moved under its own subcategory")
			}
			if seen[cursor.ID] {
				return errors.New("category hierarchy contains a cycle")
			}
			seen[cursor.ID] = true
			next, ok := idx.byID[cursor.ParentID]
			if !ok {
				break
			}
			cursor = next
			depth++
			if depth > 8 {
				return errors.New("categories can be nested at most 8 levels deep")
			}
		}
	}
	if id > 0 {
		if kind != "both" {
			var check func(int64) error
			check = func(current int64) error {
				for _, childID := range idx.children[current] {
					child := idx.byID[childID]
					if !kindCompatible(kind, child.Kind) {
						return fmt.Errorf("subcategory %q has kind %s, which is incompatible with %s", child.Name, child.Kind, kind)
					}
					if err := check(childID); err != nil {
						return err
					}
				}
				return nil
			}
			if err := check(id); err != nil {
				return err
			}
		}
		// Also make sure current descendants fit inside the depth limit after a move.
		if parentID > 0 {
			idxCopy, _ := cloneCategoryIndex(idx)
			idxCopy.byID[id] = Category{ID: id, ParentID: parentID, Kind: kind}
			// depth is bounded by ancestor walk above; guard child depth with a simple walk.
			var deepest func(int64, int) int
			deepest = func(current int64, d int) int {
				max := d
				for _, child := range idx.children[current] {
					if v := deepest(child, d+1); v > max {
						max = v
					}
				}
				return max
			}
			// Recompute ancestor depth without relying on stale paths.
			anc := 0
			cur := parentID
			for cur > 0 {
				anc++
				p, ok := idx.byID[cur]
				if !ok || p.ParentID == 0 || anc > 8 {
					break
				}
				cur = p.ParentID
			}
			if anc+deepest(id, 0) > 8 {
				return errors.New("categories can be nested at most 8 levels deep")
			}
		}
	}
	return nil
}

func cloneCategoryIndex(idx *categoryIndex) (*categoryIndex, error) {
	out := &categoryIndex{byID: map[int64]Category{}, children: map[int64][]int64{}}
	for k, v := range idx.byID {
		out.byID[k] = v
	}
	for k, v := range idx.children {
		out.children[k] = append([]int64(nil), v...)
	}
	out.ordered = append([]Category(nil), idx.ordered...)
	return out, nil
}

// CreateCategory adds a category or subcategory.
func (s *Service) CreateCategory(in CategoryInput) (Category, error) {
	in.ID = 0
	in, err := normalizeCategoryInput(in)
	if err != nil {
		return Category{}, err
	}
	idx, err := s.loadCategoryIndex(true)
	if err != nil {
		return Category{}, err
	}
	if err := validateCategoryStructure(idx, 0, in.ParentID, in.Kind); err != nil {
		return Category{}, err
	}
	now := nowRFC()
	var parent any
	if in.ParentID > 0 {
		parent = in.ParentID
	}
	res, err := s.db.DB().Exec(`INSERT INTO finance_categories(name, kind, parent_id, color, icon, sort_order, archived, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		in.Name, in.Kind, parent, in.Color, in.Icon, in.SortOrder, boolInt(in.Archived), now, now)
	if err != nil {
		return Category{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Category{}, err
	}
	return s.GetCategory(id)
}

// UpdateCategory edits a category and validates hierarchy integrity.
func (s *Service) UpdateCategory(in CategoryInput) (Category, error) {
	if in.ID <= 0 {
		return Category{}, errors.New("category id is required")
	}
	idx, err := s.loadCategoryIndex(true)
	if err != nil {
		return Category{}, err
	}
	if _, ok := idx.byID[in.ID]; !ok {
		return Category{}, errors.New("category not found")
	}
	in, err = normalizeCategoryInput(in)
	if err != nil {
		return Category{}, err
	}
	if err := validateCategoryStructure(idx, in.ID, in.ParentID, in.Kind); err != nil {
		return Category{}, err
	}
	var parent any
	if in.ParentID > 0 {
		parent = in.ParentID
	}
	if _, err := s.db.DB().Exec(`UPDATE finance_categories SET name = ?, kind = ?, parent_id = ?, color = ?, icon = ?, sort_order = ?, archived = ?, updated_at = ? WHERE id = ?`,
		in.Name, in.Kind, parent, in.Color, in.Icon, in.SortOrder, boolInt(in.Archived), nowRFC(), in.ID); err != nil {
		return Category{}, err
	}
	return s.GetCategory(in.ID)
}

// DeleteCategory removes a category and all of its subcategories. Transactions
// and budgets that referenced them become uncategorized (categories are
// hierarchies, transaction amounts are never deleted).
func (s *Service) DeleteCategory(id int64) error {
	if _, err := s.getCategoryRow(id); err != nil {
		return err
	}
	_, err := s.db.DB().Exec(`DELETE FROM finance_categories WHERE id = ?`, id)
	return err
}

// categoryPathFor returns the display path for a category id using a fresh index.
func (s *Service) categoryPathFor(id int64) string {
	if id <= 0 {
		return ""
	}
	idx, err := s.loadCategoryIndex(true)
	if err != nil {
		return ""
	}
	return idx.byID[id].Path
}

var _ = sql.ErrNoRows
