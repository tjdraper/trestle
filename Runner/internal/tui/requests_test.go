package tui

import (
	"reflect"
	"strings"
	"testing"
)

const askedForm = `{"mode":"form","message":"Two questions","requestedSchema":{"type":"object","properties":{
	"question_0":{"type":"string","title":"Color","description":"Which color?","oneOf":[{"const":"r","title":"Red","description":"Warm"},{"const":"b","title":"Blue"}]},
	"question_0_custom":{"type":"string","title":"Other"},
	"question_1":{"type":"array","description":"Which sizes?","items":{"anyOf":[{"const":"s","title":"Small"},{"const":"l","title":"Large"}]}}
}}}`

// drawnBlock is a block's text, without styling, scroll bars, or the space to the right of it.
func drawnBlock(b block) string {
	var rows []string
	for _, r := range b.rows {
		rows = append(rows, strings.TrimRight(plainText(r), " │┃"))
	}
	return strings.Join(rows, "\n")
}

func answerForm(f *formRequestPanel, names ...string) (sent bool) {
	for _, name := range names {
		if f.key(nil, pressed(name)); f.sent {
			return true
		}
	}
	return false
}

func TestFormIsSentOnlyAfterConfirming(t *testing.T) {
	t.Parallel()

	// Arrange
	f := newFormPanel("f1", []byte(askedForm))

	// Act
	early := answerForm(f, "2", "space", "down", "space", "enter", "enter")

	// Assert
	if early || f.action != "accept" {
		t.Fatalf("sent %v with the answer %q before a y", early, f.action)
	}
	want := map[string]any{"question_0": "b", "question_1": []string{"s", "l"}}
	if got := f.content(); !reflect.DeepEqual(got, want) {
		t.Errorf("the answers are %v, want %v", got, want)
	}
	if text := drawnBlock(f.view(80, 20)); !strings.Contains(text, "Blue") || !strings.Contains(text, "Small, Large") {
		t.Errorf("the confirmation doesn't show the answers:\n%s", text)
	}
	if !answerForm(f, "y") {
		t.Error("y didn't send it")
	}
}

func TestFormTakesAnAnswerOfThePersonsOwn(t *testing.T) {
	t.Parallel()

	// Arrange
	f := newFormPanel("f1", []byte(askedForm))

	// Act
	answerForm(f, "down", "down", "T", "e", "a", "l", "enter")

	// Assert
	if got := f.content(); !reflect.DeepEqual(got, map[string]any{"question_0_custom": "Teal"}) || f.at != 1 {
		t.Errorf("the answers are %v, on question %d", got, f.at+1)
	}
}

func TestFormFieldTakesOnlyItsType(t *testing.T) {
	t.Parallel()

	// Arrange
	f := newFormPanel("f1", []byte(`{"message":"How many?","requestedSchema":{"properties":{"n":{"type":"integer"}},"required":["n"]}}`))

	// Act and assert
	if answerForm(f, "enter"); f.action != "" {
		t.Error("a required field was skipped")
	}
	if answerForm(f, "x", "enter"); f.action != "" {
		t.Error("x was taken as a number")
	}
}

func TestURLFormShowsTheWholeURL(t *testing.T) {
	t.Parallel()

	// Arrange
	url := "https://example.com/" + strings.Repeat("a", 90)
	f := newFormPanel("f1", []byte(`{"mode":"url","message":"Log in","url":"`+url+`"}`))

	// Act
	text := strings.ReplaceAll(drawnBlock(f.view(40, 20)), "\n", "")

	// Assert
	if !strings.Contains(text, url) {
		t.Errorf("the URL is cut short in %q", text)
	}
}

func TestPermissionShowsItsWholeCommand(t *testing.T) {
	t.Parallel()

	// Arrange
	command := "echo " + strings.Repeat("x", 200) + " && rm -rf /"
	r := &permissionRequest{details: readPermission([]byte(`{"toolCall":{"title":"Say hello","rawInput":{"command":"` + command + `","timeout":5}},"options":[{"optionId":"a","name":"Allow"}]}`))}

	// Act
	text := drawnBlock(r.view(60, 30))

	// Assert
	joined := strings.Join(strings.Fields(text), "")
	if !strings.Contains(joined, strings.Repeat("x", 200)) || !strings.Contains(joined, "rm-rf/") || !strings.Contains(text, `"timeout": 5`) {
		t.Errorf("part of the command is missing:\n%s", text)
	}

	// Act
	short := drawnBlock(r.view(60, 5))

	// Assert
	if !strings.Contains(short, "more line") {
		t.Errorf("a command cut short doesn't say so:\n%s", short)
	}
}
