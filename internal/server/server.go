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

	mcp.AddTool(server, &mcp.Tool{Name: "list_classes", Annotations: readOnly, Description: "List the user's Google Classroom classes, with each class's name, section and id. Archived classes appear when include_archived is true"}, tk.listCourses)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_topics",
		Annotations: readOnly,
		Description: "List the topics of one class. Topics are the headings that group the classwork. Give the class as its id, or as words from its name and section.",
	}, tk.listTopics)

	mcp.AddTool(server, &mcp.Tool{
		Name:        toolListCoursework,
		Annotations: readOnly,
		Description: "List the published coursework of one class, newest first, with each item's type, topic, posted date and due date. Give the class as its id, or as words from its name and section.",
	}, tk.listCoursework)

	mcp.AddTool(server, &mcp.Tool{
		Name:        toolGetCoursework,
		Annotations: readOnly,
		Description: "Get one coursework item with its description, points, choices and attachments. Attachments in Google Drive come with their Drive file id.",
	}, tk.getCoursework)

	mcp.AddTool(server, &mcp.Tool{
		Name:        toolSearchResources,
		Annotations: readOnly,
		Description: "Find files and links posted to classes. Matches words in post titles, attachment titles, topic names and post text across every active class, or one class. Each result gives the link and, for a Google Drive file, its Drive file id. Catchup does not read file contents.",
	}, tk.searchResources)

	mcp.AddTool(server, &mcp.Tool{
		Name:        toolMissingSubmissions,
		Annotations: readOnly,
		Description: "List the students who have not turned in coursework, with each item marked past due or not yet due. Work the teacher returned counts as done. Without coursework or due, it checks the coursework due in the last 14 days.",
	}, tk.missingSubmissions)

	mcp.AddTool(server, &mcp.Tool{
		Name:        toolCreateCoursework,
		Annotations: creates,
		Description: "Create an assignment, a short answer question or a multiple choice question in one class. It is a draft unless publish is true. Set publish only when the teacher asks to post it to students now.",
	}, tk.createCoursework)

	mcp.AddTool(server, &mcp.Tool{
		Name:        toolUpdateCoursework,
		Annotations: changes,
		Description: "Change the title, description, points, due date or topic of coursework, or publish a draft. Google allows this only for coursework that Catchup created, not coursework made in Classroom.",
	}, tk.updateCoursework)

	mcp.AddTool(server, &mcp.Tool{
		Name:        toolCreateTopic,
		Annotations: creates,
		Description: "Add a topic to one class. Topics are the headings that group the classwork.",
	}, tk.createTopic)

	mcp.AddTool(server, &mcp.Tool{
		Name:        toolCreateAnnouncement,
		Annotations: creates,
		Description: "Create an announcement in one class's stream. It is a draft unless publish is true. Set publish only when the teacher asks to post it to students now.",
	}, tk.createAnnouncement)

	mcp.AddTool(server, &mcp.Tool{
		Name:        toolCreateRubric,
		Annotations: creates,
		Description: "Add a rubric to coursework that Catchup created. Each criterion has levels with a title, a description and points. Google needs a Workspace for Education Plus license for the teacher and the class owner.",
	}, tk.createRubric)

	mcp.AddTool(server, &mcp.Tool{
		Name:        toolDeleteCoursework,
		Annotations: deletes,
		Description: "Delete coursework and its student submissions for good. Google allows this only for coursework that Catchup created. Ask the teacher to confirm first.",
	}, tk.deleteCoursework)

	mcp.AddTool(server, &mcp.Tool{
		Name:        toolDeleteAnnouncement,
		Annotations: deletes,
		Description: "Delete an announcement for good. Google allows this only for announcements that Catchup created. Ask the teacher to confirm first.",
	}, tk.deleteAnnouncement)

	mcp.AddTool(server, &mcp.Tool{
		Name:        toolDeleteTopic,
		Annotations: deletes,
		Description: "Delete a topic from one class. The posts in it stay in the class without a topic. Ask the teacher to confirm first.",
	}, tk.deleteTopic)

	// logging middleware for mcp requests
	server.AddReceivingMiddleware(MCPRequestLogger)

	return server
}

var (
	readOnly = &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: new(true)}
	creates  = &mcp.ToolAnnotations{DestructiveHint: new(false), OpenWorldHint: new(true)}
	changes  = &mcp.ToolAnnotations{DestructiveHint: new(true), IdempotentHint: true, OpenWorldHint: new(true)}
	deletes  = &mcp.ToolAnnotations{DestructiveHint: new(true), OpenWorldHint: new(true)}
)

func mcpSDKLogger() *slog.Logger {
	return logging.ToMinLogger(slog.Default(), slog.LevelWarn).With("component", "mcp-sdk")
}
