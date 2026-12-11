package installer

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// Change is one thing the installer did, with what is needed to undo exactly that.
type Change struct {
	Kind   string            `json:"kind"`
	Target string            `json:"target"`
	Detail map[string]string `json:"detail,omitempty"`
	Time   string            `json:"time"`
}

// Kinds of change.
const (
	KindUser    = "user_created"
	KindDir     = "dir_created"
	KindFile    = "file_written"
	KindACL     = "acl_added"
	KindService = "service_enabled"
	KindUFW     = "ufw_rule"
)

type ChangeLog struct {
	path    string
	Changes []Change `json:"changes"`
}

func loadChangeLog(path string) (*ChangeLog, error) {
	cl := &ChangeLog{path: path}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return cl, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, cl); err != nil {
		return nil, err
	}
	cl.path = path
	return cl, nil
}

// Add appends a change and saves immediately, so a crash never loses the record.
func (c *ChangeLog) Add(kind, target string, detail map[string]string) error {
	c.Changes = append(c.Changes, Change{Kind: kind, Target: target, Detail: detail, Time: time.Now().UTC().Format(time.RFC3339)})
	return c.save()
}

func (c *ChangeLog) save() error {
	if err := os.MkdirAll(filepath.Dir(c.path), 0o750); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp := c.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, c.path)
}

// remove drops the entries at the given indexes.
func (c *ChangeLog) remove(drop map[int]bool) error {
	var keep []Change
	for i, ch := range c.Changes {
		if !drop[i] {
			keep = append(keep, ch)
		}
	}
	c.Changes = keep
	return c.save()
}
