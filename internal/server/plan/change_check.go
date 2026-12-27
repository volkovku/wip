package plan

import (
	"slices"
	"strings"

	"github.com/volkovku/wip/internal/rpc"
)

// ChangeCheck retains the source of untouched list items, including nested
// lists and continuation lines. A repeated name denotes one obligation.
func ChangeCheck(sections *[]Section, method, name string, replacement *string) error {
	name = CheckName(name)
	index := slices.IndexFunc(*sections, func(s Section) bool { return s.Title == "Checks" })
	if index < 0 {
		if method != "check.add" {
			return rpc.ErrCheckNotFound
		}
		*sections = append(*sections, Section{Title: "Checks", Body: "- " + name})
		return verifyCheckList((*sections)[len(*sections)-1].Body, []string{name})
	}
	entries, ok := checkEntries((*sections)[index].Body)
	if !ok {
		return rpc.ErrInvalidPlan
	}
	target := slices.IndexFunc(entries, func(item checkEntry) bool { return item.name == name })
	if method == "check.add" {
		if target >= 0 {
			return rpc.ErrDuplicateCheck
		}
		entries = append(entries, checkEntry{source: entries[0].prefix + " " + name, name: name})
	} else {
		if target < 0 {
			return rpc.ErrCheckNotFound
		}
		prefix := entries[target].prefix
		entries = slices.DeleteFunc(entries, func(item checkEntry) bool { return item.name == name })
		if replacement != nil {
			newName := CheckName(*replacement)
			if slices.ContainsFunc(entries, func(item checkEntry) bool { return item.name == newName }) {
				return rpc.ErrDuplicateCheck
			}
			entries = slices.Insert(entries, target, checkEntry{source: prefix + " " + newName, name: newName})
		}
	}
	if len(entries) == 0 {
		*sections = slices.Delete(*sections, index, index+1)
		if len(*sections) == 0 {
			*sections = nil
		}
		return nil
	}
	sources, names := make([]string, len(entries)), make([]string, len(entries))
	for i, item := range entries {
		sources[i], names[i] = item.source, item.name
	}
	body := strings.Join(sources, "\n")
	if err := verifyCheckList(body, names); err != nil {
		return err
	}
	(*sections)[index].Body = body
	return nil
}

// Markdown punctuation can change item boundaries. Reject any edit that
// changes the effective names or their order when the list is parsed again.
func verifyCheckList(body string, expected []string) error {
	names, ok := checkNames(body)
	if !ok || !slices.Equal(names, expected) {
		return rpc.ErrInvalidPlan
	}
	return nil
}
