package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// OptionPair holds the exact preview, not permission to write arbitrary values.
type OptionPair struct {
	Key     string `json:"key"`
	From    string `json:"from"`
	Current string `json:"current"`
	Secret  bool   `json:"secret,omitempty"` // a key or password: the page covers both values
}

func uniqueOptions(c *SettingsContent) map[string]SettingValue {
	out := make(map[string]SettingValue)
	for _, v := range c.Values {
		if _, seen := out[v.Key]; seen {
			out[v.Key] = SettingValue{}
			continue
		}
		out[v.Key] = v
	}
	return out
}

// OptionPairs uses the same package and folder matching as whole-file copying.
// Only common, editable, different values in one existing Config file qualify.
func (a *App) OptionPairs(from, target, id, class string, selected []OptionPair) ([]OptionPair, error) {
	e, err := a.Env()
	if err != nil {
		return nil, err
	}
	if target == "" || e.Name != target || id == "" || class == "" {
		return nil, errors.New("game config or mod changed")
	}
	plan, err := a.CopyModSettingsFrom(from, []string{id}, true)
	if err != nil {
		return nil, err
	}
	ix, err := a.Index()
	if err != nil {
		return nil, err
	}
	m := ix.ByID[id]
	if m == nil {
		return nil, fmt.Errorf("no mod %s", id)
	}
	sm, err := a.ModSettingsOf(m)
	if err != nil {
		return nil, err
	}
	f, err := pickSettingsFile(sm, class)
	if err != nil {
		return nil, err
	}
	if !f.Exists || f.Kind == SettingsKindHugsLib {
		return nil, errors.New("requires one existing mod settings file")
	}
	if f.Twin != "" {
		st, err := os.Lstat(f.Twin)
		if !os.IsNotExist(err) && (err != nil || !st.Mode().IsRegular() || !sameFileBytes(f.Path, f.Twin)) {
			return nil, errors.New("conflicting mod settings files")
		}
	}
	var pairs []OptionPair
	for _, cp := range plan.Copies {
		if cp.Instance != id || !strings.EqualFold(cp.To, filepath.Base(f.Path)) {
			continue
		}
		for _, path := range []string{cp.src, f.Path} {
			st, err := os.Lstat(path)
			if err != nil {
				return nil, err
			}
			if !st.Mode().IsRegular() {
				return nil, errors.New("not a regular settings file")
			}
		}
		src, err := ReadSettingsFile(cp.src)
		if err != nil {
			return nil, err
		}
		dst, err := f.Read()
		if err != nil {
			return nil, err
		}
		if src.Class == dst.Class {
			pairs = optionDifferences(src, dst)
		}
		break
	}
	if len(selected) == 0 {
		return pairs, nil
	}
	valid := make(map[string]OptionPair)
	for _, p := range pairs {
		valid[p.Key] = p
	}
	var edits []SettingEdit
	for _, p := range selected {
		if v, ok := valid[p.Key]; !ok || v != p {
			return nil, errors.New("settings changed; compare again")
		}
		delete(valid, p.Key)
		edits = append(edits, SettingEdit{Name: p.Key, Value: p.From, Old: &p.Current})
	}
	_, err = a.EditModSettings(m, class, edits, false)
	return nil, err
}

func optionDifferences(src, dst *SettingsContent) []OptionPair {
	a, b := uniqueOptions(src), uniqueOptions(dst)
	out := []OptionPair{}
	for _, v := range dst.Values {
		s := a[v.Key]
		if !s.Simple() || s.Kind != v.Kind || b[v.Key].Kind == "" || s.Value == v.Value {
			continue
		}
		editor := ConfigEditor(v)
		if editor.Kind == "" {
			continue
		}
		if normalized, err := editor.Normalize(s.Value); err == nil && normalized == s.Value {
			out = append(out, OptionPair{v.Key, s.Value, v.Value, s.Secret() || v.Secret()})
		}
	}
	return out
}
