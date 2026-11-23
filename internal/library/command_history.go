package library

import (
	"errors"
	"maps"
	"net"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const CommandHistoryLimit = 200

type commandHistory struct {
	LegacyEnabled bool                `json:"enabled,omitempty"` // Read older documents without using their opt-in flag.
	Targets       map[string][]string `json:"targets,omitempty"`
}

func (p Profile) CommandTarget() string {
	return p.Username + "@" + net.JoinHostPort(p.Host, strconv.Itoa(p.Port))
}

func ValidateCommand(text string) error {
	if strings.TrimSpace(text) == "" {
		return errors.New("请输入命令")
	}
	if !utf8.ValidString(text) || strings.ContainsFunc(text, func(r rune) bool {
		return !unicode.IsPrint(r) || unicode.Is(unicode.Other_Default_Ignorable_Code_Point, r) || unicode.Is(unicode.Variation_Selector, r)
	}) {
		return errors.New("只可发送可见单行文本；多行或含控制字符的文本只能预览、复制")
	}
	return nil
}

func validateCommandHistories(doc Document) error {
	for id, history := range doc.CommandHistories {
		if !slices.ContainsFunc(doc.Profiles, func(p Profile) bool { return p.ID == id }) {
			return errors.New("历史引用了不存在的连接配置")
		}
		for target, commands := range history.Targets {
			if target == "" || len(commands) > CommandHistoryLimit {
				return errors.New("历史目标缺失或条数超过上限")
			}
			seen := make(map[string]bool, len(commands))
			for _, text := range commands {
				if ValidateCommand(text) != nil || seen[text] {
					return errors.New("历史包含无效或重复的命令")
				}
				seen[text] = true
			}
		}
	}
	return nil
}

// History readers never wait for a disk write on the UI thread.
func (s *Store) CommandHistory(p Profile) []string {
	if histories := s.histories.Load(); histories != nil {
		history := (*histories)[p.ID]
		return slices.Clone(history.Targets[p.CommandTarget()])
	}
	return nil
}

func (s *Store) ClearCommandHistory(p Profile) error {
	return s.updateCommandHistory(p, func(h commandHistory) commandHistory {
		h.Targets = maps.Clone(h.Targets)
		delete(h.Targets, p.CommandTarget())
		return h
	})
}

func (s *Store) DeleteCommand(p Profile, text string) error {
	return s.updateCommandHistory(p, func(h commandHistory) commandHistory {
		target := p.CommandTarget()
		commands := h.Targets[target]
		i := slices.Index(commands, text)
		if i < 0 {
			return h
		}
		h.Targets = maps.Clone(h.Targets)
		if len(commands) == 1 {
			delete(h.Targets, target)
		} else {
			h.Targets[target] = slices.Delete(slices.Clone(commands), i, i+1)
		}
		return h
	})
}

func (s *Store) RecordCommand(p Profile, text string) error {
	if err := ValidateCommand(text); err != nil {
		return err
	}
	return s.updateCommandHistory(p, func(h commandHistory) commandHistory {
		target := p.CommandTarget()
		commands := []string{text}
		for _, previous := range h.Targets[target] {
			if previous != text && len(commands) < CommandHistoryLimit {
				commands = append(commands, previous)
			}
		}
		h.Targets = maps.Clone(h.Targets)
		if h.Targets == nil {
			h.Targets = map[string][]string{}
		}
		h.Targets[target] = commands
		return h
	})
}

func (s *Store) updateCommandHistory(p Profile, update func(commandHistory) commandHistory) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !slices.ContainsFunc(s.doc.Profiles, func(current Profile) bool { return current.ID == p.ID }) {
		return errors.New("连接配置已不存在")
	}
	next := s.doc
	next.CommandHistories = maps.Clone(next.CommandHistories)
	if next.CommandHistories == nil {
		next.CommandHistories = map[string]commandHistory{}
	}
	updated := update(next.CommandHistories[p.ID])
	updated.LegacyEnabled = false
	if len(updated.Targets) != 0 {
		next.CommandHistories[p.ID] = updated
	} else {
		delete(next.CommandHistories, p.ID)
	}
	return s.save(next)
}
