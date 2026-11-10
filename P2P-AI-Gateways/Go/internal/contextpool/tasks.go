package contextpool

// tasks.go -- the project task board store (slice T8): a small list of tasks per project,
// kept in tasks.json inside the project's pool folder, so it is removed with the project and on
// key purge exactly like the rest of the pool (RemoveProject).
//
// Inputs: tasks written by models (after an approval) or by editors through the task tools.
// Everything read back is project-supplied text: treat it as untrusted (OWASP LLM01).
// SECURITY controls: bounded counts and lengths (CWE-770), fixed status words (CWE-20),
// atomic 0600 writes (writeAtomic), size-capped reads (readCapped).
// Dependencies: standard library only.

import (
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// MaxTasks bounds the tasks of one project.
	MaxTasks = 200
	// MaxTaskTitle and MaxTaskNote bound the text of one task, in bytes.
	MaxTaskTitle = 120
	MaxTaskNote  = 500
	maxTaskBytes = 256 << 10
)

// Task statuses.
var TaskStatuses = []string{"todo", "doing", "blocked", "done"}

// ValidTaskStatus reports whether s is a known status.
func ValidTaskStatus(s string) bool {
	for _, v := range TaskStatuses {
		if s == v {
			return true
		}
	}
	return false
}

// Task is one entry of the board.
type Task struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Status    string `json:"status"`
	Note      string `json:"note,omitempty"`
	UpdatedAt int64  `json:"updated_at"`
}

// TaskFile is the stored board.
type TaskFile struct {
	Version int    `json:"version"`
	Next    int    `json:"next"`
	Tasks   []Task `json:"tasks"`
}

// ValidTaskText reports whether s is valid UTF-8 within max bytes.
func ValidTaskText(s string, max int) bool { return len(s) <= max && utf8.ValidString(s) }

// LoadTasks reads the board; a project with none yields an empty one.
func (s *Store) LoadTasks(pid string) (*TaskFile, error) {
	d, err := s.dir(pid)
	if err != nil {
		return nil, err
	}
	b, err := readCapped(d+"/tasks.json", maxTaskBytes)
	if err == ErrNotFound {
		return &TaskFile{Version: formatVersion, Next: 1}, nil
	}
	if err != nil {
		return nil, err
	}
	var tf TaskFile
	if json.Unmarshal(b, &tf) != nil || len(tf.Tasks) > MaxTasks || tf.Next < 1 {
		return nil, ErrCorrupt
	}
	for _, t := range tf.Tasks {
		if !ValidTaskStatus(t.Status) || !ValidTaskText(t.Title, MaxTaskTitle) || !ValidTaskText(t.Note, MaxTaskNote) {
			return nil, ErrCorrupt
		}
	}
	return &tf, nil
}

// SaveTasks writes the board.
func (s *Store) SaveTasks(pid string, tf *TaskFile) error {
	d, err := s.dir(pid)
	if err != nil {
		return err
	}
	tf.Version = formatVersion
	b, err := json.Marshal(tf)
	if err != nil {
		return err
	}
	return writeAtomic(d, "tasks.json", b)
}

// Find returns the index of the task with id, or -1.
func (tf *TaskFile) Find(id string) int {
	for i, t := range tf.Tasks {
		if t.ID == id {
			return i
		}
	}
	return -1
}

// Add appends a task and returns it; ok is false when the board is full.
func (tf *TaskFile) Add(title, note, status string) (Task, bool) {
	if len(tf.Tasks) >= MaxTasks {
		return Task{}, false
	}
	t := Task{ID: "t" + itoa(tf.Next), Title: strings.TrimSpace(title), Status: status, Note: note, UpdatedAt: time.Now().Unix()}
	tf.Next++
	tf.Tasks = append(tf.Tasks, t)
	return t, true
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for ; n > 0; n /= 10 {
		i--
		b[i] = byte('0' + n%10)
	}
	return string(b[i:])
}
