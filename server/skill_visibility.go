package server

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/norma/skill"
)

func skillDirectoryNames(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	return names, nil
}

func (s *Server) agentSkillNames(pg *db.DB, agentID int64) ([]string, error) {
	names, err := skillDirectoryNames(s.skillDir)
	if err != nil {
		return nil, err
	}
	return pg.VisibleSkillNames(agentID, names)
}

func visibleSkillRegistry(pg *db.DB, agentID int64, dir string) (*skill.Registry, error) {
	all, err := loadSkillsConfined(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil || all == nil {
		return nil, err
	}
	available := []string{}
	for _, entry := range all.List() {
		if entry.Dir != "" {
			available = append(available, filepath.Base(entry.Dir))
		}
	}
	names, err := pg.VisibleSkillNames(agentID, available)
	if err != nil {
		return nil, err
	}
	allowed := make(map[string]bool, len(names))
	for _, name := range names {
		allowed[name] = true
	}
	registry := skill.NewRegistry()
	for _, entry := range all.List() {
		if entry.Dir != "" && allowed[filepath.Base(entry.Dir)] {
			registry.Add(entry)
		}
	}
	if len(registry.List()) == 0 {
		return nil, nil
	}
	return registry, nil
}
