package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type noArguments struct{}
type moveArguments struct {
	Action int `json:"action" jsonschema:"Zero-based move index returned by get_cube"`
}
type sceneArguments struct {
	Action string `json:"action" jsonschema:"One of free, timed, settings, title, reset"`
}
type motionArguments struct {
	Motion bool `json:"motion" jsonschema:"Whether cube movement is animated"`
}

func runMCP(ctx context.Context, addr string) error {
	server := mcp.NewServer(&mcp.Implementation{Name: "cube-unmix", Version: "1.0.0"}, nil)
	client := &http.Client{Timeout: 5 * time.Second}
	call := func(ctx context.Context, method, path string, body any) (*mcp.CallToolResult, any, error) {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, nil, err
		}
		request, err := http.NewRequestWithContext(ctx, method, "http://"+addr+path, bytes.NewReader(data))
		if err != nil {
			return nil, nil, err
		}
		request.Header.Set("Content-Type", "application/json")
		response, err := client.Do(request)
		if err != nil {
			return nil, nil, err
		}
		defer response.Body.Close()
		payload, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
		if err != nil {
			return nil, nil, err
		}
		return &mcp.CallToolResult{
			Content: []mcp.Content{&mcp.TextContent{Text: string(payload)}},
			IsError: response.StatusCode >= 400,
		}, nil, nil
	}
	mcp.AddTool(server, &mcp.Tool{Name: "get_scene", Description: "Read the current screen and available actions."},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ noArguments) (*mcp.CallToolResult, any, error) {
			return call(ctx, "GET", "/scene", nil)
		})
	mcp.AddTool(server, &mcp.Tool{Name: "get_cube", Description: "Read cube colors and the current move index list."},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ noArguments) (*mcp.CallToolResult, any, error) {
			return call(ctx, "GET", "/cube", nil)
		})
	mcp.AddTool(server, &mcp.Tool{Name: "move_cube", Description: "Apply a move when the cube is ready."},
		func(ctx context.Context, _ *mcp.CallToolRequest, args moveArguments) (*mcp.CallToolResult, any, error) {
			return call(ctx, "POST", "/cube", args)
		})
	mcp.AddTool(server, &mcp.Tool{Name: "change_scene", Description: "Open a mode, return to title, or reset during free play."},
		func(ctx context.Context, _ *mcp.CallToolRequest, args sceneArguments) (*mcp.CallToolResult, any, error) {
			return call(ctx, "POST", "/scene", args)
		})
	mcp.AddTool(server, &mcp.Tool{Name: "set_motion", Description: "Enable or disable cube movement animations."},
		func(ctx context.Context, _ *mcp.CallToolRequest, args motionArguments) (*mcp.CallToolResult, any, error) {
			return call(ctx, "POST", "/settings", args)
		})
	return server.Run(ctx, &mcp.StdioTransport{})
}
