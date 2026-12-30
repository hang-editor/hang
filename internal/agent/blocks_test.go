package agent

import (
	"encoding/json"
	"testing"

	acp "github.com/coder/acp-go-sdk"
)

func TestBlocks(t *testing.T) {
	ctx := []Resource{{Path: "/w/a b.go", Text: "x := \"```\"\n", From: 3, To: 4}, {Path: "/w/c.txt", Text: "all"}}
	got := blocks("explain", ctx, false)
	want := "explain\n\n/w/a b.go, lines 3 to 4:\n````\nx := \"```\"\n````\n\n/w/c.txt:\n```\nall\n```"
	if len(got) != 1 || got[0].Text.Text != want {
		t.Errorf("got %q", got[0].Text.Text)
	}
	got = blocks("explain", ctx, true)
	if len(got) != 3 || got[1].Resource.Resource.TextResourceContents.Uri != "file:///w/a%20b.go#L3-4" || got[2].Resource.Resource.TextResourceContents.Uri != "file:///w/c.txt" {
		t.Errorf("embedded %+v", got)
	}
}

func TestOutput(t *testing.T) {
	fenced := []acp.ToolCallContent{acp.ToolContent(acp.TextBlock("```console\nstep 1\nall passed\n```"))}
	if got := output(json.RawMessage(`"raw out"`), fenced); got != "raw out" {
		t.Errorf("raw output: %q", got)
	}
	if got := output(nil, fenced); got != "step 1\nall passed" {
		t.Errorf("content: %q", got)
	}
	if got := output(json.RawMessage(`{"exit":1}`), nil); got != "" {
		t.Errorf("structured raw output: %q", got)
	}
}
