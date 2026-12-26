package socket

import (
	"encoding/json"
	"errors"

	"github.com/tjdraper/trestle/Runner/internal/notifications"
	"github.com/tjdraper/trestle/Runner/internal/store"
)

const codePushFailed = 1060

// answerNotifications answers a request about notifications, and reports whether it was one
// (spec §12).
func (s *Server) answerNotifications(c *conn, m request) bool {
	switch m.Method {
	case "notifications/get", "notifications/update", "notifications/register",
		"notifications/setKey", "notifications/removeKey", "notifications/test", "notifications/setAtComputer", "notifications/shouldShow":
	default:
		return false
	}
	if s.Notifications == nil {
		c.fail(m.ID, -32601, "The runner doesn't know this method.", nil)
		return true
	}
	if m.Method == "notifications/setAtComputer" {
		// Not on a goroutine, so one that follows another right away is taken after it.
		s.setAtComputer(c, m)
		return true
	}
	// The Keychain and Apple can each keep a request waiting.
	c.inFlight.Go(func() {
		result, err := s.notifications(c, m)
		var invalid *notifications.InvalidError
		var failed *notifications.TestError
		switch {
		case err == nil:
			c.reply(m.ID, result)
		case errors.Is(err, errNotPaired):
			c.fail(m.ID, -32600, "Only a paired device gets push notifications.", nil)
		case errors.As(err, &invalid):
			c.fail(m.ID, -32602, invalid.Message, nil)
		case errors.As(err, &failed):
			c.fail(m.ID, codePushFailed, failed.Message, failed)
		default:
			s.log.Error("couldn't answer a notifications request", "method", m.Method, "error", err)
			c.fail(m.ID, -32603, "The runner failed.", nil)
		}
	})
	return true
}

func (s *Server) setAtComputer(c *conn, m request) {
	var p struct {
		AtComputer *bool `json:"atComputer"`
		Terminal   bool  `json:"terminal"`
	}
	switch {
	case json.Unmarshal(m.Params, &p) != nil || p.AtComputer == nil:
		c.fail(m.ID, -32602, "notifications/setAtComputer needs atComputer.", nil)
	case !c.Interactive():
		c.fail(m.ID, codeNeedsPerson, "No person is at this connection.", nil)
	default:
		s.Notifications.SetAtComputer(c, notifications.Place{DeviceID: c.deviceID(), IsTerminal: p.Terminal}, *p.AtComputer)
		c.reply(m.ID, struct{}{})
	}
}

// deviceID is whose notification choices the connection has. Everything on the Unix socket shares the
// ones of the apps on the runner's own computer.
func (c *conn) deviceID() string {
	if c.address == "" {
		return store.LocalDevice
	}
	return c.signedInDevice().ID
}

var errNotPaired = errors.New("the connection isn't a paired device's")

func (s *Server) notifications(c *conn, m request) (any, error) {
	var p struct {
		NeedsYou    *bool  `json:"needsYou"`
		Finished    *bool  `json:"finished"`
		BuildExpiry *bool  `json:"buildExpiry"`
		Token       string `json:"token"`
		Environment string `json:"environment"`
		Topic       string `json:"topic"`
		KeyID       string `json:"keyId"`
		TeamID      string `json:"teamId"`
		Key         string `json:"key"`
		Kind        string `json:"kind"`
		SessionID   string `json:"sessionId"`
		Terminal    bool   `json:"terminal"`
	}
	if len(m.Params) > 0 && json.Unmarshal(m.Params, &p) != nil {
		return nil, &notifications.InvalidError{Message: m.Method + "'s parameters are malformed."}
	}
	device := c.deviceID()
	var err error
	switch m.Method {
	case "notifications/update":
		if p.NeedsYou == nil && p.Finished == nil && p.BuildExpiry == nil {
			return nil, &notifications.InvalidError{Message: "notifications/update needs needsYou, finished, or buildExpiry."}
		}
		err = s.Notifications.Choose(c.ctx, device, store.ChoiceChanges{NeedsYou: p.NeedsYou, Finished: p.Finished, BuildExpiry: p.BuildExpiry})
	case "notifications/register":
		if device == store.LocalDevice {
			return nil, errNotPaired
		}
		return struct{}{}, s.Notifications.Register(c.ctx, device, store.PushToken{Token: p.Token, Environment: p.Environment, Topic: p.Topic})
	case "notifications/shouldShow":
		if p.Kind != "needsYou" && p.Kind != "finished" {
			return nil, &notifications.InvalidError{Message: "notifications/shouldShow needs kind, needsYou or finished."}
		}
		shows, err := s.Notifications.ShouldShow(c.ctx, c, notifications.Place{DeviceID: device, IsTerminal: p.Terminal}, p.Kind == "needsYou",
			func(other any) bool {
				f, ok := other.(*conn)
				return ok && s.Sessions != nil && s.Sessions.IsReading(f, p.SessionID)
			})
		return map[string]bool{"show": shows}, err
	case "notifications/test":
		return struct{}{}, s.Notifications.Test(c.ctx, device)
	case "notifications/setKey":
		err = s.Notifications.SetKey(p.KeyID, p.TeamID, p.Key)
	case "notifications/removeKey":
		err = s.Notifications.RemoveKey()
	}
	if err != nil {
		return nil, err
	}
	return s.Notifications.Status(c.ctx, device)
}
