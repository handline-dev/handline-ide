package nodes

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/handline/handline/go/internal/homefiles"
)

// sendNamed sends node the attachments the texts in v name, before the agent is told them.
func (r *Registry) sendNamed(node string, v any) (any, error) {
	var refs []string
	var walk func(any)
	walk = func(v any) {
		switch x := v.(type) {
		case string:
			refs = append(refs, r.attachmentRefs(x)...)
		case []any:
			for _, e := range x {
				walk(e)
			}
		case map[string]any:
			for _, e := range x {
				walk(e)
			}
		}
	}
	walk(v)
	if len(refs) == 0 {
		return v, nil
	}
	files, missing, err := r.collectNamed(refs)
	if err != nil {
		return r.markUnavailable(v, refs), err
	}
	if len(files) > 0 {
		if err := r.sendFiles(node, files, nil); err != nil {
			return r.markUnavailable(v, refs), err
		}
	}
	return r.markUnavailable(v, missing), nil
}

// collectNamed requires every named attachment to be a transferable file.
func (r *Registry) collectNamed(refs []string) ([]homefiles.File, []string, error) {
	var files []homefiles.File
	var missing []string
	for _, ref := range refs {
		rel, err := homefiles.Rel(r.Home, ref)
		if err != nil {
			return nil, nil, err
		}
		path := r.Home
		unavailable := false
		for _, part := range strings.Split(rel, string(filepath.Separator)) {
			path = filepath.Join(path, part)
			info, err := os.Lstat(path)
			if os.IsNotExist(err) || errors.Is(err, syscall.ENOTDIR) || (err == nil && info.Mode()&fs.ModeSymlink != 0) {
				unavailable = true
				break
			}
			if err != nil {
				return nil, nil, err
			}
		}
		if unavailable {
			missing = append(missing, ref)
			continue
		}
		found, err := homefiles.Collect(r.Home, ref)
		if err != nil {
			return nil, nil, err
		}
		if len(found) == 0 {
			missing = append(missing, ref)
			continue
		}
		files = append(files, found...)
	}
	return files, missing, nil
}

func (r *Registry) markUnavailable(value any, missing []string) any {
	lookup := make(map[string]bool, len(missing))
	for _, ref := range missing {
		lookup[ref] = true
	}
	var mark func(any) any
	mark = func(value any) any {
		switch v := value.(type) {
		case string:
			if len(r.attachmentRefs(v)) == 0 {
				return v
			}
			return r.refRE.ReplaceAllStringFunc(v, func(match string) string {
				ref := strings.TrimRight(match, ".,;:!?")
				if lookup[filepath.Clean(ref)] {
					return "[attachment unavailable: " + ref + "]" + match[len(ref):]
				}
				return match
			})
		case []string:
			out := make([]string, len(v))
			for i, item := range v {
				out[i] = mark(item).(string)
			}
			return out
		case []any:
			out := make([]any, len(v))
			for i, item := range v {
				out[i] = mark(item)
			}
			return out
		case map[string]any:
			out := make(map[string]any, len(v))
			for key, item := range v {
				out[key] = mark(item)
			}
			return out
		}
		return value
	}
	return mark(value)
}
