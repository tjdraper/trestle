package tui

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/client"
)

// The protocol's error codes the TUI acts on (Protocol/spec.md §14).
const (
	codeNeedsPerson     = 1004
	codeAlreadyAnswered = 1013
	codeLoginRequired   = 1023
)

func isCode(err error, code int) bool {
	var e *client.Error
	return errors.As(err, &e) && e.Code == code
}

// problem is an error the protocol carries, as text to show.
type problem struct {
	Code    int       `json:"code"`
	Message cleanText `json:"message"`
}

// summary is a session as the session list has it (spec §8).
type summary struct {
	SessionID     string     `json:"sessionId"`
	LineID        string     `json:"lineId"`
	ProjectID     string     `json:"projectId"`
	Cwd           cleanText  `json:"cwd"`
	Title         cleanText  `json:"title"`
	UpdatedAt     time.Time  `json:"updatedAt"`
	State         string     `json:"state"`
	TurnStartedAt *time.Time `json:"turnStartedAt"`
	StopReason    string     `json:"stopReason"`
	Error         *problem   `json:"error"`
	Pinned        bool       `json:"pinned"`
	Unread        bool       `json:"unread"`
	Archived      bool       `json:"archived"`
	// ImportedFrom is where an imported session came from, such as Amp, or empty for a line's.
	ImportedFrom cleanText `json:"importedFrom"`
}

func (s summary) title() string {
	if t := s.Title.line(); t != "" {
		return t
	}
	return "New session"
}

type project struct {
	ProjectID string    `json:"projectId"`
	Path      string    `json:"path"`
	Name      cleanText `json:"name"`
	UpdatedAt time.Time `json:"updatedAt"`
	Favorite  bool      `json:"favorite"`
	// Access is waiting or denied when the runner can't list the folder.
	Access string `json:"access"`
}

// line is a harness on a runner (spec §6).
type line struct {
	LineID string    `json:"lineId"`
	Name   cleanText `json:"name"`
	State  string    `json:"state"`
	Login  struct {
		State string `json:"state"`
	} `json:"login"`
	Harness struct {
		Version          cleanText `json:"version"`
		Minimum          cleanText `json:"minimum"`
		Latest           cleanText `json:"latest"`
		Updatable        bool      `json:"updatable"`
		LoginShell       cleanText `json:"loginShell"`
		LoginShellFailed bool      `json:"loginShellFailed"`
	} `json:"harness"`
	Quota struct {
		Pools []quotaPool `json:"pools"`
	} `json:"quota"`
	Offered struct {
		ACP      sessionACP     `json:"acp"`
		Commands []slashCommand `json:"commands"`
	} `json:"offered"`
	// Oversight has the line's modes, and the values of each option that changes it, from the most to
	// the least.
	Oversight struct {
		Modes         []string            `json:"modes"`
		ConfigOptions map[string][]string `json:"configOptions"`
	} `json:"oversight"`
}

// quotaPool is one of a harness's usage limits, as ACP has it.
type quotaPool struct {
	PoolID string    `json:"poolId"`
	Label  cleanText `json:"label"`
	State  string    `json:"state"`
	Meters []struct {
		Label    cleanText  `json:"label"`
		ResetsAt *time.Time `json:"resetsAt"`
		Status   string     `json:"status"`
	} `json:"meters"`
}

type slashCommand struct {
	Name        cleanText `json:"name"`
	Description cleanText `json:"description"`
}

type mode struct {
	ID          string    `json:"id"`
	Name        cleanText `json:"name"`
	Description cleanText `json:"description"`
}

// configOption is one of a session's options, such as its model. The choices can come in groups.
type configOption struct {
	ID           string          `json:"id"`
	Name         cleanText       `json:"name"`
	Category     string          `json:"category"`
	Type         string          `json:"type"`
	CurrentValue json.RawMessage `json:"currentValue"`
	Options      []optionValue   `json:"options"`
}

type optionValue struct {
	Value       string        `json:"value"`
	Name        cleanText     `json:"name"`
	Description cleanText     `json:"description"`
	Options     []optionValue `json:"options"`
}

func (o configOption) isModel() bool  { return o.Category == "model" || o.ID == "model" }
func (o configOption) isEffort() bool { return o.Category == "thought_level" || o.ID == "effort" }
func (o configOption) isMode() bool   { return o.Category == "mode" || o.ID == "mode" }

// values are the option's choices, without their groups.
func (o configOption) values() []optionValue {
	var all []optionValue
	for _, v := range o.Options {
		if len(v.Options) > 0 {
			all = append(all, v.Options...)
		} else {
			all = append(all, v)
		}
	}
	return all
}

func (o configOption) current() string {
	var s string
	if json.Unmarshal(o.CurrentValue, &s) != nil {
		return string(o.CurrentValue)
	}
	return s
}

func (o configOption) currentName() string {
	for _, v := range o.values() {
		if v.Value == o.current() {
			return v.Name.line()
		}
	}
	return clean(o.current()).line()
}

// sessionACP is what a line offers a session (spec §9, Opening and following).
type sessionACP struct {
	Modes *struct {
		CurrentModeID  string `json:"currentModeId"`
		AvailableModes []mode `json:"availableModes"`
	} `json:"modes"`
	ConfigOptions []configOption `json:"configOptions"`
}

// opened is the answer to session/open and session/new.
type opened struct {
	Session summary    `json:"session"`
	Replay  string     `json:"replay"`
	ACP     sessionACP `json:"acp"`
	Earlier *string    `json:"earlier"`
	// EarlierSize is how many bytes of events come before Earlier, or nil from an older runner.
	EarlierSize *int                  `json:"earlierSize"`
	Standing    []client.Notification `json:"standing"`
}

// sessionNews is the parameters of any notification about a session.
type sessionNews struct {
	SessionID     string          `json:"sessionId"`
	LineID        string          `json:"lineId"`
	Position      string          `json:"position"`
	Subagent      string          `json:"subagent"`
	Update        json.RawMessage `json:"update"`
	State         string          `json:"state"`
	StopReason    string          `json:"stopReason"`
	Error         *problem        `json:"error"`
	TurnStartedAt *time.Time      `json:"turnStartedAt"`
	CanTakeOver   bool            `json:"canTakeOver"`
	Queued        int             `json:"queued"`
	Deleted       bool            `json:"deleted"`
	Background    []struct {
		Name cleanText `json:"name"`
	} `json:"background"`
	PermissionID string          `json:"permissionId"`
	FormID       string          `json:"formId"`
	Request      json.RawMessage `json:"request"`
	Outcome      *struct {
		Outcome  string `json:"outcome"`
		OptionID string `json:"optionId"`
	} `json:"outcome"`
	Response   *formResponse `json:"response"`
	Completed  bool          `json:"completed"`
	AnsweredBy *struct {
		Name cleanText `json:"name"`
	} `json:"answeredBy"`
	Session     summary    `json:"session"`
	ACP         sessionACP `json:"acp"`
	Earlier     *string    `json:"earlier"`
	EarlierSize *int       `json:"earlierSize"`
	// Standing comes with session/reset, as it does with session/open.
	Standing []client.Notification `json:"standing"`
}

func readNews(n client.Notification) sessionNews {
	var p sessionNews
	_ = json.Unmarshal(n.Params, &p)
	return p
}

type formResponse struct {
	Action  string         `json:"action"`
	Content map[string]any `json:"content"`
}
