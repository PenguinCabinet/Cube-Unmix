package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/time/rate"
)

type noArguments struct{}
type cubeArguments struct {
	Wait *bool `json:"wait,omitempty" jsonschema:"Defaults to true: wait up to six seconds for a playable cube. Set false to inspect a countdown or animation in progress."`
}
type sceneArguments struct {
	Action string `json:"action" jsonschema:"One of free, timed, time_attack, settings, leaderboard, title, reset"`
}
type motionArguments struct {
	Motion bool `json:"motion" jsonschema:"Whether cube movement is animated"`
}

func runMCP(ctx context.Context, addr string) error {
	return newMCP(addr).Run(ctx, &mcp.StdioTransport{})
}

func toolError(code, message string) (*mcp.CallToolResult, cubeState, error) {
	data, _ := json.Marshal(map[string]string{"code": code, "error": message})
	return nil, cubeState{}, errors.New(string(data))
}

func newMCP(addr string) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "cube-unmix", Version: "1.1.0"}, &mcp.ServerOptions{
		Instructions: "Control the live Cube-Unmix game. To solve the current cube, call get_cube and use facelets (URFDLB). " +
			"If there is no game, call change_scene with free. Submit quarter turns by name, sequentially, using expected_revision from the previous result. " +
			"move_cube replies only after the move is committed. If the revision is stale or the result is uncertain, read get_cube and replan; do not replay blindly.",
		Capabilities: &mcp.ServerCapabilities{Tools: &mcp.ToolCapabilities{ListChanged: false}},
	})
	client := &http.Client{
		Timeout:       7 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	limiter := rate.NewLimiter(20, 10)
	call := func(ctx context.Context, method, path string, body any) (*mcp.CallToolResult, cubeState, error) {
		if !limiter.Allow() {
			return toolError("rate_limited", "Too many tool calls. Call tools sequentially and let get_cube wait for readiness.")
		}
		data, err := json.Marshal(body)
		if err != nil {
			return nil, cubeState{}, err
		}
		request, err := http.NewRequestWithContext(ctx, method, "http://"+addr+"/mcp/v1"+path, bytes.NewReader(data))
		if err != nil {
			return nil, cubeState{}, err
		}
		request.Header.Set("Content-Type", "application/json")
		response, err := client.Do(request)
		if err != nil {
			message := "Could not reach the Cube-Unmix HTTP server. Start it with go run . and check CUBE_UNMIX_PORT."
			if method == http.MethodPost {
				message += " If the game was already running, read get_scene or get_cube before retrying: the action may have reached it."
			}
			return toolError("game_unreachable", message)
		}
		defer response.Body.Close()
		if response.StatusCode == http.StatusNotFound {
			return toolError("game_version_mismatch", "The local game does not support this MCP version. Restart Cube-Unmix from the updated code and call get_scene again.")
		}
		payload, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
		if err != nil {
			return toolError("game_response_incomplete", "Could not read the game response. Read get_scene or get_cube before retrying a change.")
		}
		if response.StatusCode >= 400 && json.Valid(payload) {
			return nil, cubeState{}, errors.New(string(payload))
		}
		var state cubeState
		if response.StatusCode != http.StatusOK || json.Unmarshal(payload, &state) != nil || state.Screen == "" {
			return toolError("unexpected_game_response", fmt.Sprintf("The local game returned an unexpected response (HTTP %d). Check the game version and port, then read get_scene.", response.StatusCode))
		}
		return nil, state, nil
	}
	closed := false
	readOnly := &mcp.ToolAnnotations{OpenWorldHint: &closed, ReadOnlyHint: true}
	mutation := &mcp.ToolAnnotations{OpenWorldHint: &closed}
	settings := &mcp.ToolAnnotations{OpenWorldHint: &closed, IdempotentHint: true}
	outputSchema, err := jsonschema.For[cubeState](nil)
	if err != nil {
		panic(err)
	}
	for _, name := range []string{"action", "cube"} {
		property := outputSchema.Properties[name]
		outputSchema.Properties[name] = &jsonschema.Schema{
			Description: property.Description,
			AnyOf:       []*jsonschema.Schema{property, {Type: "null"}},
		}
	}
	tool := func(name, title, description string, annotations *mcp.ToolAnnotations) *mcp.Tool {
		return &mcp.Tool{Name: name, Title: title, Description: description, Annotations: annotations, OutputSchema: outputSchema}
	}
	mcp.AddTool(server, tool("get_scene", "Inspect the game screen", "Read the current screen, mode and available actions without waiting.", readOnly),
		func(ctx context.Context, _ *mcp.CallToolRequest, _ noArguments) (*mcp.CallToolResult, cubeState, error) {
			return call(ctx, "GET", "/scene", nil)
		})
	mcp.AddTool(server, tool("get_cube", "Read the cube", "Read colors, solver-ready URFDLB facelets, and the revision for the next move. By default waits for any scramble or animation; returns immediately outside a game.", readOnly),
		func(ctx context.Context, _ *mcp.CallToolRequest, args cubeArguments) (*mcp.CallToolResult, cubeState, error) {
			wait := args.Wait == nil || *args.Wait
			return call(ctx, "GET", "/cube?"+url.Values{"wait": {strconv.FormatBool(wait)}}.Encode(), nil)
		})
	mcp.AddTool(server, tool("move_cube", "Turn one cube layer", "Apply one quarter turn and wait until it commits on the shared game. Prefer move notation over the legacy action index. Use expected_revision from the last result to prevent applying a move to a changed board or applying it twice.", mutation),
		func(ctx context.Context, _ *mcp.CallToolRequest, args moveRequest) (*mcp.CallToolResult, cubeState, error) {
			return call(ctx, "POST", "/cube?wait=true", args)
		})
	mcp.AddTool(server, tool("change_scene", "Change game screen", "Start free, timed, or time_attack play, open settings or leaderboard, return to title, or reset in free play. Starting waits for the scramble and any countdown. Using HTTP or MCP during a ranked run places it in the AI division.", mutation),
		func(ctx context.Context, _ *mcp.CallToolRequest, args sceneArguments) (*mcp.CallToolResult, cubeState, error) {
			return call(ctx, "POST", "/scene?wait=true", args)
		})
	mcp.AddTool(server, tool("set_motion", "Set cube animation", "Set animation on or off. Turns apply without waiting when animation is off; normal solver workflows do not need to change this setting.", settings),
		func(ctx context.Context, _ *mcp.CallToolRequest, args motionArguments) (*mcp.CallToolResult, cubeState, error) {
			return call(ctx, "POST", "/settings?state=true", args)
		})
	return server
}
