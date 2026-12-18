package sessions

import (
	"encoding/json"
	"slices"
)

// backgroundTask is work the agent started that goes on after its turn, such as a command it ran
// in the background, or a turn it started itself, as the Claude adapter's `asyncTasks` extension
// reports them (Protocol/spec.md §9).
type backgroundTask struct {
	ID       string `json:"-"`
	Name     string `json:"name"`
	TaskType string `json:"taskType"`
}

// learnBackgroundLocked keeps the session's live background tasks from the adapter's updates, and
// tells followers when they change. It answers whether the update was one of them.
func (s *Session) learnBackgroundLocked(kind string, update json.RawMessage) bool {
	var u struct {
		AsyncTaskID string `json:"asyncTaskId"`
		Name        string `json:"name"`
		TaskType    string `json:"taskType"`
		State       string `json:"state"`
	}
	switch kind {
	case "async_task_spawned":
		if json.Unmarshal(update, &u) != nil || u.AsyncTaskID == "" {
			return true
		}
		if !slices.ContainsFunc(s.background, func(t backgroundTask) bool { return t.ID == u.AsyncTaskID }) {
			s.background = append(s.background, backgroundTask{ID: u.AsyncTaskID, Name: u.Name, TaskType: u.TaskType})
			s.backgroundChangedLocked()
		}
		return true
	case "async_task_state_update":
		if json.Unmarshal(update, &u) != nil {
			return true
		}
		switch u.State {
		case "completed", "failed", "stopped":
			before := len(s.background)
			s.background = slices.DeleteFunc(s.background, func(t backgroundTask) bool { return t.ID == u.AsyncTaskID })
			if len(s.background) != before {
				s.backgroundChangedLocked()
			}
		}
		return true
	}
	return false
}

// backgroundChangedLocked tells followers what the session waits on now, and keeps the line from
// closing it while anything runs, since closing it would stop the work.
func (s *Session) backgroundChangedLocked() {
	s.setStateLocked(s.state, nil)
	s.m.log.Info("background tasks changed", "lineId", s.line.ID(), "count", len(s.background))
}

// clearBackgroundLocked forgets the tasks of a session that has left its line, which stopped them.
func (s *Session) clearBackgroundLocked() {
	s.background = nil
}
