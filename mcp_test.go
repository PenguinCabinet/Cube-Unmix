package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMCPSequentialMoves(t *testing.T) {
	ctx := context.Background()
	game := &service{game: newGame()}
	httpServer := httptest.NewServer(game.handler())
	defer httpServer.Close()
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	server := newMCP(strings.TrimPrefix(httpServer.URL, "http://"))
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer serverSession.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "cube-unmix-test", Version: "1"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	call := func(name string, args any) *mcp.CallToolResult {
		t.Helper()
		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	state := func(result *mcp.CallToolResult) cubeState {
		t.Helper()
		if result.IsError {
			t.Fatalf("unexpected tool error: %s", result.Content[0].(*mcp.TextContent).Text)
		}
		var decoded cubeState
		data, err := json.Marshal(result.StructuredContent)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, &decoded); err != nil {
			t.Fatal(err)
		}
		if len(result.Content) == 0 {
			t.Fatal("missing MCP text fallback")
		}
		return decoded
	}
	title := state(call("get_cube", map[string]any{}))
	if title.Screen != "title" || title.Cube != nil || title.Ready {
		t.Fatalf("unexpected title state: %+v", title)
	}
	before := state(call("change_scene", sceneArguments{Action: "free"}))
	if !before.Ready || before.Cube == nil || len(before.Facelets) != 54 || !before.Motion {
		t.Fatalf("opening scramble not complete: %+v", before)
	}
	step := moveRequest{Move: "R", ExpectedRevision: &before.Revision}
	after := state(call("move_cube", step))
	if !after.Ready || after.Move != "R" || after.Revision == before.Revision || *after.Cube == *before.Cube {
		t.Fatalf("move did not commit before returning: %+v", after)
	}
	if duplicate := call("move_cube", step); !duplicate.IsError ||
		!strings.Contains(duplicate.Content[0].(*mcp.TextContent).Text, "stale_revision") {
		t.Fatalf("duplicate move was not rejected: %+v", duplicate)
	}
	restored := state(call("move_cube", moveRequest{Move: "R'", ExpectedRevision: &after.Revision}))
	if *restored.Cube != *before.Cube || restored.Facelets != before.Facelets {
		t.Fatal("inverse move immediately after the first result did not restore the board")
	}
}
