package server

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/VihangaFTW/catchup-mcp/internal/logging"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	ListenAddr = "127.0.0.1:8080"
	MCPPath    = "/mcp"
	Version    = "v0.1.0"
)

// NewHTTPServer wraps a MCP server with the given tools.
//
// A MCP server holds tools, prompts, resources and answers JSON-RPC messages.
// However, it does not implement http.Handler for HTTP communication.
// Hence, the MCP server is wrapped by a local HTTP server.
func NewHTTPServer(tk *Toolkit) *http.Server {
	return &http.Server{
		Addr:              ListenAddr,
		Handler:           newMCPHandler(newMCPServer(tk)),
		ReadHeaderTimeout: 10 * time.Second,
		ErrorLog:          slog.NewLogLogger(slog.Default().Handler(), slog.LevelError),
	}
}

func newMCPHandler(server *mcp.Server) http.Handler {
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return server
	}, &mcp.StreamableHTTPOptions{
		Stateless:                    true,
		PropagateRequestCancellation: true,
		Logger:                       mcpSDKLogger(),
	})

	mux := http.NewServeMux()
	// wrap our mcp handler with a default handler that checks for CSRF attacks
	mux.Handle(MCPPath, http.NewCrossOriginProtection().Handler(handler))

	return HTTPRequestLogger(mux)
}

func newMCPServer(tk *Toolkit) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "catchup", Version: Version}, &mcp.ServerOptions{
		Logger:       mcpSDKLogger(),
		Capabilities: &mcp.ServerCapabilities{Tools: &mcp.ToolCapabilities{}},
	})

	mcp.AddTool(server, &mcp.Tool{Name: "list_classes", Description: "List the user's Google Classroom classes, with each class's name, section and id. Archived classes appear when include_archived is true"}, tk.listCourses)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_topics",
		Description: "List the topics of one class. Topics are the headings that group the classwork. Give the class as its id, or as words from its name and section.",
	}, tk.listTopics)

	mcp.AddTool(server, &mcp.Tool{
		Name:        toolListCoursework,
		Description: "List the published coursework of one class, newest first, with each item's type, topic, posted date and due date. Give the class as its id, or as words from its name and section.",
	}, tk.listCoursework)

	mcp.AddTool(server, &mcp.Tool{
		Name:        toolGetCoursework,
		Description: "Get one coursework item with its description, points, choices and attachments. Attachments in Google Drive come with their Drive file id.",
	}, tk.getCoursework)

	mcp.AddTool(server, &mcp.Tool{
		Name:        toolSearchResources,
		Description: "Find files and links posted to classes. Matches words in post titles, attachment titles, topic names and post text across every active class, or one class. Each result gives the link and, for a Google Drive file, its Drive file id. Catchup does not read file contents.",
	}, tk.searchResources)

	mcp.AddTool(server, &mcp.Tool{
		Name:        toolMissingSubmissions,
		Description: "List the students who have not turned in coursework, with each item marked past due or not yet due. Work the teacher returned counts as done. Without coursework or due, it checks the coursework due in the last 14 days.",
	}, tk.missingSubmissions)

	// logging middleware for mcp requests
	server.AddReceivingMiddleware(MCPRequestLogger)

	return server
}

func mcpSDKLogger() *slog.Logger {
	return logging.ToMinLogger(slog.Default(), slog.LevelWarn).With("component", "mcp-sdk")
}
