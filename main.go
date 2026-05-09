package main

import (
	"context"
	"crypto/subtle"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

const (
	appName = "nta"
	version = "0.1.0"
)

type options struct {
	mode      string
	addr      string
	path      string
	authToken string
	dryRun    bool
}

type notifyArgs struct {
	Title   string `json:"title"`
	Body    string `json:"body"`
	AppName string `json:"app_name"`
	Urgency string `json:"urgency"`
	Icon    string `json:"icon"`
	Timeout int    `json:"timeout"`
	DryRun  bool   `json:"dry_run"`
}

type notifier interface {
	Notify(context.Context, notifyArgs) error
}

type notifySendNotifier struct{}

func main() {
	opts := parseFlags()
	if err := run(opts); err != nil {
		log.Fatalf("%v", err)
	}
}

func parseFlags() options {
	opts := options{}
	flag.StringVar(&opts.mode, "mode", "local", "MCP transport mode: local or remote")
	flag.StringVar(&opts.addr, "addr", ":8080", "listen address for remote mode")
	flag.StringVar(&opts.path, "path", "/mcp", "MCP endpoint path for remote mode")
	flag.StringVar(&opts.authToken, "auth-token", "", "bearer token required for remote mode; defaults to NTA_AUTH_TOKEN")
	flag.BoolVar(&opts.dryRun, "dry-run", false, "validate requests without sending desktop notifications")
	flag.Parse()
	if opts.authToken == "" {
		opts.authToken = os.Getenv("NTA_AUTH_TOKEN")
	}
	return opts
}

func run(opts options) error {
	s := newMCPServer(notifySendNotifier{}, opts.dryRun)

	switch opts.mode {
	case "local":
		log.SetOutput(os.Stderr)
		return server.ServeStdio(s)
	case "remote":
		if opts.authToken == "" {
			return errors.New("remote mode requires -auth-token or NTA_AUTH_TOKEN")
		}
		endpointPath := normalizePath(opts.path)
		log.Printf("starting %s remote MCP server on %s%s", appName, opts.addr, endpointPath)
		mcpHandler := server.NewStreamableHTTPServer(s)
		mux := http.NewServeMux()
		mux.Handle(endpointPath, bearerAuthMiddleware(mcpHandler, opts.authToken))
		httpServer := &http.Server{
			Addr:    opts.addr,
			Handler: mux,
		}
		return httpServer.ListenAndServe()
	default:
		return fmt.Errorf("unknown mode %q: expected local or remote", opts.mode)
	}
}

func bearerAuthMiddleware(next http.Handler, token string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if got == "" || subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func newMCPServer(n notifier, defaultDryRun bool) *server.MCPServer {
	s := server.NewMCPServer(
		appName,
		version,
		server.WithToolCapabilities(false),
	)

	tool := mcp.NewTool("desktop_notify",
		mcp.WithDescription("Send a desktop notification on the host running this MCP server."),
		mcp.WithString("title",
			mcp.Required(),
			mcp.Description("Notification title."),
		),
		mcp.WithString("body",
			mcp.Description("Notification body text."),
		),
		mcp.WithString("app_name",
			mcp.Description("Application name shown by the notification server."),
			mcp.DefaultString(appName),
		),
		mcp.WithString("urgency",
			mcp.Description("Notification urgency."),
			mcp.Enum("low", "normal", "critical"),
			mcp.DefaultString("normal"),
		),
		mcp.WithString("icon",
			mcp.Description("Icon name or path accepted by notify-send."),
		),
		mcp.WithNumber("timeout",
			mcp.Description("Notification timeout in milliseconds; 0 leaves the server default."),
			mcp.Min(0),
			mcp.DefaultNumber(0),
		),
		mcp.WithBoolean("dry_run",
			mcp.Description("Validate arguments but do not invoke notify-send."),
			mcp.DefaultBool(defaultDryRun),
		),
	)

	s.AddTool(tool, mcp.NewTypedToolHandler(func(ctx context.Context, req mcp.CallToolRequest, args notifyArgs) (*mcp.CallToolResult, error) {
		return notifyHandler(ctx, n, defaultDryRun, args)
	}))

	return s
}

func notifyHandler(ctx context.Context, n notifier, defaultDryRun bool, args notifyArgs) (*mcp.CallToolResult, error) {
	if args.Title == "" {
		return mcp.NewToolResultError("title is required"), nil
	}
	if args.AppName == "" {
		args.AppName = appName
	}
	if args.Urgency == "" {
		args.Urgency = "normal"
	}
	if args.Urgency != "low" && args.Urgency != "normal" && args.Urgency != "critical" {
		return mcp.NewToolResultError(`urgency must be one of "low", "normal", or "critical"`), nil
	}
	if args.Timeout < 0 {
		return mcp.NewToolResultError("timeout must be greater than or equal to 0"), nil
	}
	if defaultDryRun {
		args.DryRun = true
	}
	if args.DryRun {
		return mcp.NewToolResultText("desktop notification validated (dry run)"), nil
	}
	if err := n.Notify(ctx, args); err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	return mcp.NewToolResultText("desktop notification sent"), nil
}

func (notifySendNotifier) Notify(ctx context.Context, args notifyArgs) error {
	cmdArgs := []string{"--app-name", args.AppName, "--urgency", args.Urgency}
	if args.Icon != "" {
		cmdArgs = append(cmdArgs, "--icon", args.Icon)
	}
	if args.Timeout > 0 {
		cmdArgs = append(cmdArgs, "--expire-time", strconv.Itoa(args.Timeout))
	}
	cmdArgs = append(cmdArgs, args.Title)
	if args.Body != "" {
		cmdArgs = append(cmdArgs, args.Body)
	}

	cmd := exec.CommandContext(ctx, "notify-send", cmdArgs...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		msg := string(output)
		if msg == "" {
			msg = err.Error()
		}
		return errors.New("notify-send failed: " + msg)
	}
	return nil
}

func normalizePath(path string) string {
	if path == "" {
		return "/mcp"
	}
	normalized := "/" + strings.Trim(path, "/")
	if normalized == "/" {
		return "/"
	}
	return normalized
}

var _ http.Handler = (*server.StreamableHTTPServer)(nil)
