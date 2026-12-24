package tui

import (
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// formRequest is a form as ACP's elicitation asks it (spec §10).
type formRequest struct {
	Mode            string    `json:"mode"`
	Message         cleanText `json:"message"`
	URL             cleanText `json:"url"`
	RequestedSchema struct {
		Properties map[string]formProperty `json:"properties"`
		Required   []string                `json:"required"`
	} `json:"requestedSchema"`
}

type formProperty struct {
	Type        string            `json:"type"`
	Title       cleanText         `json:"title"`
	Description cleanText         `json:"description"`
	OneOf       []titledChoice    `json:"oneOf"`
	AnyOf       []titledChoice    `json:"anyOf"`
	Enum        []json.RawMessage `json:"enum"`
	EnumNames   []cleanText       `json:"enumNames"`
	Items       *formProperty     `json:"items"`
}

type titledChoice struct {
	Const       *string   `json:"const"`
	Title       cleanText `json:"title"`
	Description cleanText `json:"description"`
}

type choice struct {
	value  string
	title  string
	detail string
}

func (p formProperty) choices() []choice {
	var all []choice
	for _, c := range append(slices.Clone(p.OneOf), p.AnyOf...) {
		if c.Const == nil {
			continue
		}
		title := c.Title.line()
		if title == "" {
			title = clean(*c.Const).line()
		}
		all = append(all, choice{*c.Const, title, c.Description.line()})
	}
	if len(all) > 0 {
		return all
	}
	for i, raw := range p.Enum {
		var value string
		if json.Unmarshal(raw, &value) != nil {
			continue
		}
		title := clean(value).line()
		if i < len(p.EnumNames) && p.EnumNames[i] != "" {
			title = p.EnumNames[i].line()
		}
		all = append(all, choice{value: value, title: title})
	}
	return all
}

// question is one field of a form.
type question struct {
	id       string
	header   string
	text     cleanText
	kind     string
	choices  []choice
	multiple bool
	// otherID is the free-text field for an answer of the person's own beside the choices, as the
	// Claude adapter sends each AskUserQuestion question's.
	otherID  string
	required bool
}

const otherSuffix = "_custom"

// questions are a form's fields, in the order of their keys, as the apps ask them.
func (r formRequest) questions() []question {
	properties := r.RequestedSchema.Properties
	of := func(key string) (choices []choice, multiple bool) {
		p := properties[key]
		if choices = p.choices(); len(choices) == 0 && p.Type == "array" && p.Items != nil {
			return p.Items.choices(), true
		}
		return choices, false
	}
	var keys []string
	others := map[string]bool{}
	for key := range properties {
		keys = append(keys, key)
		if base, ok := strings.CutSuffix(key, otherSuffix); ok {
			choices, _ := of(base)
			others[key] = len(choices) > 0
		}
	}
	keys = slices.DeleteFunc(keys, func(key string) bool { return others[key] })
	slices.SortFunc(keys, compareNumbered)

	var all []question
	for _, key := range keys {
		p := properties[key]
		q := question{id: key, header: p.Title.line(), text: p.Description, kind: p.Type}
		q.choices, q.multiple = of(key)
		q.required = len(q.choices) > 0 || slices.Contains(r.RequestedSchema.Required, key)
		if others[key+otherSuffix] {
			q.otherID = key + otherSuffix
		}
		switch {
		case q.text != "":
		case len(keys) == 1 && r.Message != "":
			q.text = r.Message
		case p.Title != "":
			q.text = p.Title
		default:
			q.text = clean(key)
		}
		all = append(all, q)
	}
	return all
}

var trailingNumber = regexp.MustCompile(`^(.*?)(\d+)$`)

// compareNumbered puts question_10 after question_9.
func compareNumbered(a, b string) int {
	x, y := trailingNumber.FindStringSubmatch(a), trailingNumber.FindStringSubmatch(b)
	if x != nil && y != nil && x[1] == y[1] {
		m, _ := strconv.Atoi(x[2])
		n, _ := strconv.Atoi(y[2])
		return m - n
	}
	return strings.Compare(a, b)
}

// answer is a question's answer in words, from an accepted form's content.
func (q question) answer(content map[string]any) string {
	var words []string
	add := func(v any) {
		s, ok := v.(string)
		if !ok || s == "" {
			return
		}
		if i := slices.IndexFunc(q.choices, func(c choice) bool { return c.value == s }); i >= 0 {
			s = q.choices[i].title
		}
		words = append(words, clean(s).line())
	}
	switch v := content[q.id].(type) {
	case string:
		add(v)
	case []any:
		for _, each := range v {
			add(each)
		}
	case bool:
		words = append(words, map[bool]string{true: "Yes", false: "No"}[v])
	case float64:
		words = append(words, strconv.FormatFloat(v, 'f', -1, 64))
	}
	if q.otherID != "" {
		add(content[q.otherID])
	}
	return strings.Join(words, ", ")
}

var toolAnswer = regexp.MustCompile(`"((?:[^"\\]|\\.)*)"="((?:[^"\\]|\\.)*)"`)

// askedAndAnswered are AskUserQuestion's questions from its input, and their answers from its
// result, which is all a stored session keeps of them.
func askedAndAnswered(input json.RawMessage, result string) (questions, answers []string) {
	var asked struct {
		Questions []struct {
			Question cleanText `json:"question"`
		} `json:"questions"`
	}
	_ = json.Unmarshal(input, &asked)
	found := map[string]string{}
	for _, m := range toolAnswer.FindAllStringSubmatch(result, -1) {
		found[m[1]] = m[2]
	}
	for _, q := range asked.Questions {
		questions = append(questions, q.Question.line())
		answers = append(answers, found[string(q.Question)])
	}
	return questions, answers
}
