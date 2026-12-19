package sessions

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	_ "image/gif"  // So sizeOfImage reads GIFs.
	_ "image/jpeg" // So sizeOfImage reads JPEGs.
	_ "image/png"  // So sizeOfImage reads PNGs.
	"maps"
	"slices"
	"strconv"
	"strings"
)

// imageMark is in every event with an image. The stream's events were encoded by this package, so
// they have no space around the colon.
var imageMark = []byte(`"type":"image"`)

// withoutImages returns an event's params with each image's data replaced by what a client needs to
// keep room for it and ask for it, or nil when there are no images.
func withoutImages(position string, params json.RawMessage) json.RawMessage {
	if !bytes.Contains(params, imageMark) {
		return nil
	}
	value, ok := decodeExactly(params)
	if !ok {
		return nil
	}
	count := 0
	eachImage(value, func(block map[string]any, data string) bool {
		about := map[string]any{"imageId": position + ":" + strconv.Itoa(count), "size": decodedSize(data)}
		if width, height, ok := sizeOfImage(data); ok {
			about["width"], about["height"] = width, height
		}
		meta, ok := block["_meta"].(map[string]any)
		if !ok {
			meta = map[string]any{}
			block["_meta"] = meta
		}
		meta["trestle"] = about
		block["data"] = ""
		count++
		return true
	})
	if count == 0 {
		return nil
	}
	light, err := json.Marshal(value)
	if err != nil {
		return nil
	}
	return light
}

// decodeExactly keeps numbers as they're written, so an event goes out as the line sent it.
func decodeExactly(raw json.RawMessage) (any, bool) {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var value any
	return value, d.Decode(&value) == nil
}

// eachImage calls use for every ACP image block with data in value, always in the same order,
// until use returns false. It returns whether use never did.
func eachImage(value any, use func(block map[string]any, data string) bool) bool {
	switch v := value.(type) {
	case []any:
		for _, item := range v {
			if !eachImage(item, use) {
				return false
			}
		}
	case map[string]any:
		if data, ok := v["data"].(string); ok && v["type"] == "image" && data != "" {
			return use(v, data)
		}
		for _, key := range slices.Sorted(maps.Keys(v)) {
			if !eachImage(v[key], use) {
				return false
			}
		}
	}
	return true
}

func decodedSize(data string) int {
	return len(strings.TrimRight(data, "=")) * 3 / 4
}

func sizeOfImage(data string) (width, height int, ok bool) {
	config, _, err := image.DecodeConfig(base64.NewDecoder(base64.StdEncoding, strings.NewReader(data)))
	return config.Width, config.Height, err == nil
}

// ImageParams are session/image's parameters.
type ImageParams struct {
	SessionID string `json:"sessionId"`
	ImageID   string `json:"imageId"`
	Offset    int    `json:"offset"`
	Limit     int    `json:"limit"`
}

// Image answers with part of an image that was left out of an event.
func (m *Coordinator) Image(f Follower, p ImageParams, answer Answer) {
	s, _, e := m.followedBy(f, p.SessionID)
	if e != nil {
		answer(nil, e)
		return
	}
	var params json.RawMessage
	number := -1
	if at := strings.LastIndex(p.ImageID, ":"); at > 0 {
		if i := s.stream.index(p.ImageID[:at]); i >= 0 {
			params = s.stream.events[i].params
			if n, err := strconv.Atoi(p.ImageID[at+1:]); err == nil {
				number = n
			}
		}
	}
	// Decoding a big event is slow enough not to hold the session up for.
	s.mu.Unlock()

	var encoded string
	if value, ok := decodeExactly(params); ok && number >= 0 {
		eachImage(value, func(_ map[string]any, data string) bool {
			if number == 0 {
				encoded = data
			}
			number--
			return number >= 0
		})
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if encoded == "" || err != nil {
		answer(nil, notFound("image"))
		return
	}
	if p.Offset < 0 || p.Offset > len(data) {
		answer(nil, invalid("offset is outside the image."))
		return
	}
	end := min(len(data), p.Offset+min(max(p.Limit, 1), maxPiece))
	answer(map[string]any{"data": base64.StdEncoding.EncodeToString(data[p.Offset:end]), "size": len(data)}, nil)
}
