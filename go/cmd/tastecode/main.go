// main.go is the CLI dispatch hub. It parses os.Args via cli.ParseArgs,
// then routes to sub-commands: REPL (interactive), prompt (single-shot), status, doctor,
// init, session resume, and export. The central type is ConversationRuntime from runtime.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	goruntime "runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	acpxpkg "github.com/autobytaste-lab/tastecode-go/internal/acpx"
	"github.com/autobytaste-lab/tastecode-go/internal/api"
	"github.com/autobytaste-lab/tastecode-go/internal/cli"
	commandspkg "github.com/autobytaste-lab/tastecode-go/internal/commands"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
	gatewaypkg "github.com/autobytaste-lab/tastecode-go/internal/gateway"
	"github.com/autobytaste-lab/tastecode-go/internal/logger"
	"github.com/autobytaste-lab/tastecode-go/internal/lsp"
	mcppkg "github.com/autobytaste-lab/tastecode-go/internal/mcp"
	monitorpkg "github.com/autobytaste-lab/tastecode-go/internal/monitor"
	pluginpkg "github.com/autobytaste-lab/tastecode-go/internal/plugin"
	promptpkg "github.com/autobytaste-lab/tastecode-go/internal/prompt"
	runtimepkg "github.com/autobytaste-lab/tastecode-go/internal/runtime"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
	skillspkg "github.com/autobytaste-lab/tastecode-go/internal/skills"
	tailnetpkg "github.com/autobytaste-lab/tastecode-go/internal/tailnet"
	toolspkg "github.com/autobytaste-lab/tastecode-go/internal/tools"
	"github.com/autobytaste-lab/tastecode-go/internal/tui"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
	"github.com/autobytaste-lab/tastecode-go/internal/webui"
)

func main() {
	monitor, logErr := logger.InitFromEnv()
	if logErr != nil {
		fmt.Fprintf(os.Stderr, "logger warning: %v\n", logErr)
	} else {
		defer monitor.Close()
		monitor.Info("process.started", "arg_count", max(0, len(os.Args)-1))
	}

	if len(os.Args) < 2 {
		fmt.Println(cli.RenderHelp())
		os.Exit(1)
	}

	if mode, addr := classifyGatewayCommandForTest(os.Args); mode == "gateway" {
		if err := runGatewayServer(context.Background(), addr); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	action, err := cli.ParseArgs(os.Args[1:])
	if err != nil {
		logger.Default().Error("cli.parse_failed", err)
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	logger.Default().Info("cli.action", "action", fmt.Sprintf("%T", action))

	switch a := action.(type) {
	case *cli.Help:
		fmt.Println(cli.RenderHelp())

	case *cli.Version:
		printVersion(a.OutputFormat)

	case *cli.Status:
		printStatus(a.Model, a.PermissionMode, a.OutputFormat)

	case *cli.Sandbox:
		printSandboxStatus(a.OutputFormat)

	case *cli.Doctor:
		runDoctorWithReport(a.SessionID, a.AgentMode, a.FixMode, a.ReportMode, a.OutputFormat)

	case *cli.Auth:
		if err := runAuthCommand(a.Args, a.OutputFormat); err != nil {
			fmt.Fprintf(os.Stderr, "auth error: %v\n", err)
			os.Exit(1)
		}

	case *cli.Acp:
		printAcpStatus(a.OutputFormat)

	case *cli.Acpx:
		if err := runAcpxCommand(a.Args, a.OutputFormat); err != nil {
			fmt.Fprintf(os.Stderr, "acpx error: %v\n", err)
			os.Exit(acpxpkg.ExitCode(err))
		}

	case *cli.State:
		if errMsg := runWorkerState(a.OutputFormat); errMsg != "" {
			fmt.Fprintf(os.Stderr, "%s\n", errMsg)
			os.Exit(1)
		}

	case *cli.Init:
		handleInitCommand()

	case *cli.Repl:
		runRepl(a.Model, a.AllowedTools, a.PermissionMode, a.BaseCommit, a.ReasoningEffort, a.AllowBroadCwd, a.Theme)

	case *cli.Web:
		runWeb(a)

	case *cli.Monitor:
		if err := runMonitor(context.Background(), a); err != nil {
			fmt.Fprintf(os.Stderr, "monitor error: %v\n", err)
			os.Exit(1)
		}

	case *cli.Prompt:
		runPrompt(a)

	case *cli.ResumeSession:
		resumeSession(a.SessionPath, a.Commands, a.OutputFormat)

	case *cli.Export:
		exportSession(a.SessionReference, a.OutputPath, a.OutputFormat)

	case *cli.HelpTopic:
		fmt.Println(cli.RenderHelpTopic(a.Topic))

	case *cli.Skills:
		if err := runSkillsCommand(a.Args, a.OutputFormat); err != nil {
			fmt.Fprintf(os.Stderr, "skills error: %v\n", err)
			os.Exit(1)
		}

	case *cli.ChatAction:
		runChat()

	default:
		fmt.Fprintf(os.Stderr, "unknown action type: %T\n", action)
		os.Exit(1)
	}
}

func classifyGatewayCommandForTest(args []string) (string, string) {
	if len(args) < 2 || args[1] != "gateway" {
		return "", ""
	}
	addr := "0.0.0.0:8766"
	for i := 2; i+1 < len(args); i++ {
		if args[i] == "--addr" {
			addr = args[i+1]
		}
	}
	return "gateway", addr
}

func runGatewayServer(ctx context.Context, addr string) error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	storePath := filepath.Join(cwd, ".tastecode", "gateway.sqlite")
	repo, err := gatewaypkg.OpenSQLiteRepository(storePath)
	if err != nil {
		return err
	}
	defer repo.Close()
	auth := gatewaypkg.NewAuthService(repo, time.Now)
	if _, err := auth.BootstrapOwner(ctx); err != nil {
		return err
	}
	audit := gatewaypkg.NewAuditService(repo, time.Now, 7*24*time.Hour)
	superpower := newGatewaySuperpowerService(repo, audit, time.Now)
	server := gatewaypkg.NewServer(gatewaypkg.ServerConfig{
		Repository:  repo,
		Auth:        auth,
		Audit:       audit,
		Projects:    gatewaypkg.NewProjectService(repo, time.Now),
		Workers:     gatewaypkg.NewWorkerManager(repo, time.Now),
		Sandbox:     gatewaypkg.NewDefaultSandboxAdapter(),
		Superpower:  superpower,
		BindAddress: addr,
		Version:     "0.1.0",
	})
	httpServer := &http.Server{Addr: addr, Handler: server, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		<-ctx.Done()
		_ = httpServer.Shutdown(context.Background())
	}()
	fmt.Printf("TasteCode gateway\n  URL http://%s/api/gateway/health\n", addr)
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

func runMonitor(ctx context.Context, action *cli.Monitor) error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	cfg, err := config.LoadFromDir(cwd)
	if err != nil {
		return err
	}
	storePath := strings.TrimSpace(action.StorePath)
	if storePath == "" {
		storePath = monitorpkg.DefaultStorePath(cwd)
	}
	store, err := monitorpkg.OpenStore(storePath)
	if err != nil {
		return err
	}
	defer store.Close()
	coord := monitorpkg.NewCoordinator(monitorpkg.CoordinatorConfig{Store: store, AdminToken: action.Token, MaxPayloadBytes: 1024 * 1024, EnablePprof: action.Pprof})
	addr := net.JoinHostPort(action.Host, strconv.Itoa(action.Port))
	httpServer := &http.Server{Addr: addr, Handler: coord, ReadHeaderTimeout: 5 * time.Second}
	var tailnetNode *tailnetpkg.RuntimeNode
	var tailnetCancel context.CancelFunc
	var tailnetShutdown func(context.Context) error
	if tailnetCfg, ok := tailnetRuntimeConfigFromFeature(cfg.FeatureConfig.Tailscale, cwd); ok && tailnetCfg.ServeMonitor {
		tailnetNode = tailnetpkg.NewRuntimeNode(tailnetCfg)
		tailnetCtx, cancel := context.WithCancel(ctx)
		tailnetCancel = cancel
		defer tailnetCancel()
		defer func() {
			if err := tailnetNode.Close(); err != nil {
				logger.Default().Error("tailnet.monitor_close_failed", err)
			}
		}()
		go func() {
			if err := tailnetNode.Start(tailnetCtx); err != nil {
				logger.Default().Error("tailnet.monitor_start_failed", err, "hostname", tailnetCfg.Hostname)
				return
			}
			logger.Default().Info("tailnet.monitor_started", "hostname", tailnetCfg.Hostname, "state_dir", tailnetCfg.StateDir)
		}()
		tailnetShutdown = startTailnetMonitorServer(ctx, coord, func() tailnetpkg.Status {
			return tailnetNode.Status()
		}, func(ctx context.Context) (net.Listener, error) {
			return tailnetNode.ListenHTTP(ctx)
		}, os.Stdout)
		defer func() {
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = tailnetShutdown(shutdownCtx)
		}()
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if tailnetShutdown != nil {
			_ = tailnetShutdown(shutdownCtx)
		}
		if tailnetCancel != nil {
			tailnetCancel()
		}
		_ = httpServer.Shutdown(shutdownCtx)
	}()
	fmt.Printf("TasteCode runtime monitor\n  URL http://%s/admin/monitor\n", addr)
	if action.RetentionDays > 0 {
		_, _ = store.CleanupBefore(time.Now().UTC().Add(-time.Duration(action.RetentionDays) * 24 * time.Hour))
	}
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

func startTailnetMonitorServer(ctx context.Context, handler http.Handler, status func() tailnetpkg.Status, listen func(context.Context) (net.Listener, error), out io.Writer) func(context.Context) error {
	if handler == nil || listen == nil {
		return nil
	}
	var mu sync.Mutex
	var srv *http.Server
	var listener net.Listener
	go func() {
		ln, err := listen(ctx)
		if err != nil {
			if ctx.Err() == nil {
				logger.Default().Error("tailnet.monitor_listen_failed", err)
				if out != nil {
					fmt.Fprintf(out, "  Tailnet monitor unavailable: %v\n", err)
				}
			}
			return
		}
		if ctx.Err() != nil {
			_ = ln.Close()
			return
		}
		server := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second}
		mu.Lock()
		listener = ln
		srv = server
		mu.Unlock()
		if out != nil && status != nil {
			if current := status(); strings.TrimSpace(current.RemoteURL) != "" {
				fmt.Fprintf(out, "  Tailnet monitor URL %s/admin/monitor\n", strings.TrimRight(current.RemoteURL, "/"))
			}
		}
		if err := server.Serve(ln); err != nil && err != http.ErrServerClosed {
			logger.Default().Error("tailnet.monitor_server_failed", err)
		}
	}()
	return func(shutdownCtx context.Context) error {
		mu.Lock()
		localServer := srv
		localListener := listener
		mu.Unlock()
		if localServer != nil {
			return localServer.Shutdown(shutdownCtx)
		}
		if localListener != nil {
			return localListener.Close()
		}
		return nil
	}
}

func monitorAgentConfigFromFeature(feature config.RuntimeFeatureConfig, cwd, provider, model string) (monitorpkg.AgentConfig, bool) {
	mon := feature.Monitor
	if !mon.Enabled || strings.TrimSpace(mon.CoordinatorURL) == "" || strings.TrimSpace(mon.Token) == "" {
		return monitorpkg.AgentConfig{}, false
	}
	interval := time.Duration(mon.SnapshotIntervalMS) * time.Millisecond
	if interval <= 0 {
		interval = 5 * time.Second
	}
	version := strings.TrimSpace(os.Getenv("TASTECODE_VERSION"))
	if version == "" {
		version = "0.1.0"
	}
	return monitorpkg.AgentConfig{
		CoordinatorURL:   strings.TrimSpace(mon.CoordinatorURL),
		Token:            mon.Token,
		RuntimeID:        mon.RuntimeID,
		Name:             mon.Name,
		Version:          version,
		Workspace:        cwd,
		Labels:           mon.Labels,
		Provider:         provider,
		Model:            model,
		SnapshotInterval: interval,
		QueueSize:        mon.QueueSize,
	}, true
}

func runtimePprofTokenFromFeature(feature config.RuntimeFeatureConfig) string {
	mon := feature.Monitor
	if !mon.Enabled {
		return ""
	}
	return strings.TrimSpace(mon.Token)
}

func tailnetRuntimeConfigFromFeature(tailnet config.TailscaleConfig, cwd string) (tailnetpkg.RuntimeConfig, bool) {
	if !tailnet.Enabled {
		return tailnetpkg.RuntimeConfig{}, false
	}
	hostname := strings.TrimSpace(tailnet.Hostname)
	if hostname == "" {
		hostname = defaultTailnetHostname()
	}
	stateDir := strings.TrimSpace(tailnet.StateDir)
	if stateDir == "" {
		stateDir = filepath.Join(cwd, ".tastecode", "tailscale", hostname)
	}
	listenPort := tailnet.ListenPort
	if tailnet.AllowFunnel && listenPort == config.DefaultTailscaleListenPort {
		listenPort = tailnetpkg.DefaultFunnelPort
	}
	return tailnetpkg.RuntimeConfig{
		Enabled:         true,
		Hostname:        hostname,
		StateDir:        stateDir,
		AuthKey:         tailnet.AuthKey,
		ClientID:        tailnet.ClientID,
		ClientSecret:    tailnet.ClientSecret,
		Ephemeral:       tailnet.Ephemeral,
		Tags:            append([]string{}, tailnet.Tags...),
		ServeRuntimeAPI: tailnet.ServeRuntimeAPI,
		ServeMonitor:    tailnet.ServeMonitor,
		ListenPort:      listenPort,
		AllowFunnel:     tailnet.AllowFunnel,
	}, true
}

func tailnetAdminConfigFromFeature(tailnet config.TailscaleConfig) (tailnetpkg.AdminConfig, bool) {
	admin := tailnet.AdminAPI
	if !admin.Enabled {
		return tailnetpkg.AdminConfig{}, false
	}
	return tailnetpkg.AdminConfig{
		Enabled:           true,
		Tailnet:           admin.Tailnet,
		OAuthClientID:     admin.OAuthClientID,
		OAuthClientSecret: admin.OAuthClientSecret,
		APIKey:            admin.APIKey,
		Scopes:            append([]string{}, admin.Scopes...),
	}, true
}

func defaultTailnetHostname() string {
	host, err := os.Hostname()
	if err != nil || strings.TrimSpace(host) == "" {
		host = "runtime"
	}
	return "tastecode-" + sanitizeTailnetHostname(host)
}

func sanitizeTailnetHostname(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var b strings.Builder
	lastDash := false
	for _, r := range value {
		valid := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
		if valid {
			b.WriteRune(r)
			lastDash = false
			continue
		}
		if !lastDash && b.Len() > 0 {
			b.WriteByte('-')
			lastDash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "runtime"
	}
	if len(out) > 50 {
		out = strings.Trim(out[:50], "-")
	}
	return out
}

func newGatewaySuperpowerService(repo gatewaypkg.Repository, audit *gatewaypkg.AuditService, clock gatewaypkg.Clock) *gatewaypkg.SuperpowerService {
	return gatewaypkg.NewSuperpowerService(repo, gatewaypkg.NewBundledSuperpowerCatalog(), audit, clock)
}

func runDoctor(sessionID, agentMode, fixMode string, format cli.OutputFormat) {
	runDoctorWithReport(sessionID, agentMode, fixMode, "", format)
}

func runDoctorWithReport(sessionID, agentMode, fixMode, reportMode string, format cli.OutputFormat) {
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "working directory error: %v\n", err)
		return
	}
	sessionID = strings.TrimSpace(sessionID)
	agentMode = strings.ToLower(strings.TrimSpace(agentMode))
	fixMode = strings.ToLower(strings.TrimSpace(fixMode))
	reportMode = strings.ToLower(strings.TrimSpace(reportMode))
	if reportMode != "" {
		if reportMode != "all" {
			if format == cli.OutputJSON {
				_ = json.NewEncoder(os.Stdout).Encode(map[string]any{
					"kind":  "diagnostics_report",
					"error": fmt.Sprintf("unsupported report mode %q", reportMode),
				})
				return
			}
			fmt.Printf("Unsupported doctor report mode %q\n", reportMode)
			return
		}
		report, err := buildDiagnosticsReport(cwd)
		if format == cli.OutputJSON {
			if err != nil {
				payload := map[string]any{
					"kind":              "diagnostics_report",
					"diagnostics_roots": diagnosticsRoots(cwd),
					"error":             err.Error(),
				}
				_ = json.NewEncoder(os.Stdout).Encode(payload)
				return
			}
			_ = json.NewEncoder(os.Stdout).Encode(report)
			return
		}
		if err != nil {
			fmt.Printf("Could not build diagnostics report: %v\n", err)
			return
		}
		printDiagnosticsReport(report)
		return
	}
	if sessionID == "" {
		if agentMode == "auto" || agentMode == "allow" || fixMode == "auto" || fixMode == "allow" {
			autoMode := agentMode == "auto" || fixMode == "auto"
			if autoMode {
				if candidate, ok := selectAutoDiagnosticSession(cwd); ok {
					sessionID = candidate.id
				}
			}
			sessions, err := availableDiagnosticSessions(cwd)
			if err != nil {
				if format == cli.OutputJSON {
					_ = json.NewEncoder(os.Stdout).Encode(map[string]any{"kind": "diagnostics_sessions", "sessions": sessions, "error": err.Error()})
					return
				}
				fmt.Printf("Could not list diagnostics: %v\n", err)
				return
			}
			if sessionID != "" {
				// Selected by auto mode.
			} else if len(sessions) == 1 {
				sessionID = sessions[0]
			} else {
				printAvailableDiagnosticSessions(cwd, format)
				if format != cli.OutputJSON && len(sessions) > 1 {
					fmt.Println("Choose a session id before running doctor with --agent, or keep only one actionable issue session.")
				}
				return
			}
		} else {
			runLocalDoctorWithDiagnosticSessions(cwd, format)
			return
		}
	}
	summary, issuesPath, err := loadDiagnosticsSummary(cwd, sessionID)
	if err != nil {
		if format == cli.OutputJSON {
			_ = json.NewEncoder(os.Stdout).Encode(map[string]any{
				"kind":       "diagnostics_missing",
				"session_id": sessionID,
				"path":       issuesPath,
				"error":      err.Error(),
			})
			return
		}
		fmt.Printf("No diagnostics found for session %s\n", sessionID)
		fmt.Printf("Expected: %s\n", issuesPath)
		fmt.Println("Run `tastecode doctor` to list sessions with doctor diagnostics.")
		return
	}
	ensureDiagnosticsBugReport(summary, issuesPath)
	if fixMode == "allow" || fixMode == "auto" {
		fix, err := startDiagnosticsFixAgent(cwd, summary, issuesPath)
		if format == cli.OutputJSON {
			payload := map[string]any{"kind": "diagnostics_fix", "summary": summary, "fix_status": fix}
			if err != nil {
				payload["error"] = err.Error()
			}
			_ = json.NewEncoder(os.Stdout).Encode(payload)
			return
		}
		printDiagnosticsSummary(summary, issuesPath)
		fmt.Println()
		printDiagnosticsFixStatus(fix, err)
		return
	}
	if agentMode == "allow" || agentMode == "auto" {
		agent, err := startDiagnosticsPlanningAgent(cwd, summary, issuesPath)
		if format == cli.OutputJSON {
			payload := map[string]any{"kind": "diagnostics_agent", "summary": summary}
			if agent != nil {
				payload["agent"] = agent
			}
			if err != nil {
				payload["error"] = err.Error()
			}
			_ = json.NewEncoder(os.Stdout).Encode(payload)
			return
		}
		printDiagnosticsSummary(summary, issuesPath)
		fmt.Println()
		if err != nil {
			fmt.Printf("Diagnostics planning agent failed to start: %v\n", err)
			return
		}
		fmt.Println("Diagnostics planning agent started")
		fmt.Printf("  Agent ID       %s\n", agent.AgentID)
		fmt.Printf("  Status         %s\n", agent.Status)
		fmt.Printf("  Manifest       %s\n", agent.ManifestFile)
		fmt.Printf("  Plan output    %s\n", agent.OutputFile)
		return
	}
	if format == cli.OutputJSON {
		_ = json.NewEncoder(os.Stdout).Encode(summary)
		return
	}
	printDiagnosticsSummary(summary, issuesPath)
}

type diagnosticsFixStatus struct {
	Kind        string                `json:"kind"`
	SessionID   string                `json:"session_id"`
	Status      string                `json:"status"`
	FixedIssue  string                `json:"fixed_issue,omitempty"`
	FixedIssues []string              `json:"fixed_issues,omitempty"`
	Agent       *toolspkg.AgentOutput `json:"agent,omitempty"`
	Error       string                `json:"error,omitempty"`
	UpdatedAt   string                `json:"updated_at"`
	IssuesPath  string                `json:"issues_path"`
	StatusPath  string                `json:"status_path"`
}

type diagnosticsReport struct {
	Kind             string                     `json:"kind"`
	DiagnosticsRoots []string                   `json:"diagnostics_roots"`
	SessionCount     int                        `json:"session_count"`
	TotalEvents      int                        `json:"total_events"`
	IssueCount       int                        `json:"issue_count"`
	Sessions         []diagnosticsReportSession `json:"sessions"`
}

type diagnosticsReportSession struct {
	SessionID  string                                 `json:"session_id"`
	Root       string                                 `json:"root"`
	IssuesPath string                                 `json:"issues_path"`
	ReportPath string                                 `json:"report_path,omitempty"`
	Summary    runtimepkg.ToolErrorDiagnosticsSummary `json:"summary"`
}

func startDiagnosticsFixAgent(cwd string, summary runtimepkg.ToolErrorDiagnosticsSummary, issuesPath string) (diagnosticsFixStatus, error) {
	status := diagnosticsFixStatus{
		Kind:       "diagnostics_fix_status",
		SessionID:  summary.SessionID,
		Status:     "starting",
		UpdatedAt:  time.Now().UTC().Format(time.RFC3339Nano),
		IssuesPath: issuesPath,
		StatusPath: filepath.Join(filepath.Dir(issuesPath), "fix_status.json"),
	}
	status.FixedIssues = diagnosticsFixedIssueLabels(summary)
	if len(status.FixedIssues) > 0 {
		status.FixedIssue = status.FixedIssues[0]
	}
	agent, err := startDiagnosticsAgent(cwd, "diagnostics-fix", "implement", "Attempt to fix TasteCode tool diagnostics and report exactly what issue was fixed", buildDiagnosticsFixPrompt(summary, issuesPath))
	status.Agent = agent
	if err != nil {
		status.Status = "failed"
		status.Error = err.Error()
	} else {
		status.Status = "fix_started"
	}
	if writeErr := writeDiagnosticsFixStatus(status); writeErr != nil && err == nil {
		status.Status = "failed"
		status.Error = writeErr.Error()
		err = writeErr
	}
	return status, err
}

func writeDiagnosticsFixStatus(status diagnosticsFixStatus) error {
	if status.StatusPath == "" {
		return fmt.Errorf("doctor fix status path is empty")
	}
	if err := os.MkdirAll(filepath.Dir(status.StatusPath), 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(status, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(status.StatusPath, append(data, '\n'), 0644)
}

func readDiagnosticsFixStatus(issuesPath string) (diagnosticsFixStatus, bool) {
	statusPath := filepath.Join(filepath.Dir(issuesPath), "fix_status.json")
	data, err := os.ReadFile(statusPath)
	if err != nil {
		return diagnosticsFixStatus{}, false
	}
	var status diagnosticsFixStatus
	if err := json.Unmarshal(data, &status); err != nil {
		return diagnosticsFixStatus{}, false
	}
	if status.StatusPath == "" {
		status.StatusPath = statusPath
	}
	return status, true
}

func diagnosticsFixedIssueLabels(summary runtimepkg.ToolErrorDiagnosticsSummary) []string {
	issues := append([]runtimepkg.ToolErrorDiagnosticIssue{}, summary.Issues...)
	sort.SliceStable(issues, func(i, j int) bool {
		if issues[i].Count == issues[j].Count {
			return issues[i].Fingerprint < issues[j].Fingerprint
		}
		return issues[i].Count > issues[j].Count
	})
	labels := make([]string, 0, len(issues))
	for _, issue := range issues {
		tool := firstNonEmptyString(issue.ToolName, issue.CanonicalToolName)
		if tool == "" {
			tool = "tool"
		}
		label := fmt.Sprintf("%s: %s", tool, issue.Fingerprint)
		if issue.LatestError != "" {
			label = fmt.Sprintf("%s (%s)", label, issue.LatestError)
		}
		labels = append(labels, label)
	}
	return labels
}

func printDiagnosticsFixStatus(status diagnosticsFixStatus, err error) {
	fmt.Println("Doctor auto-fix")
	if err != nil {
		fmt.Printf("  Status         failed\n")
		fmt.Printf("  Error          %v\n", err)
		if status.StatusPath != "" {
			fmt.Printf("  Status file    %s\n", status.StatusPath)
		}
		return
	}
	fmt.Printf("  Status         %s\n", status.Status)
	if status.FixedIssue != "" {
		fmt.Printf("  Fixed issue    %s\n", status.FixedIssue)
	}
	if status.Agent != nil {
		fmt.Printf("  Agent ID       %s\n", status.Agent.AgentID)
		fmt.Printf("  Agent status   %s\n", status.Agent.Status)
		fmt.Printf("  Output         %s\n", status.Agent.OutputFile)
	}
	fmt.Printf("  Status file    %s\n", status.StatusPath)
}

func startDiagnosticsPlanningAgent(cwd string, summary runtimepkg.ToolErrorDiagnosticsSummary, issuesPath string) (*toolspkg.AgentOutput, error) {
	return startDiagnosticsAgent(cwd, "diagnostics-plan", "plan", "Analyze TasteCode tool diagnostics and write a fix plan", buildDiagnosticsPlanningPrompt(summary, issuesPath))
}

func startDiagnosticsAgent(cwd, name, responsibility, description, prompt string) (*toolspkg.AgentOutput, error) {
	subagentType := "Plan"
	if responsibility == "implement" {
		subagentType = "Implement"
	}
	privacy := "allow_cloud"
	workspaceDir := cwd
	isolateWorkspace := false
	store := toolspkg.NewAgentStore(filepath.Join(cwd, ".tastecode", "agents"))
	return store.ExecuteAgent(toolspkg.AgentInput{
		Description:      description,
		Prompt:           prompt,
		SubagentType:     &subagentType,
		Name:             &name,
		Responsibility:   &responsibility,
		Privacy:          &privacy,
		WorkspaceDir:     &workspaceDir,
		IsolateWorkspace: &isolateWorkspace,
	})
}

func buildDiagnosticsPlanningPrompt(summary runtimepkg.ToolErrorDiagnosticsSummary, issuesPath string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Analyze TasteCode tool error diagnostics and write a concrete plan to fix the issue.\n\n")
	fmt.Fprintf(&b, "Session: %s\n", summary.SessionID)
	if summary.WorkspaceRoot != "" {
		fmt.Fprintf(&b, "Workspace: %s\n", summary.WorkspaceRoot)
	}
	fmt.Fprintf(&b, "Issues file: %s\n", issuesPath)
	fmt.Fprintf(&b, "Raw events: %s\n", filepath.Join(filepath.Dir(issuesPath), "events.jsonl"))
	fmt.Fprintf(&b, "Total events: %d\nIssue count: %d\n\n", summary.TotalEvents, summary.IssueCount)
	if len(summary.Issues) == 0 {
		b.WriteString("No grouped issues are present. Inspect the diagnostics files and explain whether this is expected.\n")
	} else {
		b.WriteString("Grouped issues:\n")
		for i, issue := range summary.Issues {
			fmt.Fprintf(&b, "%d. fingerprint=%s tool=%s count=%d latest_error=%q normalized=%q\n",
				i+1,
				issue.Fingerprint,
				firstNonEmptyString(issue.ToolName, issue.CanonicalToolName),
				issue.Count,
				issue.LatestError,
				issue.NormalizedError,
			)
		}
	}
	b.WriteString("\nDeliverables:\n")
	b.WriteString("- Identify the most likely root cause from the grouped diagnostics.\n")
	b.WriteString("- Name the files or commands that should be inspected next.\n")
	b.WriteString("- Write a step-by-step fix plan with verification commands.\n")
	b.WriteString("- Do not modify files; this agent should only produce a plan.\n")
	return b.String()
}

func buildDiagnosticsFixPrompt(summary runtimepkg.ToolErrorDiagnosticsSummary, issuesPath string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Auto-fix TasteCode tool error diagnostics when a safe local fix is possible.\n\n")
	fmt.Fprintf(&b, "Session: %s\n", summary.SessionID)
	if summary.WorkspaceRoot != "" {
		fmt.Fprintf(&b, "Workspace: %s\n", summary.WorkspaceRoot)
	}
	fmt.Fprintf(&b, "Issues file: %s\n", issuesPath)
	fmt.Fprintf(&b, "Status file to update: %s\n", filepath.Join(filepath.Dir(issuesPath), "fix_status.json"))
	fmt.Fprintf(&b, "Raw events: %s\n", filepath.Join(filepath.Dir(issuesPath), "events.jsonl"))
	fmt.Fprintf(&b, "Total events: %d\nIssue count: %d\n\n", summary.TotalEvents, summary.IssueCount)
	for i, issue := range summary.Issues {
		fmt.Fprintf(&b, "%d. fingerprint=%s tool=%s count=%d latest_error=%q normalized=%q\n", i+1, issue.Fingerprint, firstNonEmptyString(issue.ToolName, issue.CanonicalToolName), issue.Count, issue.LatestError, issue.NormalizedError)
	}
	b.WriteString("\nInstructions:\n")
	b.WriteString("- Inspect the diagnostics files and repository.\n")
	b.WriteString("- Apply only safe, local, targeted fixes for the reported issue.\n")
	b.WriteString("- If the issue is user command failure/no-op or cannot be safely fixed, do not change code; explain why.\n")
	b.WriteString("- Update the doctor status file with what issue was fixed, files changed, verification run, and remaining work.\n")
	b.WriteString("- Re-run relevant tests or commands when practical.\n")
	return b.String()
}

type diagnosticSessionCandidate struct {
	id      string
	path    string
	root    string
	modTime time.Time
}

func diagnosticsRoots(cwd string) []string {
	var roots []string
	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		roots = append(roots, filepath.Join(home, ".tastecode", "doctor"))
	}
	if strings.TrimSpace(cwd) != "" {
		roots = append(roots,
			filepath.Join(cwd, ".tastecode", "diagnostics"),
			filepath.Join(cwd, ".tastecode", "doctor"),
		)
	}
	return dedupeCleanPaths(roots)
}

func diagnosticsRoot(cwd string) string {
	roots := diagnosticsRoots(cwd)
	if len(roots) > 0 {
		return roots[0]
	}
	return filepath.Join(cwd, ".tastecode", "doctor")
}

func dedupeCleanPaths(paths []string) []string {
	seen := map[string]bool{}
	var deduped []string
	for _, path := range paths {
		path = strings.TrimSpace(path)
		if path == "" {
			continue
		}
		cleaned := filepath.Clean(path)
		key := cleaned
		if resolved, err := filepath.EvalSymlinks(cleaned); err == nil && strings.TrimSpace(resolved) != "" {
			key = filepath.Clean(resolved)
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		deduped = append(deduped, cleaned)
	}
	return deduped
}

func diagnosticIssuePaths(cwd, sessionID string) []string {
	roots := diagnosticsRoots(cwd)
	paths := make([]string, 0, len(roots))
	for _, root := range roots {
		paths = append(paths, filepath.Join(root, sessionID, "issues.json"))
	}
	return paths
}

func loadDiagnosticsSummary(cwd, sessionID string) (runtimepkg.ToolErrorDiagnosticsSummary, string, error) {
	paths := diagnosticIssuePaths(cwd, sessionID)
	if len(paths) == 0 {
		paths = []string{filepath.Join(diagnosticsRoot(cwd), sessionID, "issues.json")}
	}
	var missing []string
	for _, issuesPath := range paths {
		summary, err := readDiagnosticsSummaryFile(issuesPath)
		if err == nil {
			if strings.TrimSpace(summary.SessionID) == "" {
				summary.SessionID = sessionID
			}
			return summary, issuesPath, nil
		}
		if !os.IsNotExist(err) {
			return runtimepkg.ToolErrorDiagnosticsSummary{}, issuesPath, err
		}
		missing = append(missing, issuesPath)
	}
	return runtimepkg.ToolErrorDiagnosticsSummary{}, strings.Join(missing, " or "), os.ErrNotExist
}

func readDiagnosticsSummaryFile(issuesPath string) (runtimepkg.ToolErrorDiagnosticsSummary, error) {
	data, err := os.ReadFile(issuesPath)
	if err != nil {
		return runtimepkg.ToolErrorDiagnosticsSummary{}, err
	}
	var summary runtimepkg.ToolErrorDiagnosticsSummary
	if err := json.Unmarshal(data, &summary); err != nil {
		return runtimepkg.ToolErrorDiagnosticsSummary{}, err
	}
	return summary, nil
}

func availableDiagnosticSessions(cwd string) ([]string, error) {
	candidates, err := availableDiagnosticSessionCandidates(cwd)
	sessions := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		sessions = append(sessions, candidate.id)
	}
	return sessions, err
}

func availableDiagnosticSessionCandidates(cwd string) ([]diagnosticSessionCandidate, error) {
	return diagnosticSessionCandidates(cwd, true)
}

func allDiagnosticSessionCandidates(cwd string) ([]diagnosticSessionCandidate, error) {
	return diagnosticSessionCandidates(cwd, false)
}

func diagnosticSessionCandidates(cwd string, dedupe bool) ([]diagnosticSessionCandidate, error) {
	roots := diagnosticsRoots(cwd)
	var candidates []diagnosticSessionCandidate
	var firstErr error
	for _, root := range roots {
		entries, err := os.ReadDir(root)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			issuesPath := filepath.Join(root, entry.Name(), "issues.json")
			info, err := os.Stat(issuesPath)
			if err != nil {
				continue
			}
			candidates = append(candidates, diagnosticSessionCandidate{id: entry.Name(), path: issuesPath, root: root, modTime: info.ModTime()})
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].modTime.Equal(candidates[j].modTime) {
			if candidates[i].id == candidates[j].id {
				return candidates[i].root < candidates[j].root
			}
			return candidates[i].id < candidates[j].id
		}
		return candidates[i].modTime.After(candidates[j].modTime)
	})
	if !dedupe {
		if firstErr != nil && len(candidates) == 0 {
			return nil, firstErr
		}
		return candidates, nil
	}
	seen := map[string]bool{}
	deduped := candidates[:0]
	for _, candidate := range candidates {
		if seen[candidate.id] {
			continue
		}
		seen[candidate.id] = true
		deduped = append(deduped, candidate)
	}
	if firstErr != nil && len(deduped) == 0 {
		return nil, firstErr
	}
	return deduped, nil
}

func selectAutoDiagnosticSession(cwd string) (diagnosticSessionCandidate, bool) {
	candidates, err := availableDiagnosticSessionCandidates(cwd)
	if err != nil || len(candidates) == 0 {
		return diagnosticSessionCandidate{}, false
	}
	actionable := make([]diagnosticSessionCandidate, 0, len(candidates))
	for _, candidate := range candidates {
		summary, err := readDiagnosticsSummaryFile(candidate.path)
		if err != nil {
			continue
		}
		if summary.IssueCount > 0 || len(summary.Issues) > 0 {
			actionable = append(actionable, candidate)
		}
	}
	if len(actionable) == 0 {
		return diagnosticSessionCandidate{}, false
	}
	sort.SliceStable(actionable, func(i, j int) bool {
		iPriority := diagnosticRootPriority(cwd, actionable[i].root)
		jPriority := diagnosticRootPriority(cwd, actionable[j].root)
		if iPriority != jPriority {
			return iPriority < jPriority
		}
		if actionable[i].modTime.Equal(actionable[j].modTime) {
			return actionable[i].id < actionable[j].id
		}
		return actionable[i].modTime.After(actionable[j].modTime)
	})
	return actionable[0], true
}

func diagnosticRootPriority(cwd, root string) int {
	cwd = filepath.Clean(strings.TrimSpace(cwd))
	root = filepath.Clean(strings.TrimSpace(root))
	if cwd != "" {
		switch root {
		case filepath.Join(cwd, ".tastecode", "diagnostics"):
			return 0
		case filepath.Join(cwd, ".tastecode", "doctor"):
			return 1
		}
	}
	return 2
}

func diagnosticsRootsLabel(cwd string) string {
	roots := diagnosticsRoots(cwd)
	if len(roots) == 0 {
		return diagnosticsRoot(cwd)
	}
	return strings.Join(roots, ", ")
}

func ensureDiagnosticsBugReport(summary runtimepkg.ToolErrorDiagnosticsSummary, issuesPath string) string {
	if strings.TrimSpace(issuesPath) == "" || strings.Contains(issuesPath, " or ") {
		return ""
	}
	reportPath := filepath.Join(filepath.Dir(issuesPath), "BUG_REPORT.md")
	_ = runtimepkg.WriteToolErrorDiagnosticsBugReport(reportPath, summary, issuesPath, filepath.Join(filepath.Dir(issuesPath), "events.jsonl"))
	return reportPath
}

func buildDiagnosticsReport(cwd string) (diagnosticsReport, error) {
	report := diagnosticsReport{
		Kind:             "diagnostics_report",
		DiagnosticsRoots: diagnosticsRoots(cwd),
	}
	candidates, err := allDiagnosticSessionCandidates(cwd)
	if err != nil {
		return report, err
	}
	for _, candidate := range candidates {
		summary, err := readDiagnosticsSummaryFile(candidate.path)
		if err != nil {
			return report, fmt.Errorf("read diagnostics summary %s: %w", candidate.path, err)
		}
		if strings.TrimSpace(summary.SessionID) == "" {
			summary.SessionID = candidate.id
		}
		issueCount := diagnosticsSummaryIssueCount(summary)
		reportPath := ensureDiagnosticsBugReport(summary, candidate.path)
		report.Sessions = append(report.Sessions, diagnosticsReportSession{
			SessionID:  summary.SessionID,
			Root:       candidate.root,
			IssuesPath: candidate.path,
			ReportPath: reportPath,
			Summary:    summary,
		})
		report.TotalEvents += summary.TotalEvents
		report.IssueCount += issueCount
	}
	report.SessionCount = len(report.Sessions)
	return report, nil
}

func diagnosticsSummaryIssueCount(summary runtimepkg.ToolErrorDiagnosticsSummary) int {
	if summary.IssueCount > 0 {
		return summary.IssueCount
	}
	return len(summary.Issues)
}

func printAvailableDiagnosticSessions(cwd string, format cli.OutputFormat) {
	sessions, err := availableDiagnosticSessions(cwd)
	if format == cli.OutputJSON {
		payload := map[string]any{"kind": "diagnostics_sessions", "sessions": sessions, "diagnostics_roots": diagnosticsRoots(cwd)}
		if err != nil {
			payload["error"] = err.Error()
		}
		_ = json.NewEncoder(os.Stdout).Encode(payload)
		return
	}
	fmt.Println("Tool Error Diagnostics")
	if err != nil {
		fmt.Printf("Could not list diagnostics: %v\n", err)
		return
	}
	if len(sessions) == 0 {
		fmt.Printf("No doctor diagnostics sessions found under %s\n", diagnosticsRootsLabel(cwd))
		return
	}
	fmt.Printf("Roots: %s\n", diagnosticsRootsLabel(cwd))
	fmt.Println("Available sessions:")
	for _, sessionID := range sessions {
		fmt.Printf("  %s\n", sessionID)
	}
	fmt.Println("Run: tastecode doctor <session-id>")
}

func printDiagnosticsReport(report diagnosticsReport) {
	fmt.Println("Tool Error Diagnostics Report")
	fmt.Printf("Roots: %s\n", strings.Join(report.DiagnosticsRoots, ", "))
	fmt.Printf("Sessions: %d\n", report.SessionCount)
	fmt.Printf("Total events: %d\n", report.TotalEvents)
	fmt.Printf("Issues: %d\n", report.IssueCount)
	if len(report.Sessions) == 0 {
		fmt.Printf("No doctor diagnostics sessions found under %s\n", strings.Join(report.DiagnosticsRoots, ", "))
		return
	}
	for _, session := range report.Sessions {
		summary := session.Summary
		fmt.Println()
		fmt.Printf("Session: %s\n", session.SessionID)
		if summary.WorkspaceRoot != "" {
			fmt.Printf("  Workspace: %s\n", summary.WorkspaceRoot)
		}
		if summary.UpdatedAt != "" {
			fmt.Printf("  Updated: %s\n", summary.UpdatedAt)
		}
		fmt.Printf("  Events: %d\n", summary.TotalEvents)
		fmt.Printf("  Issues: %d\n", diagnosticsSummaryIssueCount(summary))
		fmt.Printf("  Issues file: %s\n", session.IssuesPath)
		fmt.Printf("  Raw events: %s\n", filepath.Join(filepath.Dir(session.IssuesPath), "events.jsonl"))
		if session.ReportPath != "" {
			fmt.Printf("  Bug report: %s\n", session.ReportPath)
		}
		for i, issue := range summary.Issues {
			fmt.Printf("  %d. %s\n", i+1, issue.Fingerprint)
			fmt.Printf("     Tool: %s\n", firstNonEmptyString(issue.ToolName, issue.CanonicalToolName))
			fmt.Printf("     Count: %d\n", issue.Count)
			if issue.FirstSeen != "" || issue.LastSeen != "" {
				fmt.Printf("     Seen: %s -> %s\n", issue.FirstSeen, issue.LastSeen)
			}
			if issue.LatestError != "" {
				fmt.Printf("     Latest error: %s\n", issue.LatestError)
			}
			if issue.NormalizedError != "" {
				fmt.Printf("     Normalized: %s\n", issue.NormalizedError)
			}
		}
	}
}

func printDiagnosticsSummary(summary runtimepkg.ToolErrorDiagnosticsSummary, issuesPath string) {
	fmt.Println("Tool Error Diagnostics")
	fmt.Printf("Session: %s\n", summary.SessionID)
	if summary.WorkspaceRoot != "" {
		fmt.Printf("Workspace: %s\n", summary.WorkspaceRoot)
	}
	if summary.UpdatedAt != "" {
		fmt.Printf("Updated: %s\n", summary.UpdatedAt)
	}
	fmt.Printf("Total events: %d\n", summary.TotalEvents)
	fmt.Printf("Issues: %d\n", summary.IssueCount)
	fmt.Printf("Issues file: %s\n", issuesPath)
	fmt.Printf("Raw events: %s\n", filepath.Join(filepath.Dir(issuesPath), "events.jsonl"))
	if reportPath := ensureDiagnosticsBugReport(summary, issuesPath); reportPath != "" {
		fmt.Printf("Bug report: %s\n", reportPath)
	}
	if status, ok := readDiagnosticsFixStatus(issuesPath); ok {
		fmt.Printf("Fix status: %s\n", status.Status)
		if status.FixedIssue != "" {
			fmt.Printf("Fixed issue: %s\n", status.FixedIssue)
		}
		fmt.Printf("Fix status file: %s\n", status.StatusPath)
	}
	if len(summary.Issues) == 0 {
		return
	}
	fmt.Println()
	for i, issue := range summary.Issues {
		fmt.Printf("%d. %s\n", i+1, issue.Fingerprint)
		fmt.Printf("   Tool: %s\n", firstNonEmptyString(issue.ToolName, issue.CanonicalToolName))
		fmt.Printf("   Count: %d\n", issue.Count)
		if issue.FirstSeen != "" || issue.LastSeen != "" {
			fmt.Printf("   Seen: %s -> %s\n", issue.FirstSeen, issue.LastSeen)
		}
		if issue.LatestError != "" {
			fmt.Printf("   Latest error: %s\n", issue.LatestError)
		}
		if issue.NormalizedError != "" {
			fmt.Printf("   Normalized: %s\n", issue.NormalizedError)
		}
	}
}

func runSkillsCommand(args string, format cli.OutputFormat) error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	output, err := skillspkg.ExecuteCommand(args, cwd)
	if err != nil {
		return err
	}
	if format == cli.OutputJSON {
		rendered, err := skillspkg.RenderJSON(output)
		if err != nil {
			return err
		}
		fmt.Println(rendered)
		return nil
	}
	fmt.Println(skillspkg.RenderText(output))
	return nil
}

func printVersion(format cli.OutputFormat) {
	if format == cli.OutputJSON {
		fmt.Printf(`{"kind":"version","message":"tastecode-go 0.1.0","version":"0.1.0"}` + "\n")
	} else {
		fmt.Println("tastecode-go 0.1.0")
	}
}

func printStatus(model string, mode config.PermissionMode, format cli.OutputFormat) {
	if format == cli.OutputJSON {
		fmt.Printf(`{"kind":"status","model":%s,"permission_mode":"%s"}`+"\n",
			jsonString(model), mode.String())
	} else {
		fmt.Printf("Status\n  Model            %s\n  Permission mode  %s\n", model, mode.String())
	}
}

func printSandboxStatus(format cli.OutputFormat) {
	status, err := currentSandboxStatus()
	if err != nil {
		if format == cli.OutputJSON {
			fmt.Printf(`{"kind":"sandbox","error":%s}`+"\n", jsonString(err.Error()))
		} else {
			fmt.Printf("Sandbox\n  Error            %s\n", err)
		}
		return
	}
	output := sandboxStatusOutputFromTools(status)
	if format == cli.OutputJSON {
		data, err := json.Marshal(output)
		if err != nil {
			fmt.Printf(`{"kind":"sandbox","error":%s}`+"\n", jsonString(err.Error()))
			return
		}
		fmt.Println(string(data))
	} else {
		fmt.Printf("Sandbox\n")
		fmt.Printf("  Enabled          %t\n", output.Enabled)
		fmt.Printf("  Active           %t\n", output.Active)
		fmt.Printf("  Supported        %t\n", output.Supported)
		fmt.Printf("  Namespace        requested=%t supported=%t active=%t\n", output.NamespaceRequested, output.NamespaceSupported, output.NamespaceActive)
		fmt.Printf("  Network          requested=%t supported=%t active=%t\n", output.NetworkRequested, output.NetworkSupported, output.NetworkActive)
		fmt.Printf("  Filesystem       mode=%s active=%t\n", output.FilesystemMode, output.FilesystemActive)
		if len(output.AllowedMounts) > 0 {
			fmt.Printf("  Allowed mounts   %s\n", strings.Join(output.AllowedMounts, ", "))
		}
		if output.InContainer {
			fmt.Printf("  Container        true (%s)\n", strings.Join(output.ContainerMarkers, ", "))
		} else {
			fmt.Printf("  Container        false\n")
		}
		if output.FallbackReason != "" {
			fmt.Printf("  Fallback         %s\n", output.FallbackReason)
		}
	}
}

type sandboxStatusOutput struct {
	Kind               string   `json:"kind"`
	Enabled            bool     `json:"enabled"`
	Active             bool     `json:"active"`
	Supported          bool     `json:"supported"`
	NamespaceRequested bool     `json:"namespace_requested"`
	NamespaceSupported bool     `json:"namespace_supported"`
	NamespaceActive    bool     `json:"namespace_active"`
	NetworkRequested   bool     `json:"network_requested"`
	NetworkSupported   bool     `json:"network_supported"`
	NetworkActive      bool     `json:"network_active"`
	FilesystemMode     string   `json:"filesystem_mode"`
	FilesystemActive   bool     `json:"filesystem_active"`
	AllowedMounts      []string `json:"allowed_mounts"`
	InContainer        bool     `json:"in_container"`
	ContainerMarkers   []string `json:"container_markers"`
	FallbackReason     string   `json:"fallback_reason,omitempty"`
}

func currentSandboxStatus() (toolspkg.SandboxStatus, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return toolspkg.SandboxStatus{}, err
	}
	cfg, err := config.LoadFromDir(cwd)
	if err != nil {
		return toolspkg.SandboxStatus{}, err
	}
	toolConfig := sandboxConfigFromFeature(cfg.FeatureConfig.Sandbox)
	return toolspkg.ResolveSandboxStatus(&toolConfig, cwd), nil
}

func sandboxConfigFromFeature(cfg config.SandboxConfig) toolspkg.SandboxConfig {
	var mode *toolspkg.FilesystemIsolationMode
	if cfg.FilesystemMode != nil {
		parsed := toolspkg.FilesystemIsolationModeFromString(*cfg.FilesystemMode)
		mode = &parsed
	}
	return toolspkg.SandboxConfig{
		Enabled:               cfg.Enabled,
		NamespaceRestrictions: cfg.NamespaceRestrictions,
		NetworkIsolation:      cfg.NetworkIsolation,
		FilesystemMode:        mode,
		AllowedMounts:         append([]string{}, cfg.AllowedMounts...),
	}
}

func sandboxStatusOutputFromTools(status toolspkg.SandboxStatus) sandboxStatusOutput {
	fallback := ""
	if status.FallbackReason != nil {
		fallback = *status.FallbackReason
	}
	return sandboxStatusOutput{
		Kind:               "sandbox",
		Enabled:            status.Enabled,
		Active:             status.Active,
		Supported:          status.Supported,
		NamespaceRequested: status.Requested.NamespaceRestrictions,
		NamespaceSupported: status.NamespaceSupported,
		NamespaceActive:    status.NamespaceActive,
		NetworkRequested:   status.Requested.NetworkIsolation,
		NetworkSupported:   status.NetworkSupported,
		NetworkActive:      status.NetworkActive,
		FilesystemMode:     status.FilesystemMode.AsStr(),
		FilesystemActive:   status.FilesystemActive,
		AllowedMounts:      append([]string{}, status.AllowedMounts...),
		InContainer:        status.InContainer,
		ContainerMarkers:   append([]string{}, status.ContainerMarkers...),
		FallbackReason:     fallback,
	}
}

func runLocalDoctor(format cli.OutputFormat) {
	checks := collectDoctorChecks()
	summary := summarizeDoctorChecks(checks)
	if format == cli.OutputJSON {
		payload := map[string]interface{}{
			"kind":    "doctor",
			"checks":  checks,
			"summary": summary,
		}
		data, err := json.Marshal(payload)
		if err != nil {
			fmt.Println(`{"kind":"doctor","checks":[],"summary":{"total":0,"ok":0,"warnings":0,"failures":1},"error":"marshal doctor output"}`)
			return
		}
		fmt.Println(string(data))
		return
	}

	fmt.Println("Doctor")
	fmt.Printf("  Summary          %d ok, %d warnings, %d failures\n", summary.OK, summary.Warnings, summary.Failures)
	fmt.Println("  Checks")
	for _, check := range checks {
		fmt.Printf("    %-8s %-22s %s\n", check.Status, check.Name, check.Message)
	}
}

func runLocalDoctorWithDiagnosticSessions(cwd string, format cli.OutputFormat) {
	checks := collectDoctorChecks()
	summary := summarizeDoctorChecks(checks)
	sessions, sessionsErr := availableDiagnosticSessions(cwd)
	if format == cli.OutputJSON {
		payload := map[string]interface{}{
			"kind":                "doctor",
			"checks":              checks,
			"summary":             summary,
			"diagnostic_sessions": sessions,
			"diagnostics_root":    diagnosticsRoot(cwd),
			"diagnostics_roots":   diagnosticsRoots(cwd),
		}
		if sessionsErr != nil {
			payload["diagnostic_sessions_error"] = sessionsErr.Error()
		}
		data, err := json.Marshal(payload)
		if err != nil {
			fmt.Println(`{"kind":"doctor","checks":[],"summary":{"total":0,"ok":0,"warnings":0,"failures":1},"error":"marshal doctor output"}`)
			return
		}
		fmt.Println(string(data))
		return
	}

	fmt.Println("Doctor")
	fmt.Printf("  Summary          %d ok, %d warnings, %d failures\n", summary.OK, summary.Warnings, summary.Failures)
	fmt.Println("  Checks")
	for _, check := range checks {
		fmt.Printf("    %-8s %-22s %s\n", check.Status, check.Name, check.Message)
	}
	fmt.Println()
	fmt.Println("Tool Error Diagnostics")
	if sessionsErr != nil {
		fmt.Printf("  Could not list diagnostics: %v\n", sessionsErr)
		return
	}
	if len(sessions) == 0 {
		fmt.Printf("  No doctor diagnostics sessions found under %s\n", diagnosticsRootsLabel(cwd))
		return
	}
	fmt.Printf("  Roots: %s\n", diagnosticsRootsLabel(cwd))
	fmt.Println("  Available sessions:")
	for _, sessionID := range sessions {
		fmt.Printf("    %s\n", sessionID)
	}
	fmt.Println("  Run: tastecode doctor <session-id>")
}

func runAuthCommand(args string, format cli.OutputFormat) error {
	command, tokenPath, manual, err := parseAuthCommandArgs(args)
	if err != nil {
		return err
	}
	switch command {
	case "status":
		status := api.CodexOAuthStatus(tokenPath)
		printCodexOAuthStatus(status, format)
		return nil
	case "refresh":
		status, err := api.RefreshCodexOAuthTokenFile(tokenPath)
		if err != nil {
			return err
		}
		printCodexOAuthStatus(status, format)
		return nil
	case "login":
		opts := api.CodexOAuthLoginOptions{
			TokenPath: tokenPath,
			OnAuthURL: func(authURL string) {
				if format == cli.OutputJSON {
					return
				}
				fmt.Println("OpenAI Codex OAuth")
				fmt.Printf("  Auth URL         %s\n", authURL)
				fmt.Println("  Callback         http://localhost:1455/auth/callback")
			},
			Prompt: func(prompt string) (string, error) {
				if format == cli.OutputJSON {
					fmt.Fprint(os.Stderr, prompt)
				} else {
					fmt.Print(prompt)
				}
				line, readErr := bufio.NewReader(os.Stdin).ReadString('\n')
				return strings.TrimSpace(line), readErr
			},
		}
		if !manual {
			opts.OpenURL = openBrowserURL
		} else {
			opts.ManualFallbackDelay = time.Nanosecond
		}
		result, err := api.LoginCodexOAuth(context.Background(), opts)
		if err != nil {
			return err
		}
		if format == cli.OutputJSON {
			payload := map[string]interface{}{
				"kind":      "auth",
				"provider":  "codex",
				"status":    "ok",
				"path":      result.TokenPath,
				"accountId": result.AccountID,
				"expiresAt": result.ExpiresAt,
			}
			data, marshalErr := json.Marshal(payload)
			if marshalErr != nil {
				return marshalErr
			}
			fmt.Println(string(data))
			return nil
		}
		fmt.Println("OpenAI Codex OAuth complete")
		fmt.Printf("  Account          %s\n", result.AccountID)
		fmt.Printf("  Saved            %s\n", result.TokenPath)
		if !result.ExpiresAt.IsZero() {
			fmt.Printf("  Expires          %s\n", result.ExpiresAt.Format(time.RFC3339))
		}
		return nil
	default:
		return fmt.Errorf("unknown auth command %q", command)
	}
}

func parseAuthCommandArgs(args string) (command string, tokenPath string, manual bool, err error) {
	command = "status"
	tokens := strings.Fields(args)
	for i := 0; i < len(tokens); i++ {
		token := tokens[i]
		switch token {
		case "codex", "chatgpt", "openai-codex", "openai_codex":
			continue
		case "status", "login", "refresh":
			command = token
		case "--manual":
			manual = true
		case "--token-path":
			if i+1 >= len(tokens) {
				return "", "", false, fmt.Errorf("--token-path requires a path")
			}
			tokenPath = tokens[i+1]
			i++
		default:
			if strings.HasPrefix(token, "--token-path=") {
				tokenPath = strings.TrimPrefix(token, "--token-path=")
				if tokenPath == "" {
					return "", "", false, fmt.Errorf("--token-path requires a path")
				}
				continue
			}
			if token == "--help" || token == "-h" || token == "help" {
				return "", "", false, fmt.Errorf("usage: tastecode auth [status|login|refresh] [--token-path PATH] [--manual]")
			}
			return "", "", false, fmt.Errorf("unknown auth argument %q", token)
		}
	}
	return command, tokenPath, manual, nil
}

func printCodexOAuthStatus(status api.CodexOAuthFileStatus, format cli.OutputFormat) {
	if format == cli.OutputJSON {
		payload := map[string]interface{}{
			"kind":     "auth",
			"provider": "codex",
			"status":   status,
		}
		data, err := json.Marshal(payload)
		if err != nil {
			fmt.Println(`{"kind":"auth","provider":"codex","error":"marshal status"}`)
			return
		}
		fmt.Println(string(data))
		return
	}
	fmt.Println("OpenAI Codex OAuth")
	fmt.Printf("  Path             %s\n", status.Path)
	fmt.Printf("  Exists           %t\n", status.Exists)
	fmt.Printf("  Valid            %t\n", status.Valid)
	fmt.Printf("  Refresh token    %t\n", status.HasRefreshToken)
	if status.AccountID != "" {
		fmt.Printf("  Account          %s\n", status.AccountID)
	}
	if !status.ExpiresAt.IsZero() {
		fmt.Printf("  Expires          %s\n", status.ExpiresAt.Format(time.RFC3339))
	}
}

func openBrowserURL(rawURL string) error {
	var cmd *exec.Cmd
	switch goruntime.GOOS {
	case "darwin":
		cmd = exec.Command("open", rawURL)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", rawURL)
	default:
		cmd = exec.Command("xdg-open", rawURL)
	}
	return cmd.Start()
}

func notifyMacOS(title, subtitle, message string) error {
	if goruntime.GOOS != "darwin" {
		return nil
	}
	message = strings.TrimSpace(message)
	if message == "" {
		return nil
	}
	args := []string{"-e", fmt.Sprintf("display notification %s with title %s", appleScriptQuote(message), appleScriptQuote(title))}
	if strings.TrimSpace(subtitle) != "" {
		args[1] += " subtitle " + appleScriptQuote(subtitle)
	}
	cmd := exec.Command("osascript", args...)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("macOS notification failed: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

func appleScriptQuote(value string) string {
	data, err := json.Marshal(value)
	if err != nil {
		return `""`
	}
	return string(data)
}

func startCloudflareQuickTunnel(ctx context.Context, localURL string, out *os.File) (string, func(), error) {
	if _, err := exec.LookPath("cloudflared"); err != nil {
		return "", nil, fmt.Errorf("cloudflared is not installed or not on PATH")
	}
	ctx, cancel := context.WithCancel(ctx)
	configFile, err := os.CreateTemp("", "tastecode-cloudflared-*.yml")
	if err != nil {
		cancel()
		return "", nil, err
	}
	configPath := configFile.Name()
	if _, err := fmt.Fprintf(configFile, "url: %s\n", localURL); err != nil {
		_ = configFile.Close()
		_ = os.Remove(configPath)
		cancel()
		return "", nil, err
	}
	if err := configFile.Close(); err != nil {
		_ = os.Remove(configPath)
		cancel()
		return "", nil, err
	}
	protocol := strings.TrimSpace(os.Getenv("TASTECODE_CLOUDFLARED_PROTOCOL"))
	if protocol == "" {
		protocol = "http2"
	}
	cmd := exec.CommandContext(ctx, "cloudflared", "tunnel", "--protocol", protocol, "--config", configPath, "--url", localURL)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = os.Remove(configPath)
		cancel()
		return "", nil, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		_ = os.Remove(configPath)
		cancel()
		return "", nil, err
	}
	if err := cmd.Start(); err != nil {
		_ = os.Remove(configPath)
		cancel()
		return "", nil, err
	}
	cleanup := func() {
		cancel()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		_ = os.Remove(configPath)
	}
	urlCh := make(chan string, 1)
	scanTunnelOutput := func(scanner *bufio.Scanner) {
		re := regexp.MustCompile(`https://[a-zA-Z0-9.-]+\.trycloudflare\.com`)
		for scanner.Scan() {
			line := scanner.Text()
			if out != nil {
				fmt.Fprintln(out, line)
			}
			if match := re.FindString(line); match != "" {
				select {
				case urlCh <- strings.TrimRight(match, "/"):
				default:
				}
			}
		}
	}
	go scanTunnelOutput(bufio.NewScanner(stdout))
	go scanTunnelOutput(bufio.NewScanner(stderr))

	select {
	case tunnelURL := <-urlCh:
		if out != nil {
			fmt.Fprintf(out, "Cloudflare tunnel URL %s\n", tunnelURL)
		}
		return tunnelURL, cleanup, nil
	case <-time.After(20 * time.Second):
		cleanup()
		return "", nil, fmt.Errorf("timed out waiting for cloudflared tunnel URL")
	case <-ctx.Done():
		cleanup()
		return "", nil, ctx.Err()
	}
}

type doctorCheck struct {
	Name    string `json:"name"`
	Status  string `json:"status"`
	Message string `json:"message"`
	Detail  string `json:"detail,omitempty"`
}

type doctorSummary struct {
	Total    int `json:"total"`
	OK       int `json:"ok"`
	Warnings int `json:"warnings"`
	Failures int `json:"failures"`
}

func collectDoctorChecks() []doctorCheck {
	var checks []doctorCheck
	cwd, err := os.Getwd()
	if err != nil {
		return append(checks, doctorCheck{Name: "cwd", Status: "failure", Message: "cannot read current working directory", Detail: err.Error()})
	}
	checks = append(checks, doctorCheck{Name: "cwd", Status: "ok", Message: cwd})

	cfg, err := config.LoadFromDir(cwd)
	if err != nil {
		checks = append(checks, doctorCheck{Name: "config", Status: "failure", Message: "configuration failed to load", Detail: err.Error()})
	} else {
		checks = append(checks, doctorCheck{Name: "config", Status: "ok", Message: fmt.Sprintf("%d config files loaded", len(cfg.LoadedEntries))})
		checks = append(checks, doctorProviderCheck(cfg))
		checks = append(checks, doctorMCPCommandChecks(cfg.FeatureConfig.Mcp)...)
	}

	if store, err := session.FromCwd(cwd); err != nil {
		checks = append(checks, doctorCheck{Name: "sessions", Status: "failure", Message: "session directory is not writable", Detail: err.Error()})
	} else {
		checks = append(checks, doctorCheck{Name: "sessions", Status: "ok", Message: store.SessionsDir()})
	}

	if path, err := exec.LookPath("git"); err != nil {
		checks = append(checks, doctorCheck{Name: "git", Status: "warning", Message: "git executable not found"})
	} else if out, err := exec.Command("git", "-C", cwd, "rev-parse", "--is-inside-work-tree").CombinedOutput(); err != nil {
		checks = append(checks, doctorCheck{Name: "git", Status: "warning", Message: "current directory is not a git worktree", Detail: strings.TrimSpace(string(out))})
	} else {
		checks = append(checks, doctorCheck{Name: "git", Status: "ok", Message: path})
	}

	if path, err := exec.LookPath("go"); err != nil {
		checks = append(checks, doctorCheck{Name: "go", Status: "warning", Message: "go executable not found"})
	} else if out, err := exec.Command(path, "version").CombinedOutput(); err != nil {
		checks = append(checks, doctorCheck{Name: "go", Status: "warning", Message: "go version failed", Detail: strings.TrimSpace(string(out))})
	} else {
		checks = append(checks, doctorCheck{Name: "go", Status: "ok", Message: strings.TrimSpace(string(out))})
	}
	checks = append(checks, doctorRuntimeCostCheck())

	return checks
}

func doctorRuntimeCostCheck() doctorCheck {
	var mem goruntime.MemStats
	goruntime.ReadMemStats(&mem)
	status := "ok"
	if mem.Sys > 1024*1024*1024 || goruntime.NumGoroutine() > 1000 {
		status = "warning"
	}
	return doctorCheck{
		Name:   "go-runtime-cost",
		Status: status,
		Message: fmt.Sprintf(
			"%s %s/%s cpus=%d goroutines=%d heap=%s reserved=%s gc=%d",
			goruntime.Version(),
			goruntime.GOOS,
			goruntime.GOARCH,
			goruntime.NumCPU(),
			goruntime.NumGoroutine(),
			formatDoctorBytes(mem.Alloc),
			formatDoctorBytes(mem.Sys),
			mem.NumGC,
		),
	}
}

func formatDoctorBytes(value uint64) string {
	const mib = 1024 * 1024
	if value < mib {
		return fmt.Sprintf("%dB", value)
	}
	return fmt.Sprintf("%.1fMiB", float64(value)/mib)
}

func doctorProviderCheck(cfg *config.RuntimeConfig) doctorCheck {
	provider := "anthropic"
	if cfg != nil && cfg.FeatureConfig.DefaultProvider != nil && strings.TrimSpace(*cfg.FeatureConfig.DefaultProvider) != "" {
		provider = strings.ToLower(strings.TrimSpace(*cfg.FeatureConfig.DefaultProvider))
	}
	envName := providerAPIKeyEnv(provider)
	if envName == "" {
		return doctorCheck{Name: "provider", Status: "warning", Message: fmt.Sprintf("unknown provider %q", provider)}
	}
	if strings.TrimSpace(os.Getenv(envName)) == "" {
		return doctorCheck{Name: "provider", Status: "warning", Message: fmt.Sprintf("%s is not set for provider %s", envName, provider)}
	}
	return doctorCheck{Name: "provider", Status: "ok", Message: fmt.Sprintf("%s configured for %s", envName, provider)}
}

func providerAPIKeyEnv(provider string) string {
	switch provider {
	case "anthropic":
		return "ANTHROPIC_API_KEY"
	case "openai":
		return "OPENAI_API_KEY"
	case "xai":
		return "XAI_API_KEY"
	case "dashscope":
		return "DASHSCOPE_API_KEY"
	default:
		return ""
	}
}

func doctorMCPCommandChecks(collection config.McpConfigCollection) []doctorCheck {
	configs := mcpServerConfigsFromConfig(collection)
	if len(configs) == 0 {
		return nil
	}
	checks := make([]doctorCheck, 0, len(configs))
	for _, server := range configs {
		name := "mcp:" + server.Name
		transport := strings.ToLower(strings.TrimSpace(server.Transport))
		if transport == "" {
			transport = "stdio"
		}
		if transport != "stdio" {
			if strings.TrimSpace(server.URL) == "" {
				checks = append(checks, doctorCheck{Name: name, Status: "warning", Message: fmt.Sprintf("%s URL is empty", transport)})
				continue
			}
			message := fmt.Sprintf("remote %s endpoint %s", transport, server.URL)
			if strings.Contains(strings.ToLower(server.Name), "cloudflare") && strings.TrimSpace(server.HeadersHelper) != "" && strings.TrimSpace(os.Getenv("CLOUDFLARE_API_TOKEN")) == "" {
				message += " (set CLOUDFLARE_API_TOKEN for authenticated tools)"
			}
			checks = append(checks, doctorCheck{Name: name, Status: "ok", Message: message})
			continue
		}
		if strings.TrimSpace(server.Command) == "" {
			checks = append(checks, doctorCheck{Name: name, Status: "warning", Message: "stdio command is empty"})
			continue
		}
		if path, err := exec.LookPath(server.Command); err != nil {
			checks = append(checks, doctorCheck{Name: name, Status: "warning", Message: fmt.Sprintf("command %q not found", server.Command)})
		} else {
			checks = append(checks, doctorCheck{Name: name, Status: "ok", Message: path})
		}
	}
	return checks
}

func summarizeDoctorChecks(checks []doctorCheck) doctorSummary {
	summary := doctorSummary{Total: len(checks)}
	for _, check := range checks {
		switch check.Status {
		case "ok":
			summary.OK++
		case "warning":
			summary.Warnings++
		case "failure":
			summary.Failures++
		}
	}
	return summary
}

func printAcpStatus(format cli.OutputFormat) {
	if format == cli.OutputJSON {
		fmt.Println(`{"kind":"acp","status":"acpx_client_available","supported":true,"client":"tastecode acpx","reference":"https://github.com/openclaw/acpx"}`)
	} else {
		fmt.Println("ACP / Zed\n  Status           client support via tastecode acpx\n  Reference        https://github.com/openclaw/acpx")
	}
}

func runAcpxCommand(args []string, format cli.OutputFormat) error {
	if len(args) == 0 || isAcpxHelpArg(args[0]) {
		if format == cli.OutputJSON {
			payload := map[string]interface{}{
				"kind":      "acpx",
				"status":    "available",
				"reference": "https://github.com/openclaw/acpx",
				"usage":     "tastecode acpx [doctor|install-skill|repl|run] [acpx args...]",
			}
			data, err := json.Marshal(payload)
			if err != nil {
				return err
			}
			fmt.Println(string(data))
			return nil
		}
		fmt.Println(acpxpkg.Help())
		return nil
	}
	switch args[0] {
	case "doctor":
		report := acpxpkg.BuildDoctorReport(context.Background(), acpxpkg.DoctorOptions{})
		if format == cli.OutputJSON {
			rendered, err := acpxpkg.RenderJSON(report)
			if err != nil {
				return err
			}
			fmt.Println(rendered)
			return nil
		}
		fmt.Println(acpxpkg.RenderText(report))
		return nil
	case "install-skill":
		args = acpxpkg.InstallSkillArgs()
	case "repl":
		return runAcpxRepl(args[1:], format)
	case "run":
		args = args[1:]
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	return acpxpkg.Run(context.Background(), acpxpkg.RunOptions{
		Args:   args,
		Cwd:    cwd,
		Stdin:  os.Stdin,
		Stdout: os.Stdout,
		Stderr: os.Stderr,
	})
}

func isAcpxHelpArg(arg string) bool {
	switch arg {
	case "help", "--help", "-h":
		return true
	default:
		return false
	}
}

func runAcpxRepl(args []string, format cli.OutputFormat) error {
	if len(args) > 0 && isAcpxHelpArg(args[0]) {
		plan, _ := acpxpkg.BuildReplPlan(nil)
		if format == cli.OutputJSON {
			payload := map[string]interface{}{
				"kind":     "acpx_repl",
				"usage":    "tastecode acpx repl [agent] [-s name] [acpx global flags...]",
				"commands": []string{"/help", "/status", "/sessions", "/cancel", "/exit"},
			}
			data, err := json.Marshal(payload)
			if err != nil {
				return err
			}
			fmt.Println(string(data))
			return nil
		}
		fmt.Println(acpxpkg.ReplHelp(plan))
		return nil
	}
	if format == cli.OutputJSON {
		return fmt.Errorf("tastecode acpx repl requires text output")
	}
	if !isInteractiveTerminal(os.Stdin) || !canOpenControllingTTY() {
		return fmt.Errorf("tastecode acpx repl requires an interactive terminal")
	}
	plan, err := acpxpkg.BuildReplPlan(args)
	if err != nil {
		return err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	ensureCtx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	_, err = acpxpkg.RunCapture(ensureCtx, acpxpkg.CaptureOptions{
		Args: plan.EnsureArgs(),
		Cwd:  cwd,
	})
	cancel()
	if err != nil {
		return fmt.Errorf("ensure acpx session: %w", err)
	}
	submit := func(ctx context.Context, input string, emit tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
		input = strings.TrimSpace(input)
		if input == "" {
			return tui.BubbleREPLSubmitResult{Provider: acpxTUIProviderInfo(plan)}, nil
		}
		if input == "/help" {
			return tui.BubbleREPLSubmitResult{Output: acpxpkg.ReplHelp(plan), Provider: acpxTUIProviderInfo(plan)}, nil
		}
		commandArgs, handled := acpxReplSlashArgs(plan, input)
		if !handled {
			commandArgs = plan.PromptArgs(input)
		}
		streamed := false
		result, err := acpxpkg.RunCapture(ctx, acpxpkg.CaptureOptions{
			Args: commandArgs,
			Cwd:  cwd,
			Stream: func(chunk string) {
				if chunk == "" {
					return
				}
				streamed = true
				emit(tui.BubbleREPLStreamEvent{Text: chunk})
			},
		})
		output := strings.TrimRight(result.Stdout, "\n")
		if err != nil {
			if strings.TrimSpace(result.Stderr) != "" {
				return tui.BubbleREPLSubmitResult{Output: strings.TrimRight(result.Stderr, "\n"), Provider: acpxTUIProviderInfo(plan)}, err
			}
			return tui.BubbleREPLSubmitResult{Output: output, Provider: acpxTUIProviderInfo(plan)}, err
		}
		if streamed {
			output = ""
		}
		return tui.BubbleREPLSubmitResult{
			Output:   output,
			Provider: acpxTUIProviderInfo(plan),
		}, nil
	}
	return tui.RunBubbleREPL(context.Background(), tui.BubbleREPLConfig{
		Model:          plan.AgentLabel,
		Provider:       "acpx/acp",
		ProviderHealth: "connected",
		SessionID:      plan.DisplaySessionID(),
		PermissionMode: "acpx-managed",
		CWD:            cwd,
	}, submit)
}

func acpxReplSlashArgs(plan acpxpkg.ReplPlan, input string) ([]string, bool) {
	switch strings.TrimSpace(input) {
	case "/status":
		return plan.StatusArgs(), true
	case "/cancel":
		return plan.CancelArgs(), true
	case "/sessions":
		return plan.SessionsArgs(), true
	default:
		return nil, false
	}
}

func acpxTUIProviderInfo(plan acpxpkg.ReplPlan) *tui.BubbleREPLProviderInfo {
	return &tui.BubbleREPLProviderInfo{
		Model:          plan.AgentLabel,
		Provider:       "acpx/acp",
		ProviderHealth: "connected",
	}
}

// runWorkerState reads .tastecode/worker-state.json from the current working
// directory and prints it. Returns a non-empty error string when the file is
// missing, so that main() can format the error consistently (prose for text,
// JSON envelope for --output-format json).
func runWorkerState(format cli.OutputFormat) string {
	cwd, _ := os.Getwd()
	statePath := filepath.Join(cwd, ".tastecode", "worker-state.json")
	if _, err := os.Stat(statePath); os.IsNotExist(err) {
		return fmt.Sprintf("no worker state file found at %s — run a worker first", statePath)
	}

	data, err := os.ReadFile(statePath)
	if err != nil {
		return fmt.Sprintf("error reading worker state: %v", err)
	}

	if format == cli.OutputJSON {
		// Validate it parses as JSON before re-emitting
		var v interface{}
		if err := json.Unmarshal(data, &v); err != nil {
			return "worker state is not valid JSON"
		}
	}
	fmt.Print(string(data))
	return ""
}

// jsonString wraps a Go string in JSON quotes, escaping newlines, backslashes,
// and embedded double-quotes so the result is valid JSON when interpolated into
// hand-crafted JSON output (e.g., the export --output-format json path).
func jsonString(s string) string {
	b := make([]byte, 0, len(s)+2)
	b = append(b, '"')
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			b = append(b, '\\', '\\')
		case '"':
			b = append(b, '\\', '"')
		case '\n':
			b = append(b, '\\', 'n')
		case '\r':
			b = append(b, '\\', 'r')
		case '\t':
			b = append(b, '\\', 't')
		default:
			b = append(b, s[i])
		}
	}
	b = append(b, '"')
	return string(b)
}

func runChat() {
	// Find config directory
	configDir := findConfigDir()
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "working directory error: %v\n", err)
		os.Exit(1)
	}
	cfg, err := config.LoadFromDir(cwd)
	if err != nil {
		fmt.Fprintf(os.Stderr, "config error: %v\n", err)
		os.Exit(1)
	}

	client, err := api.NewClient(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "api client error: %v\n", err)
		os.Exit(1)
	}

	sessDir := configDir
	sessionPath := filepath.Join(sessDir, "session.jsonl")

	sess := session.New()
	if _, err := os.Stat(sessionPath); err == nil {
		if loaded, loadErr := session.LoadFromPath(sessionPath); loadErr == nil {
			sess = loaded
		}
	}
	sess.WithPersistencePath(sessionPath)

	fmt.Printf("Connected to %s (%s)\n", client.Model(), client.Provider())
	fmt.Println("Type your message (or 'quit' to exit):")

	for {
		var input string
		fmt.Print("> ")
		if _, err := fmt.Scanln(&input); err != nil {
			break
		}

		if input == "quit" || input == "exit" {
			break
		}

		if err := sess.PushUserText(input); err != nil {
			fmt.Fprintf(os.Stderr, "error saving message: %v\n", err)
			continue
		}

		var sysPrompt string
		if cfg.FeatureConfig.SystemPrompt != nil {
			sysPrompt = *cfg.FeatureConfig.SystemPrompt
		}
		var temp *float64
		if cfg.FeatureConfig.Temperature != nil {
			temp = cfg.FeatureConfig.Temperature
		}
		events, err := client.SendMessage(nil, sess.Messages, api.SendOptions{
			Model:        client.Model(),
			SystemPrompt: sysPrompt,
			Temperature:  temp,
			MaxTokens:    4096,
		})
		if err != nil {
			fmt.Fprintf(os.Stderr, "error sending message: %v\n", err)
			continue
		}

		var fullText string
		for event := range events {
			if event.IsText() {
				fmt.Print(event.TextDelta)
				fullText += event.TextDelta
			}
		}
		fmt.Println()

		// Save session after turn completes
		if err := sess.SaveToPath(sessionPath); err != nil {
			fmt.Fprintf(os.Stderr, "error saving session: %v\n", err)
		}
	}
}

func handleSessionCommand() {
	configDir := findConfigDir()
	sessionPath := filepath.Join(configDir, "session.jsonl")

	if len(os.Args) < 3 {
		fmt.Println("Usage: tastecode-go session <list|load> [path]")
		return
	}

	switch os.Args[2] {
	case "list":
		listSessions(configDir)
	case "load":
		path := sessionPath
		if len(os.Args) > 3 {
			path = os.Args[3]
		}
		sess, err := session.LoadFromPath(path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error loading session: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Session: %s (%d messages)\n", sess.SessionID, sess.MessageCount())
	default:
		fmt.Println("Unknown session command. Use 'list' or 'load'.")
	}
}

func handleConfigCommand() {
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "working directory error: %v\n", err)
		os.Exit(1)
	}
	cfg, err := config.LoadFromDir(cwd)
	if err != nil {
		fmt.Fprintf(os.Stderr, "config error: %v\n", err)
		os.Exit(1)
	}

	if cfg.FeatureConfig.DefaultProvider != nil {
		fmt.Printf("Provider:  %s\n", *cfg.FeatureConfig.DefaultProvider)
	} else {
		fmt.Println("Provider:  (not set)")
	}
	if cfg.FeatureConfig.Model != nil {
		fmt.Printf("Model:     %s\n", *cfg.FeatureConfig.Model)
	}
	if cfg.FeatureConfig.BaseURL != nil {
		fmt.Printf("Base URL:  %s\n", *cfg.FeatureConfig.BaseURL)
	}
	fmt.Printf("Threshold: %d tokens\n", cfg.FeatureConfig.Compaction.InputTokenThreshold)

	if err := cfg.Validate(); err != nil {
		fmt.Fprintf(os.Stderr, "\nValidation error: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("\nConfiguration is valid.")
}

func findConfigDir() string {
	// Check for .tastecode directory in current working directory
	cwd, _ := os.Getwd()
	tasteCodeDir := filepath.Join(cwd, ".tastecode")
	if _, err := os.Stat(tasteCodeDir); err == nil {
		return tasteCodeDir
	}

	// Fall back to home directory
	home, _ := os.UserHomeDir()
	if home != "" {
		return home
	}

	return cwd
}

func listSessions(configDir string) {
	sessionDir := filepath.Join(configDir, ".tastecode")
	entries, err := os.ReadDir(sessionDir)
	if err != nil {
		fmt.Println("No sessions found.")
		return
	}

	count := 0
	for _, e := range entries {
		if !e.IsDir() && filepath.Ext(e.Name()) == ".jsonl" {
			path := filepath.Join(sessionDir, e.Name())
			sess, err := session.LoadFromPath(path)
			if err != nil {
				fmt.Printf("  %s (parse error)\n", e.Name())
				continue
			}
			fmt.Printf("  %-40s (%d messages)\n", sess.SessionID, sess.MessageCount())
			count++
		}
	}

	if count == 0 {
		fmt.Println("No sessions found.")
	} else {
		fmt.Printf("\n%d session(s) total.\n", count)
	}
}

func handleInitCommand() {
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get current directory: %v\n", err)
		os.Exit(1)
	}

	// Detect project type and repo status
	repoRoot, isGitRepo := detectGitRepo(cwd)
	detection := detectStack(cwd)

	fmt.Println("tastecode-go init")
	fmt.Printf("  Directory: %s\n", cwd)
	if isGitRepo {
		fmt.Printf("  Git root:  %s\n", repoRoot)
	} else {
		fmt.Println("  Git:       not a git repository (run 'git init' first)")
	}
	if detection.languages != "" {
		fmt.Printf("  Languages: %s\n", detection.languages)
	}
	if detection.frameworks != "" {
		fmt.Printf("  Frameworks: %s\n", detection.frameworks)
	}

	// Create .tastecode directory structure
	tasteCodeDir := filepath.Join(cwd, ".tastecode")
	if err := os.MkdirAll(tasteCodeDir, 0755); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create .tastecode: %v\n", err)
		os.Exit(1)
	}

	// Create default settings.json if it doesn't exist
	settingsPath := filepath.Join(tasteCodeDir, "settings.json")
	if _, err := os.Stat(settingsPath); os.IsNotExist(err) {
		if err := os.WriteFile(settingsPath, []byte(config.DefaultSettingsJSON), 0644); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to create settings.json: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("  Created:   .tastecode/settings.json\n")
	} else {
		fmt.Println("  Skipped:   .tastecode/settings.json (already exists)")
	}

	// Create .tastecode.json if it doesn't exist (permissions config at repo root)
	tastecodeJSONPath := filepath.Join(cwd, ".tastecode.json")
	if _, err := os.Stat(tastecodeJSONPath); os.IsNotExist(err) {
		defaultTastecodeJSON := `{
  "permissions": {
    "defaultMode": "dontAsk"
  }
}
`
		if err := os.WriteFile(tastecodeJSONPath, []byte(defaultTastecodeJSON), 0644); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to create .tastecode.json: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("  Created:   .tastecode.json\n")
	} else {
		fmt.Println("  Skipped:   .tastecode.json (already exists)")
	}

	// Ensure .gitignore has TasteCode entries
	status, err := ensureGitignoreEntries(filepath.Join(cwd, ".gitignore"))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to update .gitignore: %v\n", err)
		os.Exit(1)
	} else if status == initStatusCreated {
		fmt.Printf("  Created:   .gitignore (TasteCode entries)\n")
	} else if status == initStatusUpdated {
		fmt.Println("  Updated:   .gitignore (added TasteCode entries)")
	} else {
		fmt.Println("  Skipped:   .gitignore (already has entries)")
	}

	// Create CLAUDE.md if it doesn't exist — use enhanced template with stack detection.
	claudeMDPath := filepath.Join(cwd, "CLAUDE.md")
	if _, err := os.Stat(claudeMDPath); os.IsNotExist(err) {
		content := renderInitClaudeMd(cwd, &detection)
		if err := os.WriteFile(claudeMDPath, []byte(content), 0644); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to create CLAUDE.md: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("  Created:   CLAUDE.md\n")
	} else {
		fmt.Println("  Skipped:   CLAUDE.md (already exists)")
	}

	// Create .claude/skills directory if it doesn't exist
	skillsDir := filepath.Join(cwd, ".claude", "skills")
	if _, err := os.Stat(skillsDir); os.IsNotExist(err) {
		if err := os.MkdirAll(skillsDir, 0755); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to create .claude/skills: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("  Created:   .claude/skills/\n")
	} else {
		fmt.Println("  Skipped:   .claude/skills/ (already exists)")
	}

	fmt.Println("\nInitialization complete. Review and tailor the generated guidance.")
}

// InitStatus tracks whether an artifact was created, updated, or skipped.
type initStatus int

const (
	initStatusCreated = iota + 1
	initStatusUpdated
	initStatusSkipped
)

func (s initStatus) label() string {
	switch s {
	case initStatusCreated:
		return "created"
	case initStatusUpdated:
		return "updated"
	default:
		return "skipped (already exists)"
	}
}

// stackDetection holds the results of repo language/framework detection.
type stackDetection struct {
	languages  string
	frameworks string
	rustWs     bool
	rustRoot   bool
	python     bool
	node       bool
	ts         bool
	nextjs     bool
	react      bool
	vite       bool
	nest       bool
	srcDir     bool
	testsDir   bool
}

// detectStack inspects the repository and returns a summary of detected languages and frameworks.
func detectStack(cwd string) stackDetection {
	d := stackDetection{}
	d.rustWs = fileExists(filepath.Join(cwd, "rust", "Cargo.toml"))
	d.rustRoot = fileExists(filepath.Join(cwd, "Cargo.toml"))
	d.python = fileExists(filepath.Join(cwd, "pyproject.toml")) ||
		fileExists(filepath.Join(cwd, "requirements.txt")) ||
		fileExists(filepath.Join(cwd, "setup.py"))
	d.node = fileExists(filepath.Join(cwd, "package.json"))

	d.ts = fileExists(filepath.Join(cwd, "tsconfig.json"))

	// Read package.json for framework markers.
	if pkgJSON, err := os.ReadFile(filepath.Join(cwd, "package.json")); err == nil {
		lower := strings.ToLower(string(pkgJSON))
		d.ts = d.ts || strings.Contains(lower, "typescript")
		d.nextjs = strings.Contains(lower, `"next"`)
		d.react = strings.Contains(lower, `"react"`)
		d.vite = strings.Contains(lower, `"vite"`)
		d.nest = strings.Contains(lower, "@nestjs")
	}

	d.srcDir = fileExists(filepath.Join(cwd, "src")) // is_dir check via Stat
	d.testsDir = fileExists(filepath.Join(cwd, "tests"))

	// Build language list.
	var langs []string
	if d.rustWs || d.rustRoot {
		langs = append(langs, "Rust")
	}
	if d.python {
		langs = append(langs, "Python")
	}
	if d.ts {
		langs = append(langs, "TypeScript")
	} else if d.node {
		langs = append(langs, "JavaScript/Node.js")
	}
	d.languages = strings.Join(langs, ", ")

	// Build framework list.
	var fw []string
	if d.nextjs {
		fw = append(fw, "Next.js")
	}
	if d.react && !d.nextjs {
		fw = append(fw, "React")
	}
	if d.vite {
		fw = append(fw, "Vite")
	}
	if d.nest {
		fw = append(fw, "NestJS")
	}
	d.frameworks = strings.Join(fw, ", ")

	return d
}

// gitignoreComment is the header added to .gitignore.
const gitignoreComment = "# TasteCode local artifacts"

// gitignoreEntries are the entries appended to .gitignore.
var gitignoreEntries = []string{
	".tastecode/settings.local.json",
	".tastecode/sessions/",
	".tastecodewhip/",
}

// ensureGitignoreEntries creates or appends TasteCode entries to .gitignore.
func ensureGitignoreEntries(path string) (initStatus, error) {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		lines := []string{gitignoreComment}
		for _, e := range gitignoreEntries {
			lines = append(lines, e)
		}
		content := strings.Join(lines, "\n") + "\n"
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			return initStatusSkipped, err
		}
		return initStatusCreated, nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return initStatusSkipped, err
	}
	existing := strings.Split(string(data), "\n")
	var changed bool

	// Ensure comment exists.
	foundComment := false
	for _, l := range existing {
		if l == gitignoreComment {
			foundComment = true
			break
		}
	}
	if !foundComment {
		existing = append(existing, gitignoreComment)
		changed = true
	}

	// Ensure each entry exists.
	for _, e := range gitignoreEntries {
		found := false
		for _, l := range existing {
			if l == e {
				found = true
				break
			}
		}
		if !found {
			existing = append(existing, e)
			changed = true
		}
	}

	if !changed {
		return initStatusSkipped, nil
	}

	content := strings.Join(existing, "\n") + "\n"
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		return initStatusSkipped, err
	}
	return initStatusUpdated, nil
}

// renderInitClaudeMd generates an enhanced CLAUDE.md with stack detection.
func renderInitClaudeMd(cwd string, d *stackDetection) string {
	name := filepath.Base(cwd)
	var sb strings.Builder

	sb.WriteString("# CLAUDE.md — " + name + "\n")
	sb.WriteString("\nThis file provides guidance to TasteCode (clawcode.dev) when working with code in this repository.\n")
	sb.WriteString("\n## Detected stack\n")
	if d.languages == "" {
		sb.WriteString("- No specific language markers were detected yet; document the primary language and verification commands once the project structure settles.\n")
	} else {
		sb.WriteString(fmt.Sprintf("- Languages: %s.\n", d.languages))
	}
	if d.frameworks == "" {
		sb.WriteString("- Frameworks/tooling markers: none detected from the supported starter markers.\n")
	} else {
		sb.WriteString(fmt.Sprintf("- Frameworks/tooling markers: %s.\n", d.frameworks))
	}

	// Verification commands.
	var verifications []string
	if d.rustWs {
		verifications = append(verifications, "  - Run Rust verification from `rust/`: `cargo fmt`, `cargo clippy --workspace --all-targets -- -D warnings`, `cargo test --workspace`")
	} else if d.rustRoot {
		verifications = append(verifications, "  - Run Rust verification from the repo root: `cargo fmt`, `cargo clippy --workspace --all-targets -- -D warnings`, `cargo test --workspace`")
	}
	if d.python {
		if fileExists(filepath.Join(cwd, "pyproject.toml")) {
			verifications = append(verifications, "  - Run the Python project checks declared in `pyproject.toml` (for example: `pytest`, `ruff check`, and `mypy` when configured).")
		} else {
			verifications = append(verifications, "  - Run the repo's Python test/lint commands before shipping changes.")
		}
	}
	if d.node {
		verifications = append(verifications, "  - Run the JavaScript/TypeScript checks from `package.json` before shipping changes (`npm test`, `npm run lint`, `npm run build`, or the repo equivalent).")
	}
	if d.testsDir && d.srcDir {
		verifications = append(verifications, "  - `src/` and `tests/` are both present; update both surfaces together when behavior changes.")
	}

	if len(verifications) > 0 {
		sb.WriteString("\n## Verification\n")
		for _, v := range verifications {
			sb.WriteString(v + "\n")
		}
	}

	// Repository shape.
	var shapes []string
	if d.rustWs || fileExists(filepath.Join(cwd, "rust")) {
		shapes = append(shapes, "  - `rust/` contains the Rust workspace and active CLI/runtime implementation.")
	}
	if d.srcDir {
		shapes = append(shapes, "  - `src/` contains source files that should stay consistent with generated guidance and tests.")
	}
	if d.testsDir {
		shapes = append(shapes, "  - `tests/` contains validation surfaces that should be reviewed alongside code changes.")
	}

	if len(shapes) > 0 {
		sb.WriteString("\n## Repository shape\n")
		for _, s := range shapes {
			sb.WriteString(s + "\n")
		}
	}

	// Framework notes.
	var fnotes []string
	if d.nextjs {
		fnotes = append(fnotes, "  - Next.js detected: preserve routing/data-fetching conventions and verify production builds after changing app structure.")
	}
	if d.react && !d.nextjs {
		fnotes = append(fnotes, "  - React detected: keep component behavior covered with focused tests and avoid unnecessary prop/API churn.")
	}
	if d.vite {
		fnotes = append(fnotes, "  - Vite detected: validate the production bundle after changing build-sensitive configuration or imports.")
	}
	if d.nest {
		fnotes = append(fnotes, "  - NestJS detected: keep module/provider boundaries explicit and verify controller/service wiring after refactors.")
	}

	if len(fnotes) > 0 {
		sb.WriteString("\n## Framework notes\n")
		for _, f := range fnotes {
			sb.WriteString(f + "\n")
		}
	}

	// Working agreement.
	sb.WriteString("\n## Working agreement\n")
	sb.WriteString("- Prefer small, reviewable changes and keep generated bootstrap files aligned with actual repo workflows.\n")
	sb.WriteString("- Keep shared defaults in `.tastecode.json`; reserve `.tastecode/settings.local.json` for machine-local overrides.\n")
	sb.WriteString("- Do not overwrite existing `CLAUDE.md` content automatically; update it intentionally when repo workflows change.\n")

	return sb.String()
}

// detectGitRepo checks if cwd is inside a git repository and returns the repo root.
func detectGitRepo(cwd string) (string, bool) {
	dir := cwd
	for {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return dir, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break // reached filesystem root
		}
		dir = parent
	}

	// Try git rev-parse as fallback (handles worktrees, etc.)
	cmd := exec.Command("git", "rev-parse", "--show-toplevel")
	cmd.Dir = cwd
	output, err := cmd.Output()
	if err == nil {
		return strings.TrimSpace(string(output)), true
	}
	return "", false
}

// detectProjectType identifies the type of project in the given directory.
func detectProjectType(cwd string) string {
	switch {
	case fileExists(filepath.Join(cwd, "Cargo.toml")):
		return "Rust"
	case fileExists(filepath.Join(cwd, "go.mod")):
		return "Go"
	case fileExists(filepath.Join(cwd, "package.json")):
		return "Node.js/JavaScript"
	case fileExists(filepath.Join(cwd, "pyproject.toml")) || fileExists(filepath.Join(cwd, "setup.py")):
		return "Python"
	case fileExists(filepath.Join(cwd, "pom.xml")):
		return "Java (Maven)"
	case fileExists(filepath.Join(cwd, "build.gradle")):
		return "Java (Gradle)"
	case fileExists(filepath.Join(cwd, "Gemfile")):
		return "Ruby"
	default:
		return "Unknown"
	}
}

// fileExists checks if a file exists.
func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

type replWebOptions struct {
	Host             string
	Port             int
	Open             bool
	PublicURL        string
	CloudflareTunnel bool
	AutoTunnel       bool
}

// runRepl starts the interactive REPL with the given parameters.
func runRepl(model string, allowedTools []string, mode config.PermissionMode, baseCommit, reasoningEffort string, allowBroadCwd bool, theme string) {
	runReplFrontend(model, allowedTools, mode, baseCommit, reasoningEffort, allowBroadCwd, theme, nil)
}

func runWeb(action *cli.Web) {
	if action == nil {
		fmt.Fprintln(os.Stderr, "web action is required")
		os.Exit(1)
	}
	runReplFrontend(action.Model, action.AllowedTools, action.PermissionMode, action.BaseCommit, action.ReasoningEffort, action.AllowBroadCwd, action.Theme, &replWebOptions{
		Host:             action.Host,
		Port:             action.Port,
		Open:             action.Open,
		PublicURL:        action.PublicURL,
		CloudflareTunnel: action.CloudflareTunnel,
		AutoTunnel:       action.AutoTunnel,
	})
}

func runReplFrontend(model string, allowedTools []string, mode config.PermissionMode, baseCommit, reasoningEffort string, allowBroadCwd bool, theme string, webOptions *replWebOptions) {
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "working directory error: %v\n", err)
		os.Exit(1)
	}

	cfg, err := config.LoadFromDir(cwd)
	if err != nil {
		fmt.Fprintf(os.Stderr, "config error: %v\n", err)
		os.Exit(1)
	}
	if cfg.FeatureConfig.PlanMode.Enabled {
		mode = config.PermissionReadOnly
	} else if cfg.FeatureConfig.PermissionMode != nil {
		mode = *cfg.FeatureConfig.PermissionMode
	}

	// Override model from CLI flag if provided
	if model != "" {
		cfg.FeatureConfig.Model = &model
	}
	if cfg.FeatureConfig.Model != nil {
		model = *cfg.FeatureConfig.Model
	}
	initialLocalBaseURL := preferredLocalBaseURL(os.Getenv("OPENAI_BASE_URL"), stringPtrValue(cfg.FeatureConfig.BaseURL), "http://localhost:1234/v1")
	initialLocalModel := preferredLocalModel(model)

	client, err := api.NewClient(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "api client error: %v\n", err)
		os.Exit(1)
	}

	store, err := session.FromCwd(cwd)
	if err != nil {
		fmt.Fprintf(os.Stderr, "session store error: %v\n", err)
		os.Exit(1)
	}
	sess := session.New().WithWorkspaceRoot(cwd)
	sess.Model = client.Model()
	handle := store.CreateHandle(sess.SessionID)
	sess.WithPersistencePath(handle.Path)
	processMonitor := logger.Default()
	monitor := processMonitor
	if sessionMonitor, logErr := processMonitor.ForSession(sess.SessionID); logErr != nil {
		processMonitor.Error("repl.session_logger_failed", logErr, "session_id", sess.SessionID)
	} else {
		monitor = sessionMonitor
	}
	defer func() {
		if monitor != nil && monitor != processMonitor {
			_ = monitor.Close()
		}
	}()
	monitor.Info("repl.session_started",
		"session_id", sess.SessionID,
		"model", client.Model(),
		"provider", client.Provider().String(),
		"cwd", cwd,
		"autosave_path", handle.Path,
		"log_path", monitor.Path(),
	)
	var monitorAgent *monitorpkg.Agent
	if agentCfg, ok := monitorAgentConfigFromFeature(cfg.FeatureConfig, cwd, client.Provider().String(), client.Model()); ok {
		agentCfg.SnapshotProvider = func(snapshot monitorpkg.RuntimeSnapshotPayload) monitorpkg.RuntimeSnapshotPayload {
			counters := runtimepkg.RuntimeMonitorCounters()
			snapshot.ActiveTurns = counters.ActiveTurns
			snapshot.ActiveTools = counters.ActiveTools
			if counters.ActiveTurns > 0 {
				snapshot.ActiveSessions = 1
			}
			return snapshot
		}
		monitorAgent = monitorpkg.NewAgent(agentCfg)
		monitorCtx, monitorCancel := context.WithCancel(context.Background())
		defer monitorCancel()
		go monitorAgent.Run(monitorCtx)
		monitor.Info("monitor.agent_started", "session_id", sess.SessionID, "runtime_id", agentCfg.RuntimeID, "coordinator_url", agentCfg.CoordinatorURL)
	}
	var tailnetNode *tailnetpkg.RuntimeNode
	var tailnetListen func(context.Context) (net.Listener, error)
	if tailnetCfg, ok := tailnetRuntimeConfigFromFeature(cfg.FeatureConfig.Tailscale, cwd); ok {
		tailnetNode = tailnetpkg.NewRuntimeNode(tailnetCfg)
		if tailnetCfg.ServeRuntimeAPI {
			tailnetListen = func(ctx context.Context) (net.Listener, error) {
				return tailnetNode.ListenHTTP(ctx)
			}
		}
		tailnetCtx, tailnetCancel := context.WithCancel(context.Background())
		defer tailnetCancel()
		defer func() {
			if err := tailnetNode.Close(); err != nil {
				monitor.Error("tailnet.close_failed", err)
			}
		}()
		go func() {
			if err := tailnetNode.Start(tailnetCtx); err != nil {
				monitor.Error("tailnet.start_failed", err, "hostname", tailnetCfg.Hostname)
				return
			}
			monitor.Info("tailnet.started", "hostname", tailnetCfg.Hostname, "state_dir", tailnetCfg.StateDir)
		}()
	}
	var tailnetAdmin tailnetpkg.AdminReader
	if adminCfg, ok := tailnetAdminConfigFromFeature(cfg.FeatureConfig.Tailscale); ok {
		adminCfg.AuditSink = func(_ context.Context, event tailnetpkg.AdminAuditEvent) {
			monitor.Info("tailnet.admin_mutation",
				"action", event.Action,
				"target_id", event.TargetID,
				"metadata", event.Metadata,
			)
		}
		adminClient, err := tailnetpkg.NewAdminClient(adminCfg)
		if err != nil {
			monitor.Error("tailnet.admin_client_unavailable", err)
		} else {
			tailnetAdmin = tailnetpkg.NewCachingAdminReader(adminClient, tailnetpkg.DefaultAdminCacheTTL)
		}
	}

	interactiveTerminal := isInteractiveTerminal(os.Stdin)
	webMode := webOptions != nil
	supportsInteractivePrompts := webMode || interactiveTerminal
	var webRuntimeStore *runtimepkg.RuntimeSQLiteStore
	var webGatewayRepo *gatewaypkg.SQLiteRepository
	var webGatewayAuth *gatewaypkg.AuthService
	if webMode {
		if runtimeStore, runtimeStoreErr := runtimepkg.OpenRuntimeSQLiteStore(runtimepkg.DefaultRuntimeSQLitePath(cwd)); runtimeStoreErr != nil {
			monitor.Error("webui.runtime_sqlite_open_failed", runtimeStoreErr, "cwd", cwd)
		} else {
			webRuntimeStore = runtimeStore
			defer webRuntimeStore.Close()
		}
		if gatewayRepo, gatewayRepoErr := gatewaypkg.OpenSQLiteRepository(filepath.Join(cwd, ".tastecode", "gateway.sqlite")); gatewayRepoErr != nil {
			monitor.Error("webui.gateway_sqlite_open_failed", gatewayRepoErr, "cwd", cwd)
		} else {
			webGatewayRepo = gatewayRepo
			defer webGatewayRepo.Close()
			webGatewayAuth = gatewaypkg.NewAuthService(webGatewayRepo, time.Now)
			if _, bootstrapErr := webGatewayAuth.BootstrapOwner(context.Background()); bootstrapErr != nil {
				monitor.Error("webui.gateway_auth_bootstrap_failed", bootstrapErr, "cwd", cwd)
			}
		}
	}
	var currentEmitMu sync.Mutex
	var currentEmit tui.BubbleREPLEmit
	mcpManager := mcpServerManagerFromConfig(cfg.FeatureConfig.Mcp, findConfigDir())
	if mcpManager != nil {
		defer func() {
			shutdownCtx, cancel := context.WithTimeout(context.Background(), defaultMCPShutdownTimeout)
			defer cancel()
			if err := mcpManager.Shutdown(shutdownCtx); err != nil {
				monitor.Error("mcp.shutdown_failed", err, "session_id", sess.SessionID)
			}
		}()
		monitor.Info("mcp.configured", "session_id", sess.SessionID, "servers", strings.Join(mcpManager.ServerNames(), ","))
	}
	configuredLspLanguages := configuredLspLanguageSet(cfg.FeatureConfig.Lsp)
	lspServers := registerLspServersFromConfig(cfg.FeatureConfig.Lsp, cwd)
	lspServers = append(lspServers, registerDefaultLspServers(cwd, configuredLspLanguages, exec.LookPath)...)
	if len(lspServers) > 0 {
		defer runtimepkg.CloseLiveLSPClients()
		monitor.Info("lsp.configured", "session_id", sess.SessionID, "servers", strings.Join(lspServers, ","))
	}
	pluginManager, pluginFailures := pluginManagerFromConfig(cfg.FeatureConfig.Plugins, findConfigDir(), cwd)
	if pluginManager != nil {
		defer func() {
			if err := pluginManager.Cleanup(); err != nil {
				monitor.Error("plugins.cleanup_failed", err, "session_id", sess.SessionID)
			}
		}()
		for _, failure := range pluginFailures {
			monitor.Error("plugins.discovery_failed", failure.Err, "session_id", sess.SessionID, "plugin_root", failure.PluginRoot, "kind", failure.Kind.String())
		}
		if err := initializeRegisteredPlugins(pluginManager); err != nil {
			monitor.Error("plugins.initialize_failed", err, "session_id", sess.SessionID)
		}
		monitor.Info("plugins.configured", "session_id", sess.SessionID, "plugins", len(pluginManager.Summaries()), "enabled_tools", len(pluginManager.EnabledTools()))
	}
	pluginTools := runtimepkg.PluginToolsFromManifestsForWorkspace(enabledPluginTools(pluginManager), cwd)
	pluginToolProvider := func() []runtimepkg.PluginTool {
		return runtimepkg.PluginToolsFromManifestsForWorkspace(enabledPluginTools(pluginManager), cwd)
	}
	hookConfigs := hookConfigsFromFeatureConfig(cfg.FeatureConfig.Hooks, pluginManager)
	var mainTelemetry runtimeTelemetryHandle
	defer mainTelemetry.Close()
	refreshMainTelemetry := func(nextSession *session.Session, nextMonitor *logger.Logger) []runtimepkg.Option {
		mainTelemetry.Close()
		mainTelemetry = newRuntimeTelemetryHandle(nextSession, nextMonitor, monitorAgent, cwd)
		return mainTelemetry.Options()
	}
	var askHandler runtimepkg.AskUserQuestionHandler
	var permissionPrompter runtimepkg.PermissionPrompter
	if supportsInteractivePrompts {
		askHandler = func(ctx context.Context, input string) (string, error) {
			currentEmitMu.Lock()
			emit := currentEmit
			currentEmitMu.Unlock()
			if emit == nil {
				return "", fmt.Errorf("ask_user_question TUI prompt is not available")
			}
			return askUserQuestionViaTUI(ctx, input, emit)
		}
		permissionPrompter = &tuiPermissionPrompter{
			emit: func() tui.BubbleREPLEmit {
				currentEmitMu.Lock()
				defer currentEmitMu.Unlock()
				return currentEmit
			},
		}
	}
	runtimeOptions := replRuntimeOptions(cwd, mode, allowedTools, monitor, runtimeMaxIterations(&cfg.FeatureConfig), runtimeAutoCompactionThreshold(&cfg.FeatureConfig), runtimeParallelismConfig(&cfg.FeatureConfig), askHandler, permissionPrompter, mcpManager, pluginTools, pluginToolProvider, hookConfigs)
	runtimeOptions = append(runtimeOptions, toolErrorDiagnosticsRuntimeOption(cwd, sess, monitor))
	runtimeOptions = append(runtimeOptions, refreshMainTelemetry(sess, monitor)...)
	rt := runtimepkg.New(sess, client, runtimeOptions...)
	switchProvider := func(req commandspkg.ProviderSwitchRequest) (commandspkg.ProviderSwitchResult, error) {
		nextFeature := cfg.FeatureConfig
		nextFeature.Providers = cloneProviderEndpointConfigMap(nextFeature.Providers)
		target := strings.ToLower(strings.TrimSpace(req.ID))
		var selectedEndpoint config.ProviderEndpointConfig
		selectedEndpointSet := false
		switch target {
		case "codex", "chatgpt", "openai-codex", "openai_codex":
			status := api.CodexOAuthStatus("")
			if !status.Valid {
				return commandspkg.ProviderSwitchResult{}, fmt.Errorf("Codex OAuth is not ready; run `tastecode auth login --token-path %s`", api.CodexOAuthDefaultTokenPath())
			}
			id := "codex"
			modelName := strings.TrimSpace(req.Model)
			if modelName == "" || localModelLooksLocal(modelName) {
				modelName = "gpt-5.5"
			}
			baseURL := api.CodexBackendBaseURL()
			_ = os.Setenv("OPENAI_BASE_URL", baseURL)
			nextFeature.DefaultProvider = &id
			nextFeature.Model = &modelName
			nextFeature.BaseURL = &baseURL
			nextFeature.OpenAIAPI = "responses"
			nextFeature.Auth = "oauth"
			nextFeature.OAuthProvider = "codex"
			nextFeature.OAuthTokenPath = status.Path
			selectedEndpoint = config.ProviderEndpointConfig{
				Type:           "codex",
				BaseURL:        baseURL,
				OpenAIAPI:      "responses",
				Auth:           "oauth",
				OAuthProvider:  "codex",
				OAuthTokenPath: status.Path,
				Enabled:        boolPtr(true),
				Priority:       100,
			}
			selectedEndpointSet = true
			nextFeature.Providers[id] = selectedEndpoint
		case "local", "lmstudio", "local-openai", "openai-compatible":
			id := "local"
			modelName := strings.TrimSpace(req.Model)
			if modelName == "" {
				modelName = initialLocalModel
			}
			baseURL := strings.TrimSpace(req.BaseURL)
			if baseURL == "" {
				baseURL = initialLocalBaseURL
			}
			_ = os.Setenv("OPENAI_BASE_URL", baseURL)
			nextFeature.DefaultProvider = &id
			nextFeature.Model = &modelName
			nextFeature.BaseURL = &baseURL
			nextFeature.OpenAIAPI = "chat_completions"
			nextFeature.Auth = "none"
			nextFeature.OAuthProvider = ""
			nextFeature.OAuthTokenPath = ""
			selectedEndpoint = config.ProviderEndpointConfig{
				Type:     "openai-compatible",
				BaseURL:  baseURL,
				Auth:     "none",
				Enabled:  boolPtr(true),
				Local:    true,
				Priority: 100,
			}
			selectedEndpointSet = true
			nextFeature.Providers[id] = selectedEndpoint
		case "openai", "api-key", "apikey":
			id := "openai"
			modelName := strings.TrimSpace(req.Model)
			if modelName == "" || localModelLooksLocal(modelName) {
				modelName = "gpt-5.5"
			}
			baseURL := "https://api.openai.com/v1"
			_ = os.Setenv("OPENAI_BASE_URL", baseURL)
			nextFeature.DefaultProvider = &id
			nextFeature.Model = &modelName
			nextFeature.BaseURL = &baseURL
			nextFeature.OpenAIAPI = "responses"
			nextFeature.Auth = "api_key"
			nextFeature.OAuthProvider = ""
			nextFeature.OAuthTokenPath = ""
			selectedEndpoint = config.ProviderEndpointConfig{
				Type:      "openai",
				BaseURL:   baseURL,
				OpenAIAPI: "responses",
				Auth:      "api_key",
				Enabled:   boolPtr(true),
				Priority:  100,
			}
			selectedEndpointSet = true
			nextFeature.Providers[id] = selectedEndpoint
		default:
			endpoint, ok := nextFeature.Providers[target]
			if !ok {
				return commandspkg.ProviderSwitchResult{}, fmt.Errorf("unknown provider %q; use codex, local, openai, or a configured provider id", req.ID)
			}
			id := target
			modelName := strings.TrimSpace(req.Model)
			if modelName == "" {
				modelName = client.Model()
			}
			baseURL := firstNonEmptyString(req.BaseURL, endpoint.BaseURL)
			nextFeature.DefaultProvider = &id
			if modelName != "" {
				nextFeature.Model = &modelName
			}
			if baseURL != "" {
				nextFeature.BaseURL = &baseURL
				endpoint.BaseURL = baseURL
				setBaseURLEnvForProviderType(endpoint.Type, baseURL)
			}
			if endpoint.OpenAIAPI != "" {
				nextFeature.OpenAIAPI = endpoint.OpenAIAPI
			}
			if endpoint.APIKeyEnv != "" {
				nextFeature.APIKeyEnv = endpoint.APIKeyEnv
			}
			if endpoint.Auth != "" {
				nextFeature.Auth = endpoint.Auth
			}
			if endpoint.OAuthProvider != "" {
				nextFeature.OAuthProvider = endpoint.OAuthProvider
			}
			if endpoint.OAuthTokenEnv != "" {
				nextFeature.OAuthTokenEnv = endpoint.OAuthTokenEnv
			}
			if endpoint.OAuthTokenPath != "" {
				nextFeature.OAuthTokenPath = endpoint.OAuthTokenPath
			}
			endpoint.Enabled = boolPtr(true)
			selectedEndpoint = endpoint
			selectedEndpointSet = true
			nextFeature.Providers[id] = endpoint
		}
		nextCfg := *cfg
		nextCfg.FeatureConfig = nextFeature
		nextClient, err := api.NewClient(&nextCfg)
		if err != nil {
			return commandspkg.ProviderSwitchResult{}, err
		}
		cfg.FeatureConfig = nextFeature
		client = nextClient
		sess.Model = client.Model()
		nextMonitor := monitor
		if nextMonitor == nil {
			nextMonitor = logger.Default()
		}
		nextRuntimeOptions := replRuntimeOptions(cwd, mode, allowedTools, nextMonitor, runtimeMaxIterations(&cfg.FeatureConfig), runtimeAutoCompactionThreshold(&cfg.FeatureConfig), runtimeParallelismConfig(&cfg.FeatureConfig), askHandler, permissionPrompter, mcpManager, pluginTools, pluginToolProvider, hookConfigs)
		nextRuntimeOptions = append(nextRuntimeOptions, toolErrorDiagnosticsRuntimeOption(cwd, sess, nextMonitor))
		nextRuntimeOptions = append(nextRuntimeOptions, mainTelemetry.Options()...)
		rt = runtimepkg.New(sess, client, nextRuntimeOptions...)
		providerLabel := providerLabelFromFeature(cfg.FeatureConfig)
		if providerLabel == "" {
			providerLabel = client.Provider().String()
		}
		settingsPath := ""
		var endpointForSettings *config.ProviderEndpointConfig
		if selectedEndpointSet {
			endpoint := selectedEndpoint
			endpointForSettings = &endpoint
		}
		if state, persistErr := config.SetProviderSelectionInSettings(findConfigDir(), config.ProviderSelectionSettings{
			ID:             providerLabel,
			Model:          client.Model(),
			BaseURL:        client.BaseURL(),
			OpenAIAPI:      cfg.FeatureConfig.OpenAIAPI,
			APIKeyEnv:      cfg.FeatureConfig.APIKeyEnv,
			Auth:           cfg.FeatureConfig.Auth,
			OAuthProvider:  cfg.FeatureConfig.OAuthProvider,
			OAuthTokenEnv:  cfg.FeatureConfig.OAuthTokenEnv,
			OAuthTokenPath: cfg.FeatureConfig.OAuthTokenPath,
			Endpoint:       endpointForSettings,
		}); persistErr != nil {
			monitor.Error("repl.provider_persist_failed", persistErr, "provider", providerLabel)
		} else if state != nil {
			settingsPath = state.SettingsPath
		}
		monitor.Info("repl.provider_switched", "model", client.Model(), "provider", providerLabel, "base_url", client.BaseURL())
		if rt != nil {
			rt.RecordFeatureTelemetry("provider", "switched", map[string]interface{}{
				"provider": providerLabel,
				"model":    client.Model(),
				"auth":     cfg.FeatureConfig.Auth,
			})
		}
		return commandspkg.ProviderSwitchResult{
			ID:           providerLabel,
			Label:        providerLabel,
			Provider:     providerLabel,
			Model:        client.Model(),
			BaseURL:      client.BaseURL(),
			Auth:         cfg.FeatureConfig.Auth,
			SettingsPath: settingsPath,
		}, nil
	}

	commandRegistry := commandspkg.NewCommandRegistry(&commandspkg.CommandContext{
		PermissionMode:      runtimePermissionMode(mode),
		Config:              &cfg.FeatureConfig,
		CWD:                 cwd,
		Version:             "0.1.0",
		ModelName:           client.Model(),
		ProviderName:        firstNonEmptyString(providerLabelFromFeature(cfg.FeatureConfig), client.Provider().String()),
		ContextWindowTokens: contextWindowMaxForModel(client.Model()),
		ActiveSession: func() *session.Session {
			return sess
		},
		ActiveRuntime: func() *runtimepkg.ConversationRuntime {
			return rt
		},
		MCPManager:    mcpManager,
		PluginManager: pluginManager,
		PersistPluginState: func(pluginID string, enabled bool) error {
			return config.SetPluginStateInSettings(findConfigDir(), pluginID, enabled)
		},
		SetPlanMode: func(enabled bool, current runtimepkg.PermissionMode) (*config.PlanModeSettingsState, error) {
			state, err := config.SetPlanModeInSettings(findConfigDir(), enabled, configPermissionModeFromRuntime(current))
			if err != nil {
				return nil, err
			}
			mode = state.ActivePermissionMode
			cfg.FeatureConfig.PlanMode.Enabled = state.Enabled
			cfg.FeatureConfig.PlanMode.PreviousPermissionMode = state.PreviousPermissionMode
			active := state.ActivePermissionMode
			cfg.FeatureConfig.PermissionMode = &active
			if rt != nil {
				rt.SetPermissionPolicy(replPermissionPolicy(mode, allowedTools, pluginTools))
			}
			return state, nil
		},
		SessionPath: func() string {
			return handle.Path
		},
		SaveSession: func() error {
			return saveManagedSessionWithRetention(store, sess, handle)
		},
		LoadSession: func(reference string) (*session.Session, string, error) {
			if err := saveManagedSessionWithRetention(store, sess, handle); err != nil {
				return nil, "", fmt.Errorf("save current session: %w", err)
			}
			loaded, err := store.LoadSession(reference)
			if err != nil {
				return nil, "", err
			}
			loaded.Session.WithWorkspaceRoot(store.WorkspaceRoot()).WithPersistencePath(loaded.Handle.Path)
			if loaded.Session.Model == "" {
				loaded.Session.Model = client.Model()
			}

			nextMonitor := monitor
			if nextMonitor == nil {
				nextMonitor = logger.Default()
			}
			if processMonitor != nil {
				if sessionMonitor, logErr := processMonitor.ForSession(loaded.Session.SessionID); logErr != nil {
					processMonitor.Error("repl.session_logger_failed", logErr, "session_id", loaded.Session.SessionID)
				} else {
					if monitor != nil && monitor != processMonitor {
						_ = monitor.Close()
					}
					monitor = sessionMonitor
					nextMonitor = sessionMonitor
				}
			}
			sess = loaded.Session
			handle = loaded.Handle
			loadedRuntimeOptions := replRuntimeOptions(cwd, mode, allowedTools, nextMonitor, runtimeMaxIterations(&cfg.FeatureConfig), runtimeAutoCompactionThreshold(&cfg.FeatureConfig), runtimeParallelismConfig(&cfg.FeatureConfig), askHandler, permissionPrompter, mcpManager, pluginTools, pluginToolProvider, hookConfigs)
			loadedRuntimeOptions = append(loadedRuntimeOptions, toolErrorDiagnosticsRuntimeOption(cwd, sess, nextMonitor))
			loadedRuntimeOptions = append(loadedRuntimeOptions, refreshMainTelemetry(sess, nextMonitor)...)
			rt = runtimepkg.New(sess, client, loadedRuntimeOptions...)
			rt.RecordFeatureTelemetry("session", "loaded", map[string]interface{}{"message_count": sess.MessageCount()})
			nextMonitor.Info("repl.session_loaded",
				"session_id", sess.SessionID,
				"model", client.Model(),
				"provider", client.Provider().String(),
				"cwd", cwd,
				"autosave_path", handle.Path,
				"log_path", nextMonitor.Path(),
			)
			return sess, handle.Path, nil
		},
		ListSessions: func() ([]session.ManagedSessionSummary, error) {
			return store.ListSessions()
		},
		ForkSession: func(branchName string) (*session.Session, string, error) {
			if err := saveManagedSessionWithRetention(store, sess, handle); err != nil {
				return nil, "", fmt.Errorf("save current session: %w", err)
			}
			branchName = strings.TrimSpace(branchName)
			var branch *string
			if branchName != "" {
				branch = &branchName
			}
			forked, err := store.ForkSession(sess, branch)
			if err != nil {
				return nil, "", err
			}
			if monitor != nil && monitor != processMonitor {
				_ = monitor.Close()
			}
			nextMonitor := logger.Default()
			if processMonitor != nil {
				if sessionMonitor, logErr := processMonitor.ForSession(forked.Session.SessionID); logErr != nil {
					processMonitor.Error("repl.session_logger_failed", logErr, "session_id", forked.Session.SessionID)
				} else {
					nextMonitor = sessionMonitor
					monitor = sessionMonitor
				}
			}
			forked.Session.Model = client.Model()
			forked.Session.WithWorkspaceRoot(store.WorkspaceRoot()).WithPersistencePath(forked.Handle.Path)
			sess = forked.Session
			handle = forked.Handle
			forkRuntimeOptions := replRuntimeOptions(cwd, mode, allowedTools, nextMonitor, runtimeMaxIterations(&cfg.FeatureConfig), runtimeAutoCompactionThreshold(&cfg.FeatureConfig), runtimeParallelismConfig(&cfg.FeatureConfig), askHandler, permissionPrompter, mcpManager, pluginTools, pluginToolProvider, hookConfigs)
			forkRuntimeOptions = append(forkRuntimeOptions, toolErrorDiagnosticsRuntimeOption(cwd, sess, nextMonitor))
			forkRuntimeOptions = append(forkRuntimeOptions, refreshMainTelemetry(sess, nextMonitor)...)
			rt = runtimepkg.New(sess, client, forkRuntimeOptions...)
			rt.RecordFeatureTelemetry("session", "forked", map[string]interface{}{"parent_session_id": forked.ParentSessionID})
			nextMonitor.Info("repl.session_forked",
				"session_id", sess.SessionID,
				"parent_session_id", forked.ParentSessionID,
				"model", client.Model(),
				"provider", client.Provider().String(),
				"cwd", cwd,
				"autosave_path", handle.Path,
				"log_path", nextMonitor.Path(),
			)
			return sess, handle.Path, nil
		},
		ListProviders: func() []commandspkg.ProviderChoice {
			return replProviderChoices(cfg, client, initialLocalBaseURL, initialLocalModel)
		},
		SwitchProvider: switchProvider,
	})

	runAssistantTurnFor := func(ctx context.Context, input string, emit tui.BubbleREPLEmit, turnRT *runtimepkg.ConversationRuntime, turnMonitor *logger.Logger, turnSession *session.Session) (tui.BubbleREPLSubmitResult, error) {
		var sysPrompt string
		if cfg.FeatureConfig.SystemPrompt != nil {
			sysPrompt = *cfg.FeatureConfig.SystemPrompt
		}
		currentEmitMu.Lock()
		currentEmit = emit
		currentEmitMu.Unlock()
		defer func() {
			currentEmitMu.Lock()
			currentEmit = nil
			currentEmitMu.Unlock()
		}()
		streamedToolResults := false
		streamedAssistantTexts := make([]string, 0, 2)
		var streamedAssistantText strings.Builder
		flushStreamedAssistantText := func() {
			text := strings.TrimRight(streamedAssistantText.String(), "\n")
			streamedAssistantText.Reset()
			if strings.TrimSpace(text) != "" {
				streamedAssistantTexts = append(streamedAssistantTexts, text)
			}
		}
		liveGeneratedChars := 0
		var llmRequestStarted time.Time
		var promptProcessingSeen bool
		var promptProcessingStartedAt time.Time
		var promptProcessingDoneAt time.Time
		var firstTokenAt time.Time
		var decodeDoneAt time.Time
		llmTaskOutputTokens := uint32(0)
		const liveStatusEmitInterval = 200 * time.Millisecond
		var lastContextWindowEmit time.Time
		var lastLLMMetricsEmit time.Time
		shouldEmitLiveStatus := func(last time.Time, now time.Time, force bool) bool {
			return force || last.IsZero() || now.Sub(last) >= liveStatusEmitInterval
		}
		emitContextWindow := func(used uint32, force bool) {
			now := time.Now()
			if !shouldEmitLiveStatus(lastContextWindowEmit, now, force) {
				return
			}
			lastContextWindowEmit = now
			emit(tui.BubbleREPLStreamEvent{ContextWindow: &tui.BubbleREPLContextWindow{
				Used: used,
				Max:  contextWindowMaxForModel(client.Model()),
			}})
		}
		nonNegativeDuration := func(d time.Duration) time.Duration {
			if d < 0 {
				return 0
			}
			return d
		}
		emitLLMMetrics := func(force bool) {
			if llmRequestStarted.IsZero() {
				return
			}
			now := time.Now()
			if !shouldEmitLiveStatus(lastLLMMetricsEmit, now, force) {
				return
			}
			lastLLMMetricsEmit = now

			var promptProcessingTime time.Duration
			if promptProcessingSeen {
				promptProcessingStart := promptProcessingStartedAt
				if promptProcessingStart.IsZero() {
					promptProcessingStart = llmRequestStarted
				}
				switch {
				case !promptProcessingDoneAt.IsZero():
					promptProcessingTime = nonNegativeDuration(promptProcessingDoneAt.Sub(promptProcessingStart))
				case !firstTokenAt.IsZero():
					promptProcessingTime = nonNegativeDuration(firstTokenAt.Sub(promptProcessingStart))
				default:
					promptProcessingTime = nonNegativeDuration(time.Since(promptProcessingStart))
				}
			}

			var timeToFirstToken time.Duration
			if !firstTokenAt.IsZero() {
				timeToFirstToken = nonNegativeDuration(firstTokenAt.Sub(llmRequestStarted))
			}

			var decodeTime time.Duration
			if !firstTokenAt.IsZero() && !decodeDoneAt.IsZero() {
				decodeTime = nonNegativeDuration(decodeDoneAt.Sub(firstTokenAt))
			}

			tokensPerSecond := 0.0
			if llmTaskOutputTokens > 0 && decodeTime > 0 {
				tokensPerSecond = float64(llmTaskOutputTokens) / decodeTime.Seconds()
			}

			emit(tui.BubbleREPLStreamEvent{TokenSpeed: &tui.BubbleREPLTokenSpeed{
				OutputTokens:         llmTaskOutputTokens,
				TokensPerSecond:      tokensPerSecond,
				PromptProcessingTime: promptProcessingTime,
				TimeToFirstToken:     timeToFirstToken,
				DecodeTime:           decodeTime,
			}})
		}
		resetLLMMetrics := func(now time.Time) {
			llmRequestStarted = now
			promptProcessingSeen = false
			promptProcessingStartedAt = time.Time{}
			promptProcessingDoneAt = time.Time{}
			firstTokenAt = time.Time{}
			decodeDoneAt = time.Time{}
			lastLLMMetricsEmit = now
			llmTaskOutputTokens = 0
			emit(tui.BubbleREPLStreamEvent{TokenSpeed: &tui.BubbleREPLTokenSpeed{}})
		}
		ensureLLMMetricsStarted := func(now time.Time) {
			if llmRequestStarted.IsZero() {
				resetLLMMetrics(now)
			}
		}
		markPromptProcessing := func(now time.Time) {
			ensureLLMMetricsStarted(now)
			promptProcessingSeen = true
			if promptProcessingStartedAt.IsZero() {
				promptProcessingStartedAt = now
			}
			emitLLMMetrics(false)
		}
		markPromptProcessingDone := func(now time.Time) {
			ensureLLMMetricsStarted(now)
			promptProcessingSeen = true
			if promptProcessingStartedAt.IsZero() {
				promptProcessingStartedAt = llmRequestStarted
			}
			promptProcessingDoneAt = now
			emitLLMMetrics(true)
		}
		markDecodeProgress := func(chars int) {
			now := time.Now()
			ensureLLMMetricsStarted(now)
			if firstTokenAt.IsZero() {
				firstTokenAt = now
				if promptProcessingSeen && promptProcessingDoneAt.IsZero() {
					promptProcessingDoneAt = now
				}
			}
			decodeDoneAt = now
			if chars <= 0 {
				emitLLMMetrics(false)
				return
			}
			llmTaskOutputTokens = saturatingAddUint32(llmTaskOutputTokens, uint32FromNonNegativeInt(estimateTextTokens(chars)))
			emitLLMMetrics(false)
		}
		finalizeDecode := func(now time.Time) {
			if firstTokenAt.IsZero() {
				emitLLMMetrics(true)
				return
			}
			decodeDoneAt = now
			emitLLMMetrics(true)
		}
		liveContextUsed := func() uint32 {
			base := uint32FromNonNegativeInt(turnRT.ProviderContextEstimatedTokens())
			generated := uint32FromNonNegativeInt(estimateTextTokens(liveGeneratedChars))
			return saturatingAddUint32(base, generated)
		}
		emitContextWindow(saturatingAddUint32(
			uint32FromNonNegativeInt(turnRT.ProviderContextEstimatedTokens()),
			uint32FromNonNegativeInt(estimateTextTokens(len(input))),
		), true)
		summary, err := turnRT.RunTurn(ctx, input,
			runtimepkg.WithSystemPrompt(sysPrompt),
			runtimepkg.WithStreamCallback(func(event types.AssistantEvent) {
				now := time.Now()
				if event.Type == types.EventMessageStart {
					flushStreamedAssistantText()
					resetLLMMetrics(now)
				}
				if event.Type == types.EventPromptProcessing {
					markPromptProcessing(now)
				}
				if event.Type == types.EventPromptProcessingDone {
					markPromptProcessingDone(now)
				}
				if event.IsText() && event.TextDelta != "" {
					streamedAssistantText.WriteString(event.TextDelta)
					liveGeneratedChars += len(event.TextDelta)
					markDecodeProgress(len(event.TextDelta))
					emit(tui.BubbleREPLStreamEvent{Text: event.TextDelta})
					emitContextWindow(liveContextUsed(), false)
				}
				if event.Type == types.EventToolUse {
					liveGeneratedChars += len(event.ToolInput)
					markDecodeProgress(len(event.ToolName) + len(event.ToolInput))
					emit(tui.BubbleREPLStreamEvent{Tool: &tui.BubbleREPLToolBlock{
						ToolUseID: event.ToolUseID,
						Name:      event.ToolName,
						Input:     event.ToolInput,
						Running:   true,
					}})
					emitContextWindow(liveContextUsed(), true)
				}
				if event.Type == types.EventToolResult {
					streamedToolResults = true
					liveGeneratedChars += len(event.ToolOutput)
					emit(tui.BubbleREPLStreamEvent{Tool: &tui.BubbleREPLToolBlock{
						ToolUseID:  event.ToolUseID,
						Name:       event.ToolName,
						Output:     event.ToolOutput,
						ImagePaths: append([]string(nil), event.ImagePaths...),
						IsError:    event.IsError,
					}})
					if workforce, ok := tui.WorkforceEventFromToolResult(event.ToolName, event.ToolOutput); ok {
						emit(tui.BubbleREPLStreamEvent{Workforce: workforce})
					}
					emitContextWindow(liveContextUsed(), true)
				}
				if event.Type == types.EventUsage && event.Usage != nil {
					if event.Usage.OutputTokens > 0 {
						llmTaskOutputTokens = event.Usage.OutputTokens
						emitLLMMetrics(true)
					}
					usageUsed := event.Usage.TotalTokens
					if usageUsed == 0 {
						usageUsed = event.Usage.InputTokens + event.Usage.OutputTokens + event.Usage.CacheCreation + event.Usage.CacheReadInput
					}
					emitContextWindow(maxUint32(liveContextUsed(), usageUsed), true)
				}
				if event.Type == types.EventMessageStop {
					flushStreamedAssistantText()
					finalizeDecode(now)
				}
				if event.Type == types.EventMessageDelta && event.StopReason != "" {
					emit(tui.BubbleREPLStreamEvent{FinishReason: event.StopReason})
				}
			}),
		)
		if err != nil {
			turnMonitor.Error("repl.turn_failed", err, "session_id", turnSession.SessionID)
			return tui.BubbleREPLSubmitResult{ContextWindow: tuiContextWindow(turnRT, client.Model())}, err
		}
		if summary.AutoCompaction != nil && (summary.AutoCompaction.RemovedMessageCount > 0 || summary.AutoCompaction.BackupPath != "") {
			emit(tui.BubbleREPLStreamEvent{Compaction: &tui.BubbleREPLCompactionEvent{
				Reason:              summary.AutoCompaction.Reason,
				TaskKind:            summary.AutoCompaction.TaskKind,
				BackupID:            backupIDFromPath(summary.AutoCompaction.BackupPath),
				RemovedMessageCount: summary.AutoCompaction.RemovedMessageCount,
				BeforeTokens:        summary.AutoCompaction.BeforeTokens,
				AfterTokens:         summary.AutoCompaction.AfterTokens,
			}})
		}
		result := tui.BubbleREPLSubmitResult{
			ContextWindow: tuiContextWindow(turnRT, client.Model()),
		}
		if !streamedToolResults {
			result.Tools = tuiToolBlocks(summary.ToolResults)
			emitWorkforceEventsFromToolBlocks(result.Tools, emit)
		}
		flushStreamedAssistantText()
		result.Output = unstreamedAssistantOutput(assistantSummaryTexts(summary), streamedAssistantTexts)
		return result, nil
	}
	runAssistantTurn := func(ctx context.Context, input string, emit tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
		return runAssistantTurnFor(ctx, input, emit, rt, monitor, sess)
	}

	submit := func(ctx context.Context, input string, emit tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
		input = strings.TrimSpace(input)
		if input == "" {
			return tui.BubbleREPLSubmitResult{ContextWindow: tuiContextWindow(rt, client.Model())}, nil
		}
		emitEstimatedContextWindow := func(extraChars int) {
			emitEstimatedTUIContextWindow(emit, rt, client.Model(), extraChars)
		}
		if strings.HasPrefix(input, "/") {
			emitEstimatedContextWindow(len(input))
			if output, handled := handleReplSlashCommand(input, store, &sess, &handle, &rt, client, commandRegistry, mode, allowedTools, runtimeMaxIterations(&cfg.FeatureConfig), runtimeAutoCompactionThreshold(&cfg.FeatureConfig), runtimeParallelismConfig(&cfg.FeatureConfig), processMonitor, &monitor, askHandler, permissionPrompter, mcpManager, pluginTools, pluginToolProvider, hookConfigs, func(nextSession *session.Session, nextMonitor *logger.Logger, workspace string) []runtimepkg.Option {
				return refreshMainTelemetry(nextSession, nextMonitor)
			}); handled {
				emitEstimatedContextWindow(len(input) + len(output))
				monitor.Info("repl.command_handled", "session_id", sess.SessionID, "command", slashCommandName(input))
				if rt != nil {
					rt.RecordFeatureTelemetry("command", "handled", map[string]interface{}{"command": slashCommandName(input)})
				}
				isGSDCommand := isGSDSlashCommand(input)
				if isGSDCommand {
					liveGSDChars := 0
					updateGSDContext := func(extraChars int) {
						liveGSDChars = max(liveGSDChars, extraChars)
						emitEstimatedContextWindow(len(input) + len(output) + liveGSDChars)
					}
					if err := runGSDInteractiveDiscovery(ctx, output, commandRegistry, client, emit, updateGSDContext); err != nil {
						return tui.BubbleREPLSubmitResult{ContextWindow: estimatedTUIContextWindow(rt, client.Model(), len(input)+len(output)+liveGSDChars)}, err
					}
					if gsdOutputHasInteractivePrompt(output) {
						return tui.BubbleREPLSubmitResult{ContextWindow: estimatedTUIContextWindow(rt, client.Model(), len(input)+len(output)+liveGSDChars)}, nil
					}
					if shouldRunGSDImproveLive(input, output) {
						return runAssistantTurn(ctx, buildGSDImproveLivePrompt(input, output), emit)
					}
					if shouldRunGSDWebsiteCopyLive(input, output) {
						return runAssistantTurn(ctx, buildGSDWebsiteCopyLivePrompt(input, output), emit)
					}
					if shouldRunGSDAutonomousLive(input, output) {
						return runAssistantTurn(ctx, buildGSDAutonomousLivePrompt(input, output), emit)
					}
					if shouldRunGSDDebugLive(input, output) {
						return runAssistantTurn(ctx, buildGSDDebugLivePrompt(input, output), emit)
					}
					if shouldRunGSDCodebaseMapLive(input, output) {
						return runAssistantTurn(ctx, buildGSDCodebaseMapLivePrompt(input, output), emit)
					}
				}
				if isSuperpowerSlashCommand(input) && shouldRunSuperpowerLive(input, output) {
					return runAssistantTurn(ctx, buildSuperpowerLivePrompt(input, output), emit)
				}
				if shouldRunDoctorLive(input, output) {
					return runAssistantTurn(ctx, buildDoctorLivePrompt(input, output), emit)
				}
				if shouldSuppressGSDStaticTUIOutput(input, supportsInteractivePrompts) {
					return tui.BubbleREPLSubmitResult{
						ContextWindow: estimatedTUIContextWindow(rt, client.Model(), len(input)+len(output)),
						Provider:      replTUIProviderInfo(cfg, client),
					}, nil
				}
				return tui.BubbleREPLSubmitResult{
					Output:        output,
					ContextWindow: estimatedTUIContextWindow(rt, client.Model(), len(input)+len(output)),
					Provider:      replTUIProviderInfo(cfg, client),
				}, nil
			}
		}
		if handled, message, err := handleDirectFileRequest(ctx, cwd, mode, input); handled {
			if err != nil {
				monitor.Error("repl.direct_file_request_failed", err, "session_id", sess.SessionID)
			} else {
				monitor.Info("repl.direct_file_request_completed", "session_id", sess.SessionID)
			}
			return tui.BubbleREPLSubmitResult{
				Output:        message,
				ContextWindow: tuiContextWindow(rt, client.Model()),
			}, err
		}
		return runAssistantTurn(ctx, input, emit)
	}

	type webChatRuntime struct {
		chatID          string
		mu              sync.Mutex
		emitMu          sync.Mutex
		currentEmit     tui.BubbleREPLEmit
		session         *session.Session
		handle          session.SessionHandle
		runtime         *runtimepkg.ConversationRuntime
		monitor         *logger.Logger
		telemetry       runtimeTelemetryHandle
		store           *session.SessionStore
		commandRegistry *commandspkg.CommandRegistry
		askHandler      runtimepkg.AskUserQuestionHandler
		prompter        runtimepkg.PermissionPrompter
	}
	var webChatsMu sync.Mutex
	webChats := map[string]*webChatRuntime{}
	defer func() {
		webChatsMu.Lock()
		defer webChatsMu.Unlock()
		for _, state := range webChats {
			if state == nil {
				continue
			}
			state.telemetry.Close()
			if state.monitor != nil && state.monitor != processMonitor {
				_ = state.monitor.Close()
			}
		}
	}()
	resolveWebWorkspaceRoot := func(requested string) string {
		requested = strings.TrimSpace(requested)
		if requested == "" {
			return cwd
		}
		if abs, err := filepath.Abs(requested); err == nil {
			requested = abs
		}
		info, err := os.Stat(requested)
		if err != nil || !info.IsDir() {
			return cwd
		}
		return filepath.Clean(requested)
	}
	webChatKey := func(chatID string, workspaceRoot string) string {
		chatID = strings.TrimSpace(chatID)
		if chatID == "" {
			chatID = "default"
		}
		return filepath.Clean(workspaceRoot) + "\x00" + chatID
	}
	webChatSessionMapKey := func(chatID string, workspaceRoot string) string {
		chatID = strings.TrimSpace(chatID)
		if chatID == "" {
			chatID = "default"
		}
		return filepath.Clean(workspaceRoot) + "\x00" + chatID
	}
	loadPersistedWebChatReference := func(chatID string, workspaceRoot string) string {
		if webRuntimeStore == nil {
			return ""
		}
		reference, ok, err := webRuntimeStore.GetValue("web_chat_sessions", webChatSessionMapKey(chatID, workspaceRoot))
		if err != nil {
			processMonitor.Error("webui.chat_session_mapping_load_failed", err, "chat_id", chatID, "cwd", workspaceRoot)
			return ""
		}
		if !ok {
			return ""
		}
		return strings.TrimSpace(reference)
	}
	persistWebChatReference := func(chatID string, workspaceRoot string, state *webChatRuntime) {
		if webRuntimeStore == nil || state == nil || state.session == nil {
			return
		}
		reference := strings.TrimSpace(state.session.SessionID)
		if reference == "" {
			reference = strings.TrimSpace(state.handle.ID)
		}
		if reference == "" {
			return
		}
		if err := webRuntimeStore.PutValue("web_chat_sessions", webChatSessionMapKey(chatID, workspaceRoot), reference); err != nil {
			processMonitor.Error("webui.chat_session_mapping_save_failed", err, "chat_id", chatID, "session_id", reference, "cwd", workspaceRoot)
		}
	}
	newWebChatRuntime := func(chatID string, workspaceRoot string, chatStore *session.SessionStore, loaded *session.LoadedManagedSession) *webChatRuntime {
		var chatSession *session.Session
		var chatHandle session.SessionHandle
		if loaded != nil && loaded.Session != nil {
			chatSession = loaded.Session
			chatHandle = loaded.Handle
			chatSession.WithWorkspaceRoot(chatStore.WorkspaceRoot()).WithPersistencePath(chatHandle.Path)
		} else {
			chatSession = session.New().WithWorkspaceRoot(workspaceRoot)
			chatHandle = chatStore.CreateHandle(chatSession.SessionID)
			chatSession.WithPersistencePath(chatHandle.Path)
		}
		chatSession.Model = client.Model()
		chatMonitor := processMonitor
		if sessionMonitor, logErr := processMonitor.ForSession(chatSession.SessionID); logErr != nil {
			processMonitor.Error("webui.chat_logger_failed", logErr, "chat_id", chatID, "session_id", chatSession.SessionID)
		} else {
			chatMonitor = sessionMonitor
		}
		state := &webChatRuntime{
			chatID:  chatID,
			session: chatSession,
			handle:  chatHandle,
			monitor: chatMonitor,
			store:   chatStore,
		}
		chatAskHandler := runtimepkg.AskUserQuestionHandler(func(ctx context.Context, input string) (string, error) {
			state.emitMu.Lock()
			chatEmit := state.currentEmit
			state.emitMu.Unlock()
			if chatEmit == nil {
				return "", fmt.Errorf("ask_user_question UI prompt is not available for chat %s", chatID)
			}
			return askUserQuestionViaTUI(ctx, input, chatEmit)
		})
		chatPermissionPrompter := &tuiPermissionPrompter{
			emit: func() tui.BubbleREPLEmit {
				state.emitMu.Lock()
				defer state.emitMu.Unlock()
				return state.currentEmit
			},
		}
		state.askHandler = chatAskHandler
		state.prompter = chatPermissionPrompter
		webPluginTools := runtimepkg.PluginToolsFromManifestsForWorkspace(enabledPluginTools(pluginManager), workspaceRoot)
		webPluginToolProvider := func() []runtimepkg.PluginTool {
			return runtimepkg.PluginToolsFromManifestsForWorkspace(enabledPluginTools(pluginManager), workspaceRoot)
		}
		state.telemetry = newRuntimeTelemetryHandle(chatSession, chatMonitor, monitorAgent, workspaceRoot)
		chatRuntimeOptions := replRuntimeOptions(workspaceRoot, mode, allowedTools, chatMonitor, runtimeMaxIterations(&cfg.FeatureConfig), runtimeAutoCompactionThreshold(&cfg.FeatureConfig), runtimeParallelismConfig(&cfg.FeatureConfig), chatAskHandler, chatPermissionPrompter, mcpManager, webPluginTools, webPluginToolProvider, hookConfigs)
		chatRuntimeOptions = append(chatRuntimeOptions, toolErrorDiagnosticsRuntimeOption(workspaceRoot, chatSession, chatMonitor))
		chatRuntimeOptions = append(chatRuntimeOptions, state.telemetry.Options()...)
		state.runtime = runtimepkg.New(chatSession, client, chatRuntimeOptions...)
		state.runtime.RecordFeatureTelemetry("web_chat", "started", map[string]interface{}{"chat_id": chatID})
		state.commandRegistry = commandspkg.NewCommandRegistry(&commandspkg.CommandContext{
			PermissionMode:      runtimePermissionMode(mode),
			Config:              &cfg.FeatureConfig,
			CWD:                 workspaceRoot,
			Version:             "0.1.0",
			ModelName:           client.Model(),
			ProviderName:        firstNonEmptyString(providerLabelFromFeature(cfg.FeatureConfig), client.Provider().String()),
			ContextWindowTokens: contextWindowMaxForModel(client.Model()),
			ActiveSession: func() *session.Session {
				return state.session
			},
			ActiveRuntime: func() *runtimepkg.ConversationRuntime {
				return state.runtime
			},
			MCPManager:    mcpManager,
			PluginManager: pluginManager,
			PersistPluginState: func(pluginID string, enabled bool) error {
				return config.SetPluginStateInSettings(findConfigDir(), pluginID, enabled)
			},
			SetPlanMode: func(enabled bool, current runtimepkg.PermissionMode) (*config.PlanModeSettingsState, error) {
				planState, err := config.SetPlanModeInSettings(findConfigDir(), enabled, configPermissionModeFromRuntime(current))
				if err != nil {
					return nil, err
				}
				mode = planState.ActivePermissionMode
				cfg.FeatureConfig.PlanMode.Enabled = planState.Enabled
				cfg.FeatureConfig.PlanMode.PreviousPermissionMode = planState.PreviousPermissionMode
				active := planState.ActivePermissionMode
				cfg.FeatureConfig.PermissionMode = &active
				if rt != nil {
					rt.SetPermissionPolicy(replPermissionPolicy(mode, allowedTools, pluginTools))
				}
				if state.runtime != nil {
					state.runtime.SetPermissionPolicy(replPermissionPolicy(mode, allowedTools, webPluginTools))
				}
				return planState, nil
			},
			SessionPath: func() string {
				return state.handle.Path
			},
			SaveSession: func() error {
				return saveManagedSessionWithRetention(chatStore, state.session, state.handle)
			},
			LoadSession: func(reference string) (*session.Session, string, error) {
				if err := saveManagedSessionWithRetention(chatStore, state.session, state.handle); err != nil {
					return nil, "", fmt.Errorf("save current session: %w", err)
				}
				loaded, err := chatStore.LoadSession(reference)
				if err != nil {
					return nil, "", err
				}
				loaded.Session.WithWorkspaceRoot(chatStore.WorkspaceRoot()).WithPersistencePath(loaded.Handle.Path)
				if loaded.Session.Model == "" {
					loaded.Session.Model = client.Model()
				}
				nextMonitor := state.monitor
				if nextMonitor == nil {
					nextMonitor = processMonitor
				}
				if processMonitor != nil {
					if sessionMonitor, logErr := processMonitor.ForSession(loaded.Session.SessionID); logErr != nil {
						processMonitor.Error("webui.chat_logger_failed", logErr, "chat_id", chatID, "session_id", loaded.Session.SessionID)
					} else {
						if state.monitor != nil && state.monitor != processMonitor {
							_ = state.monitor.Close()
						}
						state.monitor = sessionMonitor
						nextMonitor = sessionMonitor
					}
				}
				state.session = loaded.Session
				state.handle = loaded.Handle
				persistWebChatReference(chatID, workspaceRoot, state)
				state.telemetry.Close()
				state.telemetry = newRuntimeTelemetryHandle(state.session, nextMonitor, monitorAgent, workspaceRoot)
				state.runtime = runtimepkg.New(
					state.session,
					client,
					append(
						append(
							replRuntimeOptions(workspaceRoot, mode, allowedTools, nextMonitor, runtimeMaxIterations(&cfg.FeatureConfig), runtimeAutoCompactionThreshold(&cfg.FeatureConfig), runtimeParallelismConfig(&cfg.FeatureConfig), chatAskHandler, chatPermissionPrompter, mcpManager, webPluginTools, webPluginToolProvider, hookConfigs),
							toolErrorDiagnosticsRuntimeOption(workspaceRoot, state.session, nextMonitor),
						),
						state.telemetry.Options()...,
					)...,
				)
				state.runtime.RecordFeatureTelemetry("session", "loaded", map[string]interface{}{"chat_id": chatID, "message_count": state.session.MessageCount()})
				return state.session, state.handle.Path, nil
			},
			ListSessions: func() ([]session.ManagedSessionSummary, error) {
				return chatStore.ListSessions()
			},
			ForkSession: func(branchName string) (*session.Session, string, error) {
				if err := saveManagedSessionWithRetention(chatStore, state.session, state.handle); err != nil {
					return nil, "", fmt.Errorf("save current session: %w", err)
				}
				branchName = strings.TrimSpace(branchName)
				var branch *string
				if branchName != "" {
					branch = &branchName
				}
				forked, err := chatStore.ForkSession(state.session, branch)
				if err != nil {
					return nil, "", err
				}
				nextMonitor := state.monitor
				if nextMonitor == nil {
					nextMonitor = processMonitor
				}
				if processMonitor != nil {
					if sessionMonitor, logErr := processMonitor.ForSession(forked.Session.SessionID); logErr != nil {
						processMonitor.Error("webui.chat_logger_failed", logErr, "chat_id", chatID, "session_id", forked.Session.SessionID)
					} else {
						if state.monitor != nil && state.monitor != processMonitor {
							_ = state.monitor.Close()
						}
						state.monitor = sessionMonitor
						nextMonitor = sessionMonitor
					}
				}
				forked.Session.Model = client.Model()
				forked.Session.WithWorkspaceRoot(chatStore.WorkspaceRoot()).WithPersistencePath(forked.Handle.Path)
				state.session = forked.Session
				state.handle = forked.Handle
				persistWebChatReference(chatID, workspaceRoot, state)
				state.telemetry.Close()
				state.telemetry = newRuntimeTelemetryHandle(state.session, nextMonitor, monitorAgent, workspaceRoot)
				state.runtime = runtimepkg.New(
					state.session,
					client,
					append(
						append(
							replRuntimeOptions(workspaceRoot, mode, allowedTools, nextMonitor, runtimeMaxIterations(&cfg.FeatureConfig), runtimeAutoCompactionThreshold(&cfg.FeatureConfig), runtimeParallelismConfig(&cfg.FeatureConfig), chatAskHandler, chatPermissionPrompter, mcpManager, webPluginTools, webPluginToolProvider, hookConfigs),
							toolErrorDiagnosticsRuntimeOption(workspaceRoot, state.session, nextMonitor),
						),
						state.telemetry.Options()...,
					)...,
				)
				state.runtime.RecordFeatureTelemetry("session", "forked", map[string]interface{}{"chat_id": chatID, "parent_session_id": forked.ParentSessionID})
				return state.session, state.handle.Path, nil
			},
			ListProviders: func() []commandspkg.ProviderChoice {
				return replProviderChoices(cfg, client, initialLocalBaseURL, initialLocalModel)
			},
			SwitchProvider: switchProvider,
		})
		chatMonitor.Info("webui.chat_started",
			"chat_id", chatID,
			"session_id", chatSession.SessionID,
			"model", client.Model(),
			"provider", client.Provider().String(),
			"cwd", workspaceRoot,
			"autosave_path", chatHandle.Path,
		)
		return state
	}
	getWebChatRuntime := func(chatID string, workspaceRoot string) *webChatRuntime {
		chatID = strings.TrimSpace(chatID)
		if chatID == "" {
			chatID = "default"
		}
		workspaceRoot = resolveWebWorkspaceRoot(workspaceRoot)
		chatStore, err := session.FromCwd(workspaceRoot)
		if err != nil {
			workspaceRoot = cwd
			chatStore = store
		}
		key := webChatKey(chatID, workspaceRoot)
		webChatsMu.Lock()
		defer webChatsMu.Unlock()
		if state := webChats[key]; state != nil {
			return state
		}
		var loaded *session.LoadedManagedSession
		if loadedSession, err := chatStore.LoadSession(chatID); err == nil {
			loaded = &loadedSession
		} else if persistedReference := loadPersistedWebChatReference(chatID, workspaceRoot); persistedReference != "" {
			if loadedSession, err := chatStore.LoadSession(persistedReference); err == nil {
				loaded = &loadedSession
			} else {
				processMonitor.Error("webui.chat_session_mapping_resolve_failed", err, "chat_id", chatID, "session_reference", persistedReference, "cwd", workspaceRoot)
			}
		}
		state := newWebChatRuntime(chatID, workspaceRoot, chatStore, loaded)
		persistWebChatReference(chatID, workspaceRoot, state)
		webChats[key] = state
		return state
	}
	submitChat := func(ctx context.Context, chatID string, workspaceRoot string, input string, emit tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
		input = strings.TrimSpace(input)
		workspaceRoot = resolveWebWorkspaceRoot(workspaceRoot)
		state := getWebChatRuntime(chatID, workspaceRoot)
		state.mu.Lock()
		defer state.mu.Unlock()
		state.emitMu.Lock()
		state.currentEmit = emit
		state.emitMu.Unlock()
		defer func() {
			state.emitMu.Lock()
			state.currentEmit = nil
			state.emitMu.Unlock()
		}()
		if input == "" {
			return tui.BubbleREPLSubmitResult{ContextWindow: tuiContextWindow(state.runtime, client.Model())}, nil
		}
		if strings.HasPrefix(input, "/") {
			emitEstimatedContextWindow := func(extraChars int) {
				emitEstimatedTUIContextWindow(emit, state.runtime, client.Model(), extraChars)
			}
			emitEstimatedContextWindow(len(input))
			webPluginTools := runtimepkg.PluginToolsFromManifestsForWorkspace(enabledPluginTools(pluginManager), workspaceRoot)
			webPluginToolProvider := func() []runtimepkg.PluginTool {
				return runtimepkg.PluginToolsFromManifestsForWorkspace(enabledPluginTools(pluginManager), workspaceRoot)
			}
			if output, handled := handleReplSlashCommand(input, state.store, &state.session, &state.handle, &state.runtime, client, state.commandRegistry, mode, allowedTools, runtimeMaxIterations(&cfg.FeatureConfig), runtimeAutoCompactionThreshold(&cfg.FeatureConfig), runtimeParallelismConfig(&cfg.FeatureConfig), processMonitor, &state.monitor, state.askHandler, state.prompter, mcpManager, webPluginTools, webPluginToolProvider, hookConfigs, func(nextSession *session.Session, nextMonitor *logger.Logger, workspace string) []runtimepkg.Option {
				state.telemetry.Close()
				state.telemetry = newRuntimeTelemetryHandle(nextSession, nextMonitor, monitorAgent, workspace)
				return state.telemetry.Options()
			}); handled {
				emitEstimatedContextWindow(len(input) + len(output))
				if state.monitor != nil {
					state.monitor.Info("webui.command_handled", "chat_id", chatID, "session_id", state.session.SessionID, "command", slashCommandName(input), "cwd", workspaceRoot)
				}
				if state.runtime != nil {
					state.runtime.RecordFeatureTelemetry("command", "handled", map[string]interface{}{"command": slashCommandName(input), "chat_id": chatID})
				}
				isGSDCommand := isGSDSlashCommand(input)
				if isGSDCommand {
					liveGSDChars := 0
					updateGSDContext := func(extraChars int) {
						liveGSDChars = max(liveGSDChars, extraChars)
						emitEstimatedContextWindow(len(input) + len(output) + liveGSDChars)
					}
					if err := runGSDInteractiveDiscovery(ctx, output, state.commandRegistry, client, emit, updateGSDContext); err != nil {
						return tui.BubbleREPLSubmitResult{ContextWindow: estimatedTUIContextWindow(state.runtime, client.Model(), len(input)+len(output)+liveGSDChars)}, err
					}
					if gsdOutputHasInteractivePrompt(output) {
						return tui.BubbleREPLSubmitResult{ContextWindow: estimatedTUIContextWindow(state.runtime, client.Model(), len(input)+len(output)+liveGSDChars)}, nil
					}
					if shouldRunGSDImproveLive(input, output) {
						return runAssistantTurnFor(ctx, buildGSDImproveLivePrompt(input, output), emit, state.runtime, state.monitor, state.session)
					}
					if shouldRunGSDWebsiteCopyLive(input, output) {
						return runAssistantTurnFor(ctx, buildGSDWebsiteCopyLivePrompt(input, output), emit, state.runtime, state.monitor, state.session)
					}
					if shouldRunGSDAutonomousLive(input, output) {
						return runAssistantTurnFor(ctx, buildGSDAutonomousLivePrompt(input, output), emit, state.runtime, state.monitor, state.session)
					}
					if shouldRunGSDDebugLive(input, output) {
						return runAssistantTurnFor(ctx, buildGSDDebugLivePrompt(input, output), emit, state.runtime, state.monitor, state.session)
					}
					if shouldRunGSDCodebaseMapLive(input, output) {
						return runAssistantTurnFor(ctx, buildGSDCodebaseMapLivePrompt(input, output), emit, state.runtime, state.monitor, state.session)
					}
				}
				if isSuperpowerSlashCommand(input) && shouldRunSuperpowerLive(input, output) {
					return runAssistantTurnFor(ctx, buildSuperpowerLivePrompt(input, output), emit, state.runtime, state.monitor, state.session)
				}
				if shouldRunDoctorLive(input, output) {
					return runAssistantTurnFor(ctx, buildDoctorLivePrompt(input, output), emit, state.runtime, state.monitor, state.session)
				}
				if shouldSuppressGSDStaticTUIOutput(input, supportsInteractivePrompts) {
					return tui.BubbleREPLSubmitResult{
						ContextWindow: estimatedTUIContextWindow(state.runtime, client.Model(), len(input)+len(output)),
						Provider:      replTUIProviderInfo(cfg, client),
					}, nil
				}
				return tui.BubbleREPLSubmitResult{
					Output:        output,
					ContextWindow: estimatedTUIContextWindow(state.runtime, client.Model(), len(input)+len(output)),
					Provider:      replTUIProviderInfo(cfg, client),
				}, nil
			}
		}
		if handled, message, err := handleDirectFileRequest(ctx, workspaceRoot, mode, input); handled {
			if err != nil {
				state.monitor.Error("webui.chat_direct_file_request_failed", err, "chat_id", chatID, "session_id", state.session.SessionID)
			}
			return tui.BubbleREPLSubmitResult{
				Output:        message,
				ContextWindow: tuiContextWindow(state.runtime, client.Model()),
			}, err
		}
		return runAssistantTurnFor(ctx, input, emit, state.runtime, state.monitor, state.session)
	}

	if webMode || interactiveTerminal {
		providerHealth, providerHealthErr := checkProviderHealth(context.Background(), client)
		if providerHealthErr != "" {
			monitor.Error("repl.provider_health_failed", fmt.Errorf("%s", providerHealthErr),
				"model", client.Model(),
				"provider", client.Provider().String(),
				"base_url", client.BaseURL(),
			)
		} else {
			monitor.Info("repl.provider_health_ok",
				"model", client.Model(),
				"provider", client.Provider().String(),
				"base_url", client.BaseURL(),
			)
		}
		uiConfig := tui.BubbleREPLConfig{
			Model:           client.Model(),
			Provider:        firstNonEmptyString(providerLabelFromFeature(cfg.FeatureConfig), client.Provider().String()),
			ProviderHealth:  providerHealth,
			ProviderError:   providerHealthErr,
			SessionID:       sess.SessionID,
			AutosavePath:    handle.Path,
			PermissionMode:  string(runtimePermissionMode(mode)),
			Theme:           theme,
			CWD:             cwd,
			BaseCommit:      baseCommit,
			ReasoningEffort: reasoningEffort,
			BroadCWDAllowed: allowBroadCwd,
			ContextUsed:     tuiContextWindow(rt, client.Model()).Used,
			ContextMax:      tuiContextWindow(rt, client.Model()).Max,
			WorkforceStatus: tuiWorkforceStatusProvider(cwd),
		}
		if webMode {
			webSettings := cfg.FeatureConfig.WebUI
			host := webOptions.Host
			if strings.TrimSpace(host) == "" {
				host = webSettings.Host
			}
			port := webOptions.Port
			if port <= 0 {
				port = webSettings.Port
			}
			addr := net.JoinHostPort(host, strconv.Itoa(port))
			var openURL func(string) error
			if webOptions.Open {
				openURL = openBrowserURL
			}
			publicBaseURL := strings.TrimRight(strings.TrimSpace(webOptions.PublicURL), "/")
			var startPublicTunnel func(string) (string, func(), error)
			if webOptions.CloudflareTunnel || webOptions.AutoTunnel {
				startPublicTunnel = func(localURL string) (string, func(), error) {
					if webOptions.AutoTunnel {
						if _, err := exec.LookPath("cloudflared"); err != nil {
							fmt.Fprintln(os.Stdout, "cloudflared not found; continuing with localhost + LAN only. Install it with: brew install cloudflared")
							return "", nil, nil
						}
					}
					tunnelURL, cleanup, tunnelErr := startCloudflareQuickTunnel(context.Background(), localURL, os.Stdout)
					if tunnelErr != nil {
						if webOptions.AutoTunnel {
							fmt.Fprintf(os.Stdout, "Cloudflare tunnel failed; continuing with localhost + LAN only: %v\n", tunnelErr)
							return "", nil, nil
						}
						return "", nil, fmt.Errorf("Cloudflare tunnel failed: %w", tunnelErr)
					}
					return tunnelURL, cleanup, nil
				}
			}
			webTodoStorePath := func(chatID string, workspaceRoot string) (string, error) {
				chatID = strings.TrimSpace(chatID)
				workspaceRoot = resolveWebWorkspaceRoot(workspaceRoot)
				if chatID == "" || chatID == "default" {
					if workspaceRoot == cwd {
						return session.TodoStorePath(cwd, sess.SessionID, handle.Path)
					}
					return session.TodoStorePath(workspaceRoot, chatID, "")
				}
				key := webChatKey(chatID, workspaceRoot)
				webChatsMu.Lock()
				state := webChats[key]
				webChatsMu.Unlock()
				if state == nil || state.session == nil {
					return session.TodoStorePath(workspaceRoot, chatID, "")
				}
				return session.TodoStorePath(workspaceRoot, state.session.SessionID, state.handle.Path)
			}
			webLogSessionForChat := func(chatID string, workspaceRoot string) (string, error) {
				chatID = strings.TrimSpace(chatID)
				workspaceRoot = resolveWebWorkspaceRoot(workspaceRoot)
				if chatID == "" || chatID == "default" {
					if workspaceRoot == cwd {
						return sess.SessionID, nil
					}
					return "", nil
				}
				key := webChatKey(chatID, workspaceRoot)
				webChatsMu.Lock()
				state := webChats[key]
				webChatsMu.Unlock()
				if state == nil || state.session == nil {
					return "", nil
				}
				return state.session.SessionID, nil
			}
			tailnetPolicyPreview := tailnetpkg.DefaultPolicyPreviewOptions(
				cfg.FeatureConfig.Tailscale.Tags,
				cfg.FeatureConfig.Tailscale.ListenPort,
				cfg.FeatureConfig.Tailscale.ServeRuntimeAPI,
				cfg.FeatureConfig.Tailscale.ServeMonitor,
			)
			tailnetPolicyPreview.RuntimeLabels = cfg.FeatureConfig.Monitor.Labels
			err = webui.Serve(context.Background(), webui.Config{
				Submit:          submit,
				SubmitChat:      submitChat,
				Model:           uiConfig.Model,
				Provider:        uiConfig.Provider,
				ProviderHealth:  uiConfig.ProviderHealth,
				ProviderError:   uiConfig.ProviderError,
				SessionID:       uiConfig.SessionID,
				AutosavePath:    uiConfig.AutosavePath,
				PermissionMode:  uiConfig.PermissionMode,
				Theme:           uiConfig.Theme,
				CWD:             uiConfig.CWD,
				BaseCommit:      uiConfig.BaseCommit,
				ReasoningEffort: uiConfig.ReasoningEffort,
				BroadCWDAllowed: uiConfig.BroadCWDAllowed,
				ContextUsed:     uiConfig.ContextUsed,
				ContextMax:      uiConfig.ContextMax,
				WorkforceStatus: uiConfig.WorkforceStatus,
				SuperpowerStatus: func() runtimepkg.SuperpowerPublicStatus {
					if rt == nil {
						return runtimepkg.SuperpowerState{}.PublicStatus()
					}
					return rt.SuperpowerState().PublicStatus()
				},
				SetSuperpower: func(state runtimepkg.SuperpowerState) {
					if rt != nil {
						rt.SetSuperpowerState(state)
					}
				},
				SuperpowerStatusForChat: func(chatID string, workspaceRoot string) runtimepkg.SuperpowerPublicStatus {
					state := getWebChatRuntime(chatID, workspaceRoot)
					state.mu.Lock()
					defer state.mu.Unlock()
					if state.runtime == nil {
						return runtimepkg.SuperpowerState{}.PublicStatus()
					}
					return state.runtime.SuperpowerState().PublicStatus()
				},
				SetSuperpowerForChat: func(chatID string, workspaceRoot string, superpowerState runtimepkg.SuperpowerState) {
					state := getWebChatRuntime(chatID, workspaceRoot)
					state.mu.Lock()
					defer state.mu.Unlock()
					if state.runtime != nil {
						state.runtime.SetSuperpowerState(superpowerState)
					}
				},

				Addr:              addr,
				Stdout:            os.Stdout,
				OpenURL:           openURL,
				Settings:          webSettings,
				PluginConfig:      cfg.FeatureConfig.Plugins,
				ConfigHome:        findConfigDir(),
				TodoStorePath:     webTodoStorePath,
				LogSessionForChat: webLogSessionForChat,
				RuntimeStore:      webRuntimeStore,
				RuntimePprofToken: runtimePprofTokenFromFeature(cfg.FeatureConfig),
				RuntimeConfig:     *cfg,
				GatewayRepository: webGatewayRepo,
				GatewayAuth:       webGatewayAuth,
				TailnetStatus: func() tailnetpkg.Status {
					if tailnetNode == nil {
						return tailnetpkg.DisabledStatus()
					}
					return tailnetNode.Status()
				},
				TailnetListen: tailnetListen,
				TailnetAdmin:  tailnetAdmin,
				TailnetPolicyTags: append([]string{},
					cfg.FeatureConfig.Tailscale.Tags...),
				TailnetPolicyPreview: tailnetPolicyPreview,

				ProviderChoices: func() []webui.ProviderChoice {
					choices := replProviderChoices(cfg, client, initialLocalBaseURL, initialLocalModel)
					out := make([]webui.ProviderChoice, 0, len(choices))
					for _, choice := range choices {
						out = append(out, webui.ProviderChoice{
							ID:        choice.ID,
							Label:     choice.Label,
							Provider:  choice.Provider,
							Model:     choice.Model,
							BaseURL:   choice.BaseURL,
							Auth:      choice.Auth,
							Available: choice.Available,
							Active:    choice.Active,
							Detail:    choice.Detail,
						})
					}
					return out
				},
				ProviderModels: func(ctx context.Context) ([]string, error) {
					if client == nil {
						return nil, fmt.Errorf("provider client is not configured")
					}
					return client.ProviderModels(ctx)
				},
				CodexOAuthLogin: func(ctx context.Context) (webui.ProviderAuthResult, error) {
					result, err := api.LoginCodexOAuth(ctx, api.CodexOAuthLoginOptions{
						Originator:          "tastecode-ui",
						ManualFallbackDelay: 5 * time.Minute,
						OpenURL:             openBrowserURL,
					})
					if err != nil {
						return webui.ProviderAuthResult{}, err
					}
					return webui.ProviderAuthResult{
						Provider:  "codex",
						Status:    "ok",
						Path:      result.TokenPath,
						AccountID: result.AccountID,
						ExpiresAt: result.ExpiresAt,
					}, nil
				},
				SwitchProvider: func(req webui.ProviderSwitchRequest) (webui.ProviderSwitchResult, error) {
					result, err := switchProvider(commandspkg.ProviderSwitchRequest{
						ID:      req.ID,
						Model:   req.Model,
						BaseURL: req.BaseURL,
					})
					if err != nil {
						return webui.ProviderSwitchResult{}, err
					}
					commandRegistry.SetModelProvider(client.Model(), firstNonEmptyString(providerLabelFromFeature(cfg.FeatureConfig), client.Provider().String()))
					webChatsMu.Lock()
					for _, state := range webChats {
						if state == nil || state.session == nil {
							continue
						}
						state.mu.Lock()
						state.session.Model = client.Model()
						chatMonitor := state.monitor
						if chatMonitor == nil {
							chatMonitor = monitor
						}
						if chatMonitor == nil {
							chatMonitor = logger.Default()
						}
						workspaceRoot := resolveWebWorkspaceRoot(state.session.WorkspaceRoot())
						chatAskHandler := runtimepkg.AskUserQuestionHandler(func(ctx context.Context, input string) (string, error) {
							state.emitMu.Lock()
							chatEmit := state.currentEmit
							state.emitMu.Unlock()
							if chatEmit == nil {
								return "", fmt.Errorf("ask_user_question UI prompt is not available for chat %s", state.chatID)
							}
							return askUserQuestionViaTUI(ctx, input, chatEmit)
						})
						chatPermissionPrompter := &tuiPermissionPrompter{
							emit: func() tui.BubbleREPLEmit {
								state.emitMu.Lock()
								defer state.emitMu.Unlock()
								return state.currentEmit
							},
						}
						state.runtime = runtimepkg.New(
							state.session,
							client,
							append(
								append(
									replRuntimeOptions(workspaceRoot, mode, allowedTools, chatMonitor, runtimeMaxIterations(&cfg.FeatureConfig), runtimeAutoCompactionThreshold(&cfg.FeatureConfig), runtimeParallelismConfig(&cfg.FeatureConfig), chatAskHandler, chatPermissionPrompter, mcpManager, pluginTools, pluginToolProvider, hookConfigs),
									toolErrorDiagnosticsRuntimeOption(workspaceRoot, state.session, chatMonitor),
								),
								state.telemetry.Options()...,
							)...,
						)
						state.runtime.RecordFeatureTelemetry("provider", "switched", map[string]interface{}{
							"provider": result.Provider,
							"model":    result.Model,
							"chat_id":  state.chatID,
						})
						state.mu.Unlock()
					}
					webChatsMu.Unlock()
					return webui.ProviderSwitchResult{
						ID:           result.ID,
						Label:        result.Label,
						Provider:     result.Provider,
						Model:        result.Model,
						BaseURL:      result.BaseURL,
						Auth:         result.Auth,
						SettingsPath: result.SettingsPath,
						ContextMax:   contextWindowMaxForModel(result.Model),
					}, nil
				},
				SetPermissionMode: func(next config.PermissionMode) error {
					mode = next
					active := next
					cfg.FeatureConfig.PermissionMode = &active
					if rt != nil {
						rt.SetPermissionPolicy(replPermissionPolicy(mode, allowedTools, pluginTools))
					}
					webChatsMu.Lock()
					for _, state := range webChats {
						if state != nil && state.runtime != nil {
							state.runtime.SetPermissionPolicy(replPermissionPolicy(mode, allowedTools, pluginTools))
						}
					}
					webChatsMu.Unlock()
					commandRegistry.SetPermissionMode(runtimePermissionMode(mode))
					return nil
				},
				PublicBaseURL:     publicBaseURL,
				StartPublicTunnel: startPublicTunnel,
			})
		} else {
			err = tui.RunBubbleREPL(context.Background(), uiConfig, submit)
		}
		if err != nil {
			if webMode {
				fmt.Fprintf(os.Stderr, "web ui error: %v\n", err)
			} else {
				fmt.Fprintf(os.Stderr, "tui error: %v\n", err)
			}
		}
	} else {
		printLegacyReplBanner(client.Model(), firstNonEmptyString(providerLabelFromFeature(cfg.FeatureConfig), client.Provider().String()), sess.SessionID, handle.Path, reasoningEffort, theme, baseCommit, allowBroadCwd)
		runLegacyReplLoop(context.Background(), submit)
	}
	if saveErr := saveManagedSessionWithRetention(store, sess, handle); saveErr != nil {
		monitor.Error("repl.session_save_failed", saveErr, "session_id", sess.SessionID, "path", handle.Path)
		fmt.Fprintf(os.Stderr, "error saving session: %v\n", saveErr)
	} else {
		monitor.Info("repl.session_saved", "session_id", sess.SessionID, "path", handle.Path)
	}
}

func saveManagedSessionWithRetention(store *session.SessionStore, sess *session.Session, handle session.SessionHandle) error {
	if store == nil || sess == nil {
		if sess != nil {
			return sess.SaveToPath(handle.Path)
		}
		return fmt.Errorf("session is nil")
	}
	return store.SaveSession(sess, handle)
}

func isInteractiveTerminal(f *os.File) bool {
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

func canOpenControllingTTY() bool {
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return false
	}
	_ = tty.Close()
	return true
}

func slashCommandName(input string) string {
	fields := strings.Fields(strings.TrimSpace(input))
	if len(fields) == 0 {
		return ""
	}
	return fields[0]
}

func isGSDSlashCommand(input string) bool {
	fields := strings.Fields(strings.ToLower(strings.TrimSpace(input)))
	return len(fields) > 0 && fields[0] == "/gsd"
}

func isSuperpowerSlashCommand(input string) bool {
	fields := strings.Fields(strings.ToLower(strings.TrimSpace(input)))
	if len(fields) == 0 {
		return false
	}
	return fields[0] == "/superpower" || fields[0] == "/superpowers"
}

func shouldSuppressGSDStaticTUIOutput(input string, interactive bool) bool {
	return interactive && isGSDSlashCommand(input)
}

func printLegacyReplBanner(model, provider, sessionID, autosavePath, reasoningEffort, theme, baseCommit string, allowBroadCwd bool) {
	fmt.Println(formatConnectedLine(model, provider))
	if reasoningEffort != "" {
		fmt.Printf("Reasoning effort: %s\n", reasoningEffort)
	}
	if theme != "" {
		fmt.Printf("Theme: %s\n", theme)
	}
	if baseCommit != "" {
		fmt.Printf("Base commit: %s\n", baseCommit)
	}
	if allowBroadCwd {
		fmt.Println("Broad cwd: allowed")
	}
	fmt.Printf("Session: %s\n", sessionID)
	fmt.Printf("Autosave: %s\n", autosavePath)
	fmt.Println("Type /help for commands, /exit to quit.")
}

func runLegacyReplLoop(ctx context.Context, submit func(context.Context, string, tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error)) {
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for {
		fmt.Print("> ")
		if !scanner.Scan() {
			break
		}
		input := strings.TrimSpace(scanner.Text())
		lowerInput := strings.ToLower(input)
		if lowerInput == "quit" || lowerInput == "exit" || lowerInput == "/quit" || lowerInput == "/exit" {
			break
		}
		if input == "" {
			continue
		}
		var streamed strings.Builder
		result, err := submit(ctx, input, func(event tui.BubbleREPLStreamEvent) {
			if event.Text == "" {
				return
			}
			streamed.WriteString(event.Text)
			fmt.Print(event.Text)
		})
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			continue
		}
		printLegacyToolBlocks(result.Tools)
		if streamed.Len() > 0 {
			if !strings.HasSuffix(streamed.String(), "\n") {
				fmt.Println()
			}
			continue
		}
		if strings.TrimSpace(result.Output) != "" {
			fmt.Println(result.Output)
		}
	}
	if err := scanner.Err(); err != nil {
		fmt.Fprintf(os.Stderr, "input error: %v\n", err)
	}
}

func tuiContextWindow(rt *runtimepkg.ConversationRuntime, model string) tui.BubbleREPLContextWindow {
	if rt == nil {
		return tui.BubbleREPLContextWindow{Max: contextWindowMaxForModel(model)}
	}
	return tui.BubbleREPLContextWindow{
		Used: uint32FromNonNegativeInt(rt.ProviderContextEstimatedTokens()),
		Max:  contextWindowMaxForModel(model),
	}
}

func estimatedTUIContextWindow(rt *runtimepkg.ConversationRuntime, model string, extraChars int) tui.BubbleREPLContextWindow {
	contextWindow := tuiContextWindow(rt, model)
	contextWindow.Used = saturatingAddUint32(contextWindow.Used, uint32FromNonNegativeInt(estimateTextTokens(extraChars)))
	return contextWindow
}

func emitEstimatedTUIContextWindow(emit tui.BubbleREPLEmit, rt *runtimepkg.ConversationRuntime, model string, extraChars int) {
	if emit == nil {
		return
	}
	contextWindow := estimatedTUIContextWindow(rt, model, extraChars)
	emit(tui.BubbleREPLStreamEvent{ContextWindow: &contextWindow})
}

func contextWindowMaxForModel(model string) uint32 {
	if limit := api.GetModelTokenLimit(model); limit != nil {
		return limit.ContextWindowTokens
	}
	return defaultUnknownModelContextWindowTokens
}

const defaultUnknownModelContextWindowTokens uint32 = 256_000

func replTUIProviderInfo(cfg *config.RuntimeConfig, client *api.Client) *tui.BubbleREPLProviderInfo {
	if client == nil {
		return nil
	}
	provider := client.Provider().String()
	if cfg != nil {
		provider = firstNonEmptyString(providerLabelFromFeature(cfg.FeatureConfig), provider)
	}
	return &tui.BubbleREPLProviderInfo{
		Model:      client.Model(),
		Provider:   provider,
		ContextMax: contextWindowMaxForModel(client.Model()),
	}
}

func replProviderChoices(cfg *config.RuntimeConfig, client *api.Client, initialLocalBaseURL string, initialLocalModel string) []commandspkg.ProviderChoice {
	activeProvider := ""
	activeModel := ""
	activeBaseURL := ""
	if client != nil {
		activeProvider = client.Provider().String()
		activeModel = client.Model()
		activeBaseURL = client.BaseURL()
	}
	if cfg != nil {
		activeProvider = firstNonEmptyString(providerLabelFromFeature(cfg.FeatureConfig), activeProvider)
		if cfg.FeatureConfig.Model != nil {
			activeModel = firstNonEmptyString(strings.TrimSpace(*cfg.FeatureConfig.Model), activeModel)
		}
		if cfg.FeatureConfig.BaseURL != nil {
			activeBaseURL = firstNonEmptyString(strings.TrimSpace(*cfg.FeatureConfig.BaseURL), activeBaseURL)
		}
	}
	activeID := normalizeProviderChoiceID(activeProvider)
	localModel := initialLocalModel
	localBaseURL := initialLocalBaseURL
	if activeID == "local" {
		localModel = firstNonEmptyString(activeModel, localModel)
		localBaseURL = firstNonEmptyString(activeBaseURL, localBaseURL)
	}

	codexStatus := api.CodexOAuthStatus("")
	codexDetail := fmt.Sprintf("run `tastecode auth login --manual --token-path %s`", api.CodexOAuthDefaultTokenPath())
	if codexStatus.Valid {
		codexDetail = fmt.Sprintf("OAuth ready at %s", codexStatus.Path)
	} else if !codexStatus.Exists {
		codexDetail = fmt.Sprintf("OAuth token not found at %s", codexStatus.Path)
	} else if codexStatus.Expired {
		codexDetail = fmt.Sprintf("OAuth token expired at %s", codexStatus.ExpiresAt.Format(time.RFC3339))
	}
	openAIKeyReady := strings.TrimSpace(os.Getenv("OPENAI_API_KEY")) != ""
	openAIDetail := "OPENAI_API_KEY is not set"
	if openAIKeyReady {
		openAIDetail = "OPENAI_API_KEY is set"
	}

	choices := []commandspkg.ProviderChoice{
		{
			ID:        "codex",
			Label:     "codex",
			Provider:  "openai",
			Model:     choiceModelForActive(activeID == "codex", activeModel, "gpt-5.5"),
			BaseURL:   api.CodexBackendBaseURL(),
			Auth:      "oauth",
			Available: codexStatus.Valid,
			Active:    activeID == "codex",
			Detail:    codexDetail,
		},
		{
			ID:        "local",
			Label:     "local",
			Provider:  "openai-compatible",
			Model:     firstNonEmptyString(localModel, "qwopus3.6-27b-v1-preview"),
			BaseURL:   firstNonEmptyString(localBaseURL, "http://localhost:1234/v1"),
			Auth:      "none",
			Available: true,
			Active:    activeID == "local",
			Detail:    "OpenAI-compatible local endpoint",
		},
		{
			ID:        "openai",
			Label:     "openai",
			Provider:  "openai",
			Model:     choiceModelForActive(activeID == "openai", activeModel, "gpt-5.5"),
			BaseURL:   "https://api.openai.com/v1",
			Auth:      "api_key",
			Available: openAIKeyReady,
			Active:    activeID == "openai",
			Detail:    openAIDetail,
		},
	}
	if cfg == nil || len(cfg.FeatureConfig.Providers) == 0 {
		return choices
	}
	seen := map[string]bool{"codex": true, "local": true, "openai": true}
	ids := make([]string, 0, len(cfg.FeatureConfig.Providers))
	for id := range cfg.FeatureConfig.Providers {
		normalized := normalizeProviderChoiceID(id)
		if seen[normalized] || seen[strings.ToLower(strings.TrimSpace(id))] {
			continue
		}
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		endpoint := cfg.FeatureConfig.Providers[id]
		enabled := endpoint.Enabled == nil || *endpoint.Enabled
		auth := firstNonEmptyString(endpoint.Auth, cfg.FeatureConfig.Auth, "default")
		choices = append(choices, commandspkg.ProviderChoice{
			ID:        id,
			Label:     id,
			Provider:  firstNonEmptyString(endpoint.Type, "provider"),
			Model:     choiceModelForActive(activeID == normalizeProviderChoiceID(id), activeModel, "configured"),
			BaseURL:   endpoint.BaseURL,
			Auth:      auth,
			Available: enabled,
			Active:    activeID == normalizeProviderChoiceID(id),
			Detail:    "configured provider profile",
		})
	}
	return choices
}

func choiceModelForActive(active bool, activeModel string, fallback string) string {
	if active {
		return firstNonEmptyString(activeModel, fallback)
	}
	return fallback
}

func providerLabelFromFeature(feature config.RuntimeFeatureConfig) string {
	auth := strings.ToLower(strings.TrimSpace(feature.Auth))
	oauthProvider := strings.ToLower(strings.TrimSpace(feature.OAuthProvider))
	if auth == "oauth" && oauthProvider != "" {
		return normalizeProviderChoiceID(oauthProvider)
	}
	if feature.DefaultProvider != nil {
		provider := normalizeProviderChoiceID(*feature.DefaultProvider)
		if provider == "openai" && baseURLLooksLocal(stringPtrValue(feature.BaseURL)) {
			return "local"
		}
		return provider
	}
	if strings.TrimSpace(feature.OpenAIAPI) != "" && baseURLLooksLocal(stringPtrValue(feature.BaseURL)) {
		return "local"
	}
	return ""
}

func normalizeProviderChoiceID(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "chatgpt", "openai-codex", "openai_codex":
		return "codex"
	case "lmstudio", "local-openai", "openai-compatible", "openai_compatible":
		return "local"
	case "api-key", "apikey":
		return "openai"
	default:
		return strings.ToLower(strings.TrimSpace(value))
	}
}

func preferredLocalBaseURL(values ...string) string {
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" && baseURLLooksLocal(value) {
			return value
		}
	}
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return "http://localhost:1234/v1"
}

func baseURLLooksLocal(value string) bool {
	host := baseURLHost(value)
	if host == "" {
		return false
	}
	if host == "localhost" || host == "127.0.0.1" || host == "0.0.0.0" || host == "::1" || host == "host.docker.internal" {
		return true
	}
	if strings.HasPrefix(host, "10.") || strings.HasPrefix(host, "192.168.") {
		return true
	}
	for i := 16; i <= 31; i++ {
		if strings.HasPrefix(host, fmt.Sprintf("172.%d.", i)) {
			return true
		}
	}
	return false
}

func baseURLHost(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = strings.TrimPrefix(value, "http://")
	value = strings.TrimPrefix(value, "https://")
	if idx := strings.Index(value, "/"); idx >= 0 {
		value = value[:idx]
	}
	if idx := strings.LastIndex(value, "@"); idx >= 0 {
		value = value[idx+1:]
	}
	value = strings.Trim(value, "[]")
	if strings.Count(value, ":") == 1 {
		value = strings.SplitN(value, ":", 2)[0]
	}
	return strings.TrimSpace(value)
}

func preferredLocalModel(model string) string {
	model = strings.TrimSpace(model)
	if model != "" && localModelLooksLocal(model) {
		return model
	}
	return "qwopus3.6-27b-v1-preview"
}

func localModelLooksLocal(model string) bool {
	model = strings.ToLower(strings.TrimSpace(model))
	if model == "" {
		return false
	}
	officialPrefixes := []string{
		"gpt-", "o1", "o3", "o4", "o5", "claude", "gemini", "dall-e", "tts-", "whisper-",
	}
	for _, prefix := range officialPrefixes {
		if strings.HasPrefix(model, prefix) {
			return false
		}
	}
	if strings.HasPrefix(model, "openai/") || strings.HasPrefix(model, "anthropic/") || strings.HasPrefix(model, "xai/") {
		return false
	}
	return true
}

func firstNonEmptyString(values ...string) string {
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return ""
}

func stringPtrValue(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}

func boolPtr(value bool) *bool {
	return &value
}

func cloneProviderEndpointConfigMap(values map[string]config.ProviderEndpointConfig) map[string]config.ProviderEndpointConfig {
	cloned := make(map[string]config.ProviderEndpointConfig, len(values))
	for key, value := range values {
		cloned[key] = value
	}
	return cloned
}

func setBaseURLEnvForProviderType(providerType string, baseURL string) {
	providerType = strings.ToLower(strings.TrimSpace(providerType))
	var provider config.Provider
	switch providerType {
	case "anthropic", "claude":
		provider = config.ProviderAnthropic
	case "openai", "openai-compatible", "openai_compatible", "chatgpt", "codex":
		provider = config.ProviderOpenAI
	case "xai", "grok":
		provider = config.ProviderXAI
	case "dashscope":
		provider = config.ProviderDashScope
	default:
		return
	}
	if envName := config.ProviderBaseURLEnv(provider); envName != "" && strings.TrimSpace(baseURL) != "" {
		_ = os.Setenv(envName, strings.TrimSpace(baseURL))
	}
}

func backupIDFromPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	base := filepath.Base(path)
	return strings.TrimSuffix(base, filepath.Ext(base))
}

func uint32FromNonNegativeInt(value int) uint32 {
	if value <= 0 {
		return 0
	}
	asUint := uint64(value)
	maxUint32 := uint64(^uint32(0))
	if asUint > maxUint32 {
		return ^uint32(0)
	}
	return uint32(asUint)
}

func estimateTextTokens(charCount int) int {
	if charCount <= 0 {
		return 0
	}
	return charCount/4 + 1
}

func saturatingAddUint32(a, b uint32) uint32 {
	sum := uint64(a) + uint64(b)
	if sum > uint64(^uint32(0)) {
		return ^uint32(0)
	}
	return uint32(sum)
}

func maxUint32(a, b uint32) uint32 {
	if a > b {
		return a
	}
	return b
}

func assistantSummaryTexts(summary *types.TurnSummary) []string {
	if summary == nil {
		return nil
	}
	texts := make([]string, 0, len(summary.AssistantMessages))
	for _, msg := range summary.AssistantMessages {
		text := strings.TrimRight(msg.TextContent(), "\n")
		if strings.TrimSpace(text) != "" {
			texts = append(texts, text)
		}
	}
	return texts
}

func unstreamedAssistantOutput(summaryTexts []string, streamedTexts []string) string {
	used := make([]bool, len(streamedTexts))
	var out strings.Builder
	for _, text := range summaryTexts {
		if assistantTextWasStreamed(text, streamedTexts, used) {
			continue
		}
		out.WriteString(text)
		if !strings.HasSuffix(text, "\n") {
			out.WriteString("\n")
		}
	}
	return strings.TrimRight(out.String(), "\n")
}

func assistantTextWasStreamed(text string, streamedTexts []string, used []bool) bool {
	target := normalizeAssistantTextForMatch(text)
	if target == "" {
		return true
	}
	for i, streamed := range streamedTexts {
		if used[i] || normalizeAssistantTextForMatch(streamed) != target {
			continue
		}
		used[i] = true
		return true
	}
	return false
}

func normalizeAssistantTextForMatch(text string) string {
	return strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
}

func tuiToolBlocks(messages []types.ConversationMessage) []tui.BubbleREPLToolBlock {
	var blocks []tui.BubbleREPLToolBlock
	for _, msg := range messages {
		messageImagePaths := imagePathsFromConversationMessage(msg)
		for _, block := range msg.ToolResults() {
			imagePaths := append([]string(nil), messageImagePaths...)
			if len(imagePaths) == 0 {
				imagePaths = runtimepkg.ImagePathsForToolResult(block.ToolName, block.Output)
			}
			blocks = append(blocks, tui.BubbleREPLToolBlock{
				ToolUseID:  block.ToolUseID,
				Name:       block.ToolName,
				Output:     block.Output,
				ImagePaths: imagePaths,
				IsError:    block.IsError,
			})
		}
	}
	return blocks
}

func imagePathsFromConversationMessage(msg types.ConversationMessage) []string {
	var paths []string
	for _, block := range msg.Blocks {
		if block.Type == "image" && strings.TrimSpace(block.Path) != "" {
			paths = append(paths, strings.TrimSpace(block.Path))
		}
	}
	return paths
}

func emitWorkforceEventsFromToolBlocks(blocks []tui.BubbleREPLToolBlock, emit tui.BubbleREPLEmit) {
	if emit == nil {
		return
	}
	for _, block := range blocks {
		if workforce, ok := tui.WorkforceEventFromToolResult(block.Name, block.Output); ok {
			emit(tui.BubbleREPLStreamEvent{Workforce: workforce})
		}
	}
}

func tuiWorkforceStatusProvider(cwd string) func() *tui.BubbleREPLWorkforceEvent {
	return func() *tui.BubbleREPLWorkforceEvent {
		executor := runtimepkg.NewToolExecutor(cwd)
		raw, err := executor.Execute(context.Background(), "team_list", `{}`)
		if err != nil {
			return nil
		}
		event, ok := tui.WorkforceEventFromToolResult("team_list", raw)
		if !ok {
			return nil
		}
		return event
	}
}

func printLegacyToolBlocks(tools []tui.BubbleREPLToolBlock) {
	for _, tool := range tools {
		name := strings.TrimSpace(tool.Name)
		if name == "" {
			name = "tool"
		}
		if tool.IsError {
			fmt.Printf("[tool error: %s]\n", name)
		} else {
			fmt.Printf("[tool: %s]\n", name)
		}
		if strings.TrimSpace(tool.Output) != "" {
			fmt.Println(strings.TrimRight(tool.Output, "\n"))
		}
	}
}

func askUserQuestionViaTUI(ctx context.Context, input string, emit tui.BubbleREPLEmit) (string, error) {
	params, err := parseAskUserQuestionInput(input)
	if err != nil {
		return "", err
	}
	reply := make(chan string, 1)
	emit(tui.BubbleREPLStreamEvent{Ask: &tui.BubbleREPLAskPrompt{
		Question: params.Question,
		Options:  params.Options,
		Reply:    reply,
	}})
	var answer string
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case answer = <-reply:
	}
	resolved := resolveAskUserQuestionAnswer(answer, params.Options)
	return toJSONString(map[string]interface{}{
		"question": params.Question,
		"answer":   resolved,
		"status":   "answered",
	})
}

type gsdDiscoveryPrompt struct {
	Question string
	Options  []string
	Multiple bool
	Direct   bool
}

const gsdQuestionGenerationErrorAttempts = 3
const gsdQuestionMaxTokens = 2048

var gsdQuestionRetryDelay = 600 * time.Millisecond

func runGSDInteractiveDiscovery(ctx context.Context, initialOutput string, registry *commandspkg.CommandRegistry, client *api.Client, emit tui.BubbleREPLEmit, emitContext func(extraChars int)) error {
	if registry == nil || client == nil || emit == nil {
		return nil
	}
	output := strings.TrimRight(initialOutput, "\n")
	for step := 0; step < 32; step++ {
		prompt, ok := parseGSDDiscoveryPrompt(output)
		if !ok {
			return nil
		}
		if !prompt.Direct {
			generatedPrompt, err := generateGSDDiscoveryPrompt(ctx, client, output, prompt)
			if err != nil {
				return err
			}
			prompt = generatedPrompt
		}
		answer, err := askGSDDiscoveryAnswerViaTUI(ctx, prompt, emit)
		if err != nil {
			return err
		}
		answer = strings.TrimSpace(answer)
		if answer == "" {
			return nil
		}
		if emitContext != nil {
			emitContext(len(answer))
		}
		next, err := registry.Execute(gsdInternalAnswerCommand(answer))
		if err != nil {
			return err
		}
		output = strings.TrimRight(next, "\n")
		if emitContext != nil {
			emitContext(len(answer) + len(output))
		}
	}
	return fmt.Errorf("gsd discovery exceeded interactive step limit")
}

func gsdInternalAnswerCommand(answer string) string {
	payload, err := json.Marshal(map[string]interface{}{
		"action": "new_project_answer",
		"answer": answer,
	})
	if err != nil {
		return `/plugin run gsd {"action":"new_project_answer","answer":""}`
	}
	return "/plugin run gsd " + string(payload)
}

func gsdOutputHasInteractivePrompt(output string) bool {
	_, ok := parseGSDDiscoveryPrompt(output)
	return ok
}

func shouldRunDoctorLive(input string, output string) bool {
	lower := strings.ToLower(strings.TrimSpace(input))
	if !strings.HasPrefix(lower, "/doctor") {
		return false
	}
	fields := strings.Fields(lower)
	if len(fields) >= 2 && (fields[1] == "help" || fields[1] == "--help" || fields[1] == "-h") {
		return false
	}
	trimmed := strings.TrimSpace(output)
	if !strings.Contains(trimmed, "Session diagnostics") || !strings.Contains(trimmed, "Issues file") {
		return false
	}
	if strings.Contains(trimmed, "Status           missing") || strings.Contains(trimmed, "no grouped tool-error issues") {
		return false
	}
	return strings.Contains(trimmed, "Status           warning") || strings.Contains(trimmed, "grouped tool-error issues")
}

func buildDoctorLivePrompt(command string, output string) string {
	var b strings.Builder
	b.WriteString("Start live TasteCode doctor diagnostics repair now.\n\n")
	b.WriteString("The user ran: ")
	b.WriteString(strings.TrimSpace(command))
	b.WriteString("\n\nDoctor returned this diagnostics status:\n")
	b.WriteString(strings.TrimSpace(output))
	b.WriteString("\n\nYour task:\n")
	b.WriteString("- Do not only summarize the doctor output. Move the reported ~/.tastecode/doctor session issue into the active conversation and start fixing it now.\n")
	b.WriteString("- Read the referenced issues.json and events.jsonl files, then inspect the current repository/workspace paths implicated by the tool error.\n")
	b.WriteString("- Identify the repeated failure's root cause from the latest input, latest output, normalized error, fingerprint, tool name, and workspace root.\n")
	b.WriteString("- Apply only safe, local, targeted fixes when the cause is in this repository or TasteCode command/runtime code. If the issue is credentials, unavailable external service, a user command error, or unsafe to auto-fix, explain exactly why and provide the next command/user action.\n")
	b.WriteString("- Update the doctor fix_status.json file in the same diagnostics directory with status, fixed_issue/fixed_issues, updated_at, verification evidence, changed files, and remaining work when possible.\n")
	b.WriteString("- Run focused verification commands or tests for any code changes. Re-run /doctor or explain how the user can confirm the issue count stops increasing.\n")
	b.WriteString("- Finish with what was fixed, files changed, verification results, and any residual manual steps.\n")
	return b.String()
}

func shouldRunSuperpowerLive(input string, output string) bool {
	if !isSuperpowerSlashCommand(input) {
		return false
	}
	prompt := extractSuperpowerPrompt(output)
	if strings.TrimSpace(prompt) == "" {
		return false
	}
	fields := strings.Fields(strings.ToLower(strings.TrimSpace(input)))
	if len(fields) < 2 {
		return false
	}
	switch fields[1] {
	case "run", "use", "skill", "bootstrap":
		return true
	default:
		// The shortcut treats an unknown first argument as a skill name.
		return fields[1] != "guide" && fields[1] != "list" && fields[1] != "search" && fields[1] != "find" && fields[1] != "load" && fields[1] != "show" && fields[1] != "read"
	}
}

func extractSuperpowerPrompt(output string) string {
	if prompt := extractSuperpowerPromptFromJSON(output); prompt != "" {
		return prompt
	}
	for offset := 0; offset < len(output); {
		index := strings.Index(output[offset:], "{")
		if index < 0 {
			break
		}
		offset += index
		if prompt := extractSuperpowerPromptFromJSON(output[offset:]); prompt != "" {
			return prompt
		}
		offset++
	}
	return ""
}

func extractSuperpowerPromptFromJSON(output string) string {
	var decoded struct {
		OK    bool `json:"ok"`
		Skill *struct {
			Prompt string `json:"prompt"`
		} `json:"skill"`
	}
	decoder := json.NewDecoder(strings.NewReader(strings.TrimSpace(output)))
	if err := decoder.Decode(&decoded); err != nil {
		return ""
	}
	if !decoded.OK || decoded.Skill == nil {
		return ""
	}
	return strings.TrimSpace(decoded.Skill.Prompt)
}

func buildSuperpowerLivePrompt(command string, output string) string {
	prompt := extractSuperpowerPrompt(output)
	if prompt == "" {
		prompt = strings.TrimSpace(output)
	}
	var b strings.Builder
	b.WriteString("Start live Superpower mode now.\n\n")
	b.WriteString("The user ran: ")
	b.WriteString(strings.TrimSpace(command))
	b.WriteString("\n\n")
	b.WriteString("Use the bundled Superpowers skill content below as the active workflow guidance. User instructions, repository instructions, and local TasteCode safety rules remain higher priority when they conflict.\n\n")
	b.WriteString(prompt)
	b.WriteString("\n\nTasteCode adaptation:\n")
	b.WriteString("- Treat this as a real skill invocation, not a static summary. Apply the skill to the user's task now.\n")
	b.WriteString("- Map Claude/Codex/Gemini-specific tool names in the upstream skill to the available TasteCode tools and slash commands.\n")
	b.WriteString("- If the skill requires a prerequisite skill, explicitly load or apply that prerequisite before continuing.\n")
	b.WriteString("- If the skill has hard gates, respect them and ask only the next required question instead of jumping to implementation.\n")
	b.WriteString("- If no task/context was provided, start with the bootstrap guidance and ask one focused question about what the user wants to build or fix.\n")
	return b.String()
}

func shouldRunGSDAutonomousLive(input string, output string) bool {
	lower := strings.ToLower(strings.TrimSpace(input))
	if !(strings.HasPrefix(lower, "/gsd start") ||
		strings.HasPrefix(lower, "/gsd run-auto") ||
		strings.HasPrefix(lower, "/gsd autonomous") ||
		strings.HasPrefix(lower, "/gsd action=autonomous_start") ||
		strings.HasPrefix(lower, "/gsd next") ||
		strings.HasPrefix(lower, "/gsd continue") ||
		strings.HasPrefix(lower, "/gsd resume") ||
		strings.HasPrefix(lower, "/gsd begin")) {
		return false
	}
	trimmed := strings.TrimSpace(output)
	if strings.Contains(trimmed, "Status          complete") {
		return false
	}
	return strings.HasPrefix(trimmed, "GSD autonomous start") ||
		strings.HasPrefix(trimmed, "GSD next") ||
		strings.HasPrefix(trimmed, "GSD begin phase")
}

func shouldRunGSDImproveLive(input string, output string) bool {
	lower := strings.ToLower(strings.TrimSpace(input))
	if !(strings.HasPrefix(lower, "/gsd improve") ||
		strings.HasPrefix(lower, "/gsd improvement") ||
		strings.HasPrefix(lower, "/gsd improve-project") ||
		strings.HasPrefix(lower, "/gsd improve_project") ||
		strings.HasPrefix(lower, "/gsd action=improve") ||
		strings.HasPrefix(lower, "/gsd action=autonomous_improve") ||
		strings.HasPrefix(lower, "/gsd action=improve_project")) {
		return false
	}
	trimmed := strings.TrimSpace(output)
	if strings.Contains(trimmed, "Status          complete") {
		return false
	}
	return strings.HasPrefix(trimmed, "GSD improve")
}

func shouldRunGSDWebsiteCopyLive(input string, output string) bool {
	lower := strings.ToLower(strings.TrimSpace(input))
	if !(strings.HasPrefix(lower, "/gsd copy") ||
		strings.HasPrefix(lower, "/gsd copy-website") ||
		strings.HasPrefix(lower, "/gsd copy_site") ||
		strings.HasPrefix(lower, "/gsd website-copy") ||
		strings.HasPrefix(lower, "/gsd site-copy") ||
		strings.HasPrefix(lower, "/gsd clone-website") ||
		strings.HasPrefix(lower, "/gsd reference-website") ||
		strings.HasPrefix(lower, "/gsd action=copy") ||
		strings.HasPrefix(lower, "/gsd action=copy_website") ||
		strings.HasPrefix(lower, "/gsd action=copy_site") ||
		strings.HasPrefix(lower, "/gsd action=website_copy") ||
		strings.HasPrefix(lower, "/gsd action=site_copy") ||
		strings.HasPrefix(lower, "/gsd action=clone_website") ||
		strings.HasPrefix(lower, "/gsd action=reference_website")) {
		return false
	}
	trimmed := strings.TrimSpace(output)
	return strings.HasPrefix(trimmed, "GSD website copy") &&
		!strings.Contains(trimmed, "Status          complete")
}

func shouldRunGSDDebugLive(input string, output string) bool {
	lower := strings.ToLower(strings.TrimSpace(input))
	if !(strings.HasPrefix(lower, "/gsd debug") ||
		strings.HasPrefix(lower, "/gsd debugger") ||
		strings.HasPrefix(lower, "/gsd action=debug") ||
		strings.HasPrefix(lower, "/gsd action=debugger")) {
		return false
	}
	if strings.HasPrefix(lower, "/gsd debug list") ||
		strings.HasPrefix(lower, "/gsd debug status") ||
		strings.HasPrefix(lower, "/gsd debugger list") ||
		strings.HasPrefix(lower, "/gsd debugger status") {
		return false
	}
	trimmed := strings.TrimSpace(output)
	if !strings.HasPrefix(trimmed, "GSD debug") {
		return false
	}
	return !strings.Contains(trimmed, "Mode            list") &&
		!strings.Contains(trimmed, "Mode            status")
}

func shouldRunGSDCodebaseMapLive(input string, output string) bool {
	lower := strings.ToLower(strings.TrimSpace(input))
	if !(strings.HasPrefix(lower, "/gsd explore") ||
		strings.HasPrefix(lower, "/gsd scan") ||
		strings.HasPrefix(lower, "/gsd map") ||
		strings.HasPrefix(lower, "/gsd map-codebase") ||
		strings.HasPrefix(lower, "/gsd codebase") ||
		strings.HasPrefix(lower, "/gsd init-codebase") ||
		strings.HasPrefix(lower, "/gsd codebase-init") ||
		strings.HasPrefix(lower, "/gsd action=explore") ||
		strings.HasPrefix(lower, "/gsd action=scan") ||
		strings.HasPrefix(lower, "/gsd action=map") ||
		strings.HasPrefix(lower, "/gsd action=explore_codebase") ||
		strings.HasPrefix(lower, "/gsd action=map_codebase") ||
		strings.HasPrefix(lower, "/gsd action=codebase_explore")) {
		return false
	}
	return strings.HasPrefix(strings.TrimSpace(output), "GSD codebase explore")
}

func buildGSDCodebaseMapLivePrompt(command string, output string) string {
	var b strings.Builder
	b.WriteString("Start live GSD codebase mapping now.\n\n")
	b.WriteString("The user ran: ")
	b.WriteString(strings.TrimSpace(command))
	b.WriteString("\n\nGSD returned this deterministic first-pass codebase scan:\n")
	b.WriteString(strings.TrimSpace(output))
	b.WriteString("\n\nYour task:\n")
	b.WriteString("- Do not only summarize the GSD output and do not stop at the static first-pass scan. Perform live codebase exploration now so the TUI shows assistant/tool activity.\n")
	b.WriteString("- Call codebase_explore first with the user's focus/flags to get a structured evidence map, then use targeted shell, read_file, grep_search, LSP, or graph follow-ups for gaps.\n")
	b.WriteString("- Use available shell, file, search, git, LSP, knowledge graph, agent, worker, and team tools to inspect real project files and current workspace state.\n")
	b.WriteString("- Refresh or deepen `.planning/codebase/` with evidence-backed findings. Keep the seven standard documents: STACK.md, STRUCTURE.md, ARCHITECTURE.md, INTEGRATIONS.md, TESTING.md, CONVENTIONS.md, and CONCERNS.md.\n")
	b.WriteString("- Prefer graph preflight when available: knowledge_graph_status, knowledge_graph_update if stale/missing and allowed, then knowledge_graph_architecture and knowledge_graph_related_context for likely entry points and important symbols.\n")
	b.WriteString("- If subagent/team tools are available, map in focused lanes: tech stack and integrations, architecture and structure, quality/testing conventions, and concerns/risks. Otherwise map sequentially in-context.\n")
	b.WriteString("- Include concrete file paths, commands, tests, package manifests, entry points, important modules, dependencies, runtime assumptions, TODO/FIXME evidence, and verification gaps.\n")
	b.WriteString("- Respect the user's focus/flags from the command. For existing documents, refresh stale or shallow sections rather than blindly preserving static content.\n")
	b.WriteString("- Finish with a concise summary of what was mapped, documents changed, confidence level, and recommended next GSD command.\n")
	return b.String()
}

func buildGSDDebugLivePrompt(command string, output string) string {
	var b strings.Builder
	b.WriteString("Start live GSD debugging now.\n\n")
	b.WriteString("The user ran: ")
	b.WriteString(strings.TrimSpace(command))
	b.WriteString("\n\nGSD returned this debug state and execution guidance:\n")
	b.WriteString(strings.TrimSpace(output))
	b.WriteString("\n\nYour task:\n")
	b.WriteString("- Do not only summarize the GSD debug output. Start investigating the issue immediately from the user's description.\n")
	b.WriteString("- Treat the issue text as the initial symptom report. Infer likely reproduction paths from the workspace, routing, tests, logs, config, and recent planning artifacts.\n")
	b.WriteString("- Use available shell, file, search, git, knowledge graph, and runtime tools so the TUI shows live assistant/tool/edit activity.\n")
	b.WriteString("- Create or update a .planning/debug/<slug>.md session file with symptoms, hypotheses, evidence, eliminated causes, fix attempt, verification commands, and residual risks.\n")
	b.WriteString("- Run a graph preflight before broad reads when knowledge graph tools are available: knowledge_graph_status, knowledge_graph_update if the graph or embeddings are stale/missing and allowed, then knowledge_graph_related_context or knowledge_graph_review_context for likely affected files.\n")
	b.WriteString("- Follow a scientific debugging loop: reproduce or localize the failure, form hypotheses, test them, eliminate wrong causes, implement the smallest fix, and verify with targeted regression checks.\n")
	b.WriteString("- Ask the user only when a required external input is impossible to infer or reproduce locally. Do not ask generic setup questions before first analysis.\n")
	b.WriteString("- If the issue is fixed, record the fix and verification in the debug session. Do not reopen or mark roadmap phases incomplete just to debug a completed roadmap.\n")
	return b.String()
}

func buildGSDImproveLivePrompt(command string, output string) string {
	var b strings.Builder
	b.WriteString("Start live GSD autonomous project improvement now.\n\n")
	b.WriteString("The user ran: ")
	b.WriteString(strings.TrimSpace(command))
	b.WriteString("\n\nGSD returned this improvement state and execution guidance:\n")
	b.WriteString(strings.TrimSpace(output))
	b.WriteString("\n\nYour task:\n")
	b.WriteString("- Do not only summarize the GSD output. Start analyzing the project and building the selected improvement loop now.\n")
	b.WriteString("- Treat the provided objective as a seed, not a final answer. If no objective is specific enough, generate 3-5 candidate improvements from current project context, planning docs, code health, recent changes, and user value.\n")
	b.WriteString("- Use available shell, file, search, git, plugin, knowledge graph, agent, worker, and team tools so the TUI shows live assistant/tool/edit activity.\n")
	b.WriteString("- Run a graph preflight before broad reads when knowledge graph tools are available: knowledge_graph_status, knowledge_graph_update if the graph or embeddings are stale/missing and allowed, knowledge_graph_architecture, then knowledge_graph_related_context for likely improvement areas.\n")
	b.WriteString("- Use role perspectives explicitly: researcher for project and codebase facts, business analyst for user value, system engineer for runtime and operational constraints, software architect for design and tech stack fit, executor for implementation, QA for verification, and reviewer for code quality.\n")
	b.WriteString("- Pick one high-confidence objective using value, evidence, risk, effort, and fit. Ask the user only for an irreversible product choice or unavailable external information.\n")
	b.WriteString("- Create or update improvement artifacts in the referenced improvement directory: IDEAS.md, OBJECTIVE.md, PLAN.md, EXECUTION.md, QA.md, REVIEW.md, and SUMMARY.md as appropriate.\n")
	b.WriteString("- Keep implementation small and verifiable. If the improvement is too large for one session, add or update a ROADMAP.md phase and then use GSD autonomous execution for that phase.\n")
	b.WriteString("- Run tests or targeted checks, then do QA and review. Record commands, file evidence, defects found/fixed, residual risks, and satisfied/blocked/unverified status.\n")
	b.WriteString("- Finish by summarizing the chosen idea, files changed, verification evidence, and any follow-up phase or task created.\n")
	return b.String()
}

func buildGSDWebsiteCopyLivePrompt(command string, output string) string {
	var b strings.Builder
	b.WriteString("Start live GSD website copy implementation now.\n\n")
	b.WriteString("The user ran: ")
	b.WriteString(strings.TrimSpace(command))
	b.WriteString("\n\nGSD returned this website copy session state and execution guidance:\n")
	b.WriteString(strings.TrimSpace(output))
	b.WriteString("\n\nYour task:\n")
	b.WriteString("- Do not only summarize the GSD output. Start analyzing the referenced website and current project now so the TUI shows assistant/tool/edit activity.\n")
	b.WriteString("- If the source URL is missing, ask one focused question for the URL. Otherwise attempt live analysis first using available web_fetch, web_search, shell/curl, file, search, git, LSP, knowledge graph, agent, worker, and team tools.\n")
	b.WriteString("- Fidelity target: make the implementation as similar as possible to the provided URL for layout, visual hierarchy, typography, spacing, color, component shape, motion, responsive behavior, interaction states, and feature flow.\n")
	b.WriteString("- Capture the reference before implementing: fetch the URL, inspect HTML/CSS/assets, and use browser automation or screenshots when available for desktop and mobile viewports. If browser tooling is unavailable, use web_fetch/curl output and record the limitation in the copy session.\n")
	b.WriteString("- Treat the website as a public reference for UX intent, information architecture, responsive layout, visual rhythm, style tokens, interaction states, accessibility cues, and feature behavior. Build a close original reproduction of the experience, not just a loose inspiration.\n")
	b.WriteString("- Do not copy proprietary source code, private assets, logos, trademarks, or protected copy unless the user explicitly owns or has rights to them. Recreate visuals with original code/assets or clearly replace restricted brand assets while preserving structure and visual intent.\n")
	b.WriteString("- Inspect the local codebase before changing files. Reuse the existing stack, routes, components, styling system, data flow, tests, and conventions whenever possible.\n")
	b.WriteString("- Create or update the referenced .planning/copy/<run>/COPY.md session with source analysis, screenshots or capture notes, style tokens, layout/component map, feature map, implementation plan, QA evidence, review findings, and residual fidelity gaps.\n")
	b.WriteString("- Implement the most relevant high-fidelity vertical slice first. Preserve the target page's information density, section order, breakpoints, hover/focus/empty/loading/error states, and animation timing where feasible.\n")
	b.WriteString("- Run targeted tests, lint/build checks, and visual or responsive verification where available. For frontend work, start the dev server and compare screenshots against the reference at desktop and mobile sizes; iterate on visible differences before final.\n")
	b.WriteString("- Finish with files changed, reference captures used, what was reproduced closely, verification evidence, and remaining gaps from the source website.\n")
	return b.String()
}

func buildGSDAutonomousLivePrompt(command string, output string) string {
	var b strings.Builder
	b.WriteString("Continue live GSD autonomous execution now.\n\n")
	b.WriteString("The user ran: ")
	b.WriteString(strings.TrimSpace(command))
	b.WriteString("\n\nGSD returned this phase state and execution guidance:\n")
	b.WriteString(strings.TrimSpace(output))
	b.WriteString("\n\nYour task:\n")
	b.WriteString("- Do not only summarize the GSD output. Start executing the current phase.\n")
	b.WriteString("- Use available shell, file, search, and plugin tools so the TUI shows live assistant/tool/edit activity.\n")
	b.WriteString("- Read the referenced planning and phase files before changing code.\n")
	b.WriteString("- Run a graph preflight before broad reads: knowledge_graph_status, knowledge_graph_update when the graph or embeddings are stale/missing and allowed, knowledge_graph_architecture for architecture/discovery, then knowledge_graph_related_context for the current task. Use knowledge_graph_impact and knowledge_graph_review_context for QA and review.\n")
	b.WriteString("- Treat GSD as having no local token budget cap for phase progress, but allow automatic context compaction when provider context pressure becomes high. Persist current progress into the phase artifacts and continue from the saved GSD state instead of stopping.\n")
	b.WriteString("- Implement the phase work in small verifiable steps.\n")
	b.WriteString("- Create or update phase artifacts in the phase directory: CONTEXT.md, PLAN.md, SUMMARY.md, and VERIFICATION.md as appropriate.\n")
	b.WriteString("- Run QA and code review checks for developed features before final verification when the relevant agents/tools are available. Require evidence for each plan item: files checked, commands run, result, residual risks, and satisfied/blocked/unverified status.\n")
	b.WriteString("- Do not claim absolute \"no bugs\". A phase can pass only when no blocking defects, failed checks, or unverified critical requirements remain in the reviewed scope.\n")
	b.WriteString("- When the phase is genuinely complete and verified, call the GSD plugin with action=complete_phase for the current phase, then action=autonomous_next.\n")
	b.WriteString("- If blocked by missing credentials, external access, or an irreversible product decision, ask one focused question.\n")
	return b.String()
}

func parseGSDDiscoveryPrompt(output string) (gsdDiscoveryPrompt, bool) {
	lines := strings.Split(output, "\n")
	var prompt gsdDiscoveryPrompt
	inOptions := false
	status := ""
	field := ""
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "Status") {
			status = strings.TrimSpace(strings.TrimPrefix(trimmed, "Status"))
			inOptions = false
			continue
		}
		if strings.HasPrefix(trimmed, "Discovery field") {
			field = strings.TrimSpace(strings.TrimPrefix(trimmed, "Discovery field"))
			inOptions = false
			continue
		}
		if strings.HasPrefix(trimmed, "Ask") {
			prompt.Question = strings.TrimSpace(strings.TrimPrefix(trimmed, "Ask"))
			inOptions = false
			continue
		}
		if trimmed == "Recommended answers" {
			inOptions = true
			continue
		}
		if inOptions {
			if !strings.HasPrefix(trimmed, "- ") {
				inOptions = false
				continue
			}
			option := strings.TrimSpace(strings.TrimPrefix(trimmed, "- "))
			option = stripNumberedAnswerPrefix(option)
			if option != "" {
				prompt.Options = append(prompt.Options, option)
			}
		}
	}
	prompt.Direct = status == "planning_choice" || field == "planning_strategy"
	prompt.Multiple = !prompt.Direct
	return prompt, prompt.Question != "" && len(prompt.Options) > 0
}

func sanitizeGSDDiscoveryOutput(output string) string {
	lines := strings.Split(output, "\n")
	sanitized := make([]string, 0, len(lines))
	inStaticOptions := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "Ask") {
			sanitized = append(sanitized, "  Ask             generating with provider...")
			inStaticOptions = false
			continue
		}
		if trimmed == "Recommended answers" {
			sanitized = append(sanitized, "  Recommended answers")
			sanitized = append(sanitized, "    generating with provider...")
			inStaticOptions = true
			continue
		}
		if inStaticOptions {
			if strings.HasPrefix(trimmed, "- ") {
				continue
			}
			inStaticOptions = false
		}
		sanitized = append(sanitized, line)
	}
	return strings.TrimRight(strings.Join(sanitized, "\n"), "\n")
}

func generateGSDDiscoveryPrompt(ctx context.Context, client *api.Client, renderedState string, prompt gsdDiscoveryPrompt) (gsdDiscoveryPrompt, error) {
	if client == nil {
		return gsdDiscoveryPrompt{}, fmt.Errorf("generate gsd discovery prompt: provider client is not available")
	}
	agentPrompt := buildGSDDiscoveryAgentPrompt(renderedState, prompt)
	temperature := 0.2
	var lastErr error
	errorAttempts := 0
	for attempt := 1; ; attempt++ {
		text, err := client.GenerateText(ctx, []types.ConversationMessage{
			types.NewUserText(agentPrompt),
		}, api.SendOptions{
			MaxTokens:   gsdQuestionMaxTokens,
			Temperature: &temperature,
		})
		if err != nil {
			lastErr = err
			errorAttempts++
			if errorAttempts >= gsdQuestionGenerationErrorAttempts {
				return gsdDiscoveryPrompt{}, fmt.Errorf("generate gsd discovery prompt after %d provider errors: %w", errorAttempts, lastErr)
			}
		} else {
			errorAttempts = 0
			generated, ok := parseGeneratedGSDDiscoveryPrompt(text)
			if ok {
				return generated, nil
			}
		}
		select {
		case <-ctx.Done():
			return gsdDiscoveryPrompt{}, ctx.Err()
		case <-time.After(gsdQuestionRetryBackoff(attempt)):
		}
	}
}

func generateGSDDiscoveryQuestion(ctx context.Context, client *api.Client, renderedState string, prompt gsdDiscoveryPrompt) (string, error) {
	generated, err := generateGSDDiscoveryPrompt(ctx, client, renderedState, prompt)
	if err != nil {
		return "", err
	}
	return generated.Question, nil
}

func parseGeneratedGSDDiscoveryPrompt(value string) (gsdDiscoveryPrompt, bool) {
	value = strings.TrimSpace(value)
	value = strings.Trim(value, "`")
	if strings.HasPrefix(value, "json") {
		value = strings.TrimSpace(strings.TrimPrefix(value, "json"))
	}
	start := strings.Index(value, "{")
	end := strings.LastIndex(value, "}")
	if start >= 0 && end > start {
		value = value[start : end+1]
	}
	var payload struct {
		Question           string   `json:"question"`
		RecommendedAnswers []string `json:"recommended_answers"`
		Options            []string `json:"options"`
	}
	if err := json.Unmarshal([]byte(value), &payload); err == nil {
		options := payload.RecommendedAnswers
		if len(options) == 0 {
			options = payload.Options
		}
		prompt := gsdDiscoveryPrompt{
			Question: cleanGeneratedGSDQuestion(payload.Question),
			Options:  cleanGeneratedGSDOptions(options),
		}
		return prompt, prompt.Question != "" && len(prompt.Options) > 0
	}
	question := cleanGeneratedGSDQuestion(value)
	if question == "" {
		return gsdDiscoveryPrompt{}, false
	}
	return gsdDiscoveryPrompt{Question: question}, false
}

func cleanGeneratedGSDOptions(options []string) []string {
	cleaned := make([]string, 0, len(options))
	seen := make(map[string]struct{}, len(options))
	for _, option := range options {
		option = cleanGeneratedGSDQuestion(option)
		option = strings.TrimSuffix(option, "?")
		option = strings.TrimSpace(option)
		if option == "" {
			continue
		}
		key := strings.ToLower(option)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		cleaned = append(cleaned, option)
		if len(cleaned) == 3 {
			break
		}
	}
	return cleaned
}

func gsdQuestionRetryBackoff(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	if attempt > 10 {
		attempt = 10
	}
	return time.Duration(attempt) * gsdQuestionRetryDelay
}

func buildGSDDiscoveryAgentPrompt(renderedState string, prompt gsdDiscoveryPrompt) string {
	var b strings.Builder
	b.WriteString("You are a product planning agent inside TasteCode GSD new-project discovery.\n")
	b.WriteString("Create the next user-facing discovery prompt by reasoning from the objective, current discovery field, progress, and clarification.\n")
	b.WriteString("Generate both the question and 2-3 recommended answers from the project context. Do not reuse static questionnaire text or static recommendations.\n")
	b.WriteString("Output only compact JSON with this schema: {\"question\":\"...\",\"recommended_answers\":[\"...\",\"...\"]}. No markdown.\n")
	b.WriteString("The question must be concise and specific. Each recommended answer must be a plausible answer the user could select, specific to this project. The user may select one or more recommended answers.\n\n")
	b.WriteString("Current rendered GSD state:\n")
	b.WriteString(strings.TrimSpace(removeStaticGSDDiscoveryLines(renderedState)))
	return b.String()
}

func buildGSDQuestionAgentPrompt(renderedState string, prompt gsdDiscoveryPrompt) string {
	return buildGSDDiscoveryAgentPrompt(renderedState, prompt)
}

func removeStaticGSDDiscoveryLines(output string) string {
	lines := strings.Split(output, "\n")
	filtered := make([]string, 0, len(lines))
	inStaticOptions := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "Ask") {
			inStaticOptions = false
			continue
		}
		if trimmed == "Recommended answers" {
			inStaticOptions = true
			continue
		}
		if inStaticOptions {
			if strings.HasPrefix(trimmed, "- ") {
				continue
			}
			inStaticOptions = false
		}
		filtered = append(filtered, line)
	}
	return strings.TrimRight(strings.Join(filtered, "\n"), "\n")
}

func removeStaticGSDAskLine(output string) string {
	lines := strings.Split(output, "\n")
	filtered := make([]string, 0, len(lines))
	for _, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "Ask") {
			continue
		}
		filtered = append(filtered, line)
	}
	return strings.TrimRight(strings.Join(filtered, "\n"), "\n")
}

func cleanGeneratedGSDQuestion(value string) string {
	value = strings.TrimSpace(value)
	value = strings.Trim(value, "`")
	lines := strings.Split(value, "\n")
	cleaned := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		line = strings.TrimPrefix(line, "- ")
		line = strings.TrimPrefix(line, "* ")
		line = strings.TrimSpace(line)
		if line != "" {
			cleaned = append(cleaned, line)
		}
	}
	value = strings.Join(cleaned, " ")
	value = strings.Trim(value, "\"'")
	return strings.TrimSpace(value)
}

func stripNumberedAnswerPrefix(value string) string {
	value = strings.TrimSpace(value)
	for idx, r := range value {
		if r < '0' || r > '9' {
			if r == '.' || r == ')' {
				return strings.TrimSpace(value[idx+1:])
			}
			return value
		}
	}
	return value
}

func askGSDDiscoveryAnswerViaTUI(ctx context.Context, prompt gsdDiscoveryPrompt, emit tui.BubbleREPLEmit) (string, error) {
	reply := make(chan string, 1)
	emit(tui.BubbleREPLStreamEvent{Ask: &tui.BubbleREPLAskPrompt{
		Question: prompt.Question,
		Options:  prompt.Options,
		Multiple: prompt.Multiple,
		Reply:    reply,
	}})
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case answer := <-reply:
		return resolveAskUserQuestionAnswer(answer, prompt.Options), nil
	}
}

type tuiPermissionPrompter struct {
	mu     sync.Mutex
	denied string
	emit   func() tui.BubbleREPLEmit
}

func (p *tuiPermissionPrompter) Decide(req *runtimepkg.PermissionRequest) runtimepkg.PermissionPromptDecision {
	if p == nil || req == nil {
		return runtimepkg.PromptDeny
	}
	emit := tui.BubbleREPLEmit(nil)
	if p.emit != nil {
		emit = p.emit()
	}
	if emit == nil {
		p.setDenied("permission escalation requires interactive approval, but the TUI prompt is not available")
		return runtimepkg.PromptDeny
	}

	reply := make(chan string, 1)
	emit(tui.BubbleREPLStreamEvent{Ask: &tui.BubbleREPLAskPrompt{
		Question: permissionPromptQuestion(req),
		Options:  []string{"Allow", "Deny"},
		Reply:    reply,
	}})
	answer := strings.ToLower(strings.TrimSpace(<-reply))
	switch answer {
	case "1", "allow", "allowed", "approve", "approved", "yes", "y":
		p.setDenied("")
		return runtimepkg.PromptAllow
	default:
		p.setDenied("permission denied by user")
		return runtimepkg.PromptDeny
	}
}

func (p *tuiPermissionPrompter) GetDeniedReason() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.denied
}

func (p *tuiPermissionPrompter) setDenied(reason string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.denied = reason
}

func (p *tuiPermissionPrompter) FormatDenyReason(toolName, ruleRaw string) string {
	return "Permission to use " + toolName + " has been denied by rule '" + ruleRaw + "'"
}

func (p *tuiPermissionPrompter) FormatHookDenied(toolName string) string {
	return "tool '" + toolName + "' denied by hook"
}

func (p *tuiPermissionPrompter) FormatHookAskReason(toolName string) string {
	return "tool '" + toolName + "' requires approval due to hook guidance"
}

func (p *tuiPermissionPrompter) FormatAskReason(toolName, ruleRaw string) string {
	return "tool '" + toolName + "' requires approval due to ask rule '" + ruleRaw + "'"
}

func (p *tuiPermissionPrompter) FormatEscalationReason(toolName, currentMode, requiredMode string) string {
	return "tool '" + toolName + "' requires approval to escalate from " + currentMode + " to " + requiredMode
}

func (p *tuiPermissionPrompter) FormatDefaultDenied(toolName, requiredMode, currentMode string) string {
	return "tool '" + toolName + "' requires " + requiredMode + " permission; current mode is " + currentMode
}

func permissionPromptQuestion(req *runtimepkg.PermissionRequest) string {
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		reason = "This tool requires approval."
	}
	return fmt.Sprintf("%s\n\nTool: %s\nCurrent mode: %s\nRequired mode: %s",
		reason,
		req.ToolName,
		runtimePermissionModeLabel(req.CurrentMode),
		runtimePermissionModeLabel(req.RequiredMode),
	)
}

func runtimePermissionModeLabel(mode runtimepkg.PermissionMode) string {
	switch mode {
	case runtimepkg.PermissionReadOnly:
		return "read-only"
	case runtimepkg.PermissionWorkspaceWrite:
		return "workspace-write"
	case runtimepkg.PermissionDangerFull:
		return "danger-full-access"
	case runtimepkg.PermissionPrompt:
		return "prompt"
	case runtimepkg.PermissionAllow:
		return "allow"
	default:
		return string(mode)
	}
}

type askUserQuestionParams struct {
	Question string   `json:"question"`
	Options  []string `json:"options,omitempty"`
}

func parseAskUserQuestionInput(input string) (askUserQuestionParams, error) {
	var params askUserQuestionParams
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		params.Question = strings.TrimSpace(input)
	}
	if strings.TrimSpace(params.Question) == "" {
		return askUserQuestionParams{}, fmt.Errorf("ask_user_question requires a question")
	}
	return params, nil
}

func resolveAskUserQuestionAnswer(answer string, options []string) string {
	answer = strings.TrimSpace(answer)
	if len(options) == 0 {
		return answer
	}
	if strings.ContainsAny(answer, ",;") {
		parts := strings.FieldsFunc(answer, func(r rune) bool {
			return r == ',' || r == ';'
		})
		resolved := make([]string, 0, len(parts))
		for _, part := range parts {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			resolved = append(resolved, resolveAskUserQuestionAnswer(part, options))
		}
		if len(resolved) > 0 {
			return strings.Join(resolved, "; ")
		}
	}
	if idx, err := strconv.Atoi(answer); err == nil && idx >= 1 && idx <= len(options) {
		return options[idx-1]
	}
	return answer
}

func toJSONString(value interface{}) (string, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

var directCreateFilePattern = regexp.MustCompile(`(?i)^\s*(?:create|write|make)\s+(.+?)\s+(?:with\s+content|content)\s+([\s\S]+?)\s*$`)

func handleDirectFileRequest(ctx context.Context, cwd string, mode config.PermissionMode, input string) (bool, string, error) {
	matches := directCreateFilePattern.FindStringSubmatch(input)
	if matches == nil {
		return false, "", nil
	}
	if mode == config.PermissionReadOnly {
		return true, "", fmt.Errorf("write_file requires workspace-write permission")
	}

	path := cleanDirectFilePath(matches[1])
	content := cleanDirectFileContent(matches[2])
	if path == "" {
		return true, "", fmt.Errorf("write_file requires a path")
	}

	payload, err := json.Marshal(map[string]string{
		"path":    path,
		"content": content,
	})
	if err != nil {
		return true, "", err
	}
	if _, err := runtimepkg.NewToolExecutor(cwd).Execute(ctx, "write_file", string(payload)); err != nil {
		return true, "", err
	}
	return true, fmt.Sprintf("Created %s", path), nil
}

func cleanDirectFilePath(path string) string {
	path = strings.TrimSpace(path)
	path = strings.Trim(path, "`\"'")
	path = strings.TrimSpace(path)
	path = strings.TrimSuffix(path, " file")
	return strings.TrimSpace(path)
}

func cleanDirectFileContent(content string) string {
	content = strings.TrimSpace(content)
	return strings.Trim(content, "`\"'")
}

func formatConnectedLine(model, provider string) string {
	return fmt.Sprintf("Connected: %s via %s", model, provider)
}

func checkProviderHealth(parent context.Context, client *api.Client) (string, string) {
	if client == nil {
		return "unavailable", "api client is nil"
	}
	ctx, cancel := context.WithTimeout(parent, 3*time.Second)
	defer cancel()
	if err := client.CheckHealth(ctx); err != nil {
		return "unavailable", err.Error()
	}
	return "connected", ""
}

func runtimePermissionMode(mode config.PermissionMode) runtimepkg.PermissionMode {
	switch mode {
	case config.PermissionReadOnly:
		return runtimepkg.PermissionReadOnly
	case config.PermissionWorkspaceWrite:
		return runtimepkg.PermissionWorkspaceWrite
	case config.PermissionDangerFullAccess:
		return runtimepkg.PermissionDangerFull
	default:
		return runtimepkg.PermissionDangerFull
	}
}

func configPermissionModeFromRuntime(mode runtimepkg.PermissionMode) config.PermissionMode {
	switch mode {
	case runtimepkg.PermissionReadOnly:
		return config.PermissionReadOnly
	case runtimepkg.PermissionDangerFull:
		return config.PermissionDangerFullAccess
	default:
		return config.PermissionDangerFullAccess
	}
}

func runtimeMaxIterations(cfg *config.RuntimeFeatureConfig) int {
	if cfg != nil && cfg.MaxIterations > 0 {
		return cfg.MaxIterations
	}
	return runtimepkg.DefaultMaxIterations()
}

func runtimeAutoCompactionThreshold(cfg *config.RuntimeFeatureConfig) uint32 {
	if cfg != nil && cfg.Compaction.InputTokenThreshold > 0 {
		return uint32(cfg.Compaction.InputTokenThreshold)
	}
	return runtimepkg.DefaultAutoCompactionThreshold()
}

func runtimeParallelismConfig(cfg *config.RuntimeFeatureConfig) runtimepkg.ParallelismConfig {
	if cfg == nil {
		return runtimepkg.DetectParallelism()
	}
	perf := cfg.Performance
	enabled := true
	if perf.Auto != nil {
		enabled = *perf.Auto
	}
	return runtimepkg.ParallelismConfig{
		Enabled:                 enabled,
		ToolReadParallelism:     perf.ToolReadParallelism,
		ToolWriteParallelism:    perf.ToolWriteParallelism,
		SearchParallelism:       perf.SearchParallelism,
		ExplorerParallelism:     perf.ExplorerParallelism,
		AgentLaneParallelism:    perf.AgentLaneParallelism,
		MCPParallelismPerServer: perf.MCPParallelismPerServer,
	}
}

const defaultMCPShutdownTimeout = 2 * time.Second

func toolErrorDiagnosticsRuntimeOption(cwd string, sess *session.Session, monitor *logger.Logger) runtimepkg.Option {
	workspaceRoot := strings.TrimSpace(cwd)
	if sess != nil && strings.TrimSpace(sess.WorkspaceRoot()) != "" {
		workspaceRoot = sess.WorkspaceRoot()
	}
	if monitor == nil {
		monitor = logger.Default()
	}
	sessionID := ""
	if sess != nil {
		sessionID = sess.SessionID
	}
	return runtimepkg.WithToolErrorDiagnostics(runtimepkg.NewToolErrorDiagnosticsRecorder(runtimepkg.ToolErrorDiagnosticsOptions{
		WorkspaceRoot: workspaceRoot,
		SessionID:     sessionID,
		Logger:        monitor,
		Notify: func(notification runtimepkg.ToolErrorDiagnosticNotification) error {
			message := strings.TrimSpace(notification.Message)
			if message == "" {
				message = "TasteCode diagnostics noticed repeated tool errors. Run systematic debugging."
			}
			fmt.Fprintf(os.Stderr, "\n⚠️  %s\n", message)
			if err := notifyMacOS("TasteCode Diagnostics", "3 repeated tool errors", message); err != nil && monitor != nil {
				monitor.Error("tool.diagnostics_macos_notification_failed", err, "session_id", notification.SessionID)
			}
			return nil
		},
	}))
}

func replRuntimeOptions(
	cwd string,
	mode config.PermissionMode,
	allowedTools []string,
	monitor *logger.Logger,
	maxIterations int,
	autoCompactionThreshold uint32,
	parallelism runtimepkg.ParallelismConfig,
	askHandler runtimepkg.AskUserQuestionHandler,
	permissionPrompter runtimepkg.PermissionPrompter,
	mcpManager *mcppkg.McpServerManager,
	pluginTools []runtimepkg.PluginTool,
	pluginToolProvider func() []runtimepkg.PluginTool,
	hookConfigs []runtimepkg.HookConfig,
) []runtimepkg.Option {
	policy := replPermissionPolicy(mode, allowedTools, pluginTools)
	options := []runtimepkg.Option{
		runtimepkg.WithPermissionPolicy(policy),
		runtimepkg.WithAllowedTools(allowedTools),
		runtimepkg.WithPluginTools(pluginTools),
		runtimepkg.WithPluginToolProvider(pluginToolProvider),
		runtimepkg.WithLogger(monitor),
		runtimepkg.WithMaxIterations(maxIterations),
		runtimepkg.WithAutoCompactionThreshold(autoCompactionThreshold),
		runtimepkg.WithParallelismConfig(parallelism),
		runtimepkg.WithWorkspacePromptContext(cwd),
	}
	if permissionPrompter != nil {
		options = append(options, runtimepkg.WithPermissionPrompter(permissionPrompter))
	}
	if len(hookConfigs) > 0 {
		options = append(options, runtimepkg.WithHookRunner(runtimepkg.NewShellHookRunner(hookConfigs)))
	}
	switch {
	case askHandler != nil:
		options = append(options, runtimepkg.WithToolExecutor(runtimepkg.NewToolExecutorWithAskUserQuestionAndMCP(cwd, askHandler, mcpManager)))
	case mcpManager != nil:
		options = append(options, runtimepkg.WithToolExecutor(runtimepkg.NewToolExecutorWithMCP(cwd, mcpManager)))
	}
	return options
}

func replPermissionPolicy(mode config.PermissionMode, allowedTools []string, pluginTools []runtimepkg.PluginTool) runtimepkg.PermissionPolicy {
	policy := runtimepkg.NewPermissionPolicy(runtimePermissionMode(mode), allowedTools, nil, nil)
	for _, tool := range pluginTools {
		required, err := runtimepkg.PermissionModeFromPlugin(tool.RequiredPermission())
		if err == nil {
			policy = policy.WithToolRequirement(tool.Definition().Name, required)
		}
	}
	return policy
}

func mcpServerManagerFromConfig(collection config.McpConfigCollection, configHome string) *mcppkg.McpServerManager {
	configs, unsupported := mcpServerConfigsAndUnsupportedFromConfig(collection)
	if len(configs) == 0 && len(unsupported) == 0 {
		return nil
	}
	manager := mcppkg.NewMcpServerManagerWithUnsupported(configs, unsupported, 15_000, 60_000)
	if filepath.Base(configHome) != ".tastecode" {
		configHome = filepath.Join(configHome, ".tastecode")
	}
	_ = manager.EnableStatusPersistence(filepath.Join(configHome, "mcp-status.json"))
	return manager
}

func pluginManagerFromConfig(pluginConfig config.RuntimePluginConfig, configHome string, cwd string) (*pluginpkg.PluginManager, []pluginpkg.PluginLoadFailure) {
	if filepath.Base(configHome) != ".tastecode" {
		configHome = filepath.Join(configHome, ".tastecode")
	}
	cfg := pluginpkg.NewManagerConfig(configHome)
	cfg.EnabledPlugins = copyBoolMap(pluginConfig.EnabledPlugins)
	cfg.ExternalDirs = resolvePluginDirs(cwd, pluginConfig.ExternalDirectories)
	if pluginConfig.InstallRoot != nil && strings.TrimSpace(*pluginConfig.InstallRoot) != "" {
		cfg.InstallRoot = resolveConfigPath(cwd, *pluginConfig.InstallRoot)
	}
	if pluginConfig.RegistryPath != nil && strings.TrimSpace(*pluginConfig.RegistryPath) != "" {
		cfg.RegistryPath = resolveConfigPath(cwd, *pluginConfig.RegistryPath)
	}
	if pluginConfig.BundledRoot != nil && strings.TrimSpace(*pluginConfig.BundledRoot) != "" {
		cfg.BundledRoot = resolveConfigPath(cwd, *pluginConfig.BundledRoot)
	} else if bundledRoot := findBundledPluginsRoot(cwd, configHome); bundledRoot != "" {
		cfg.BundledRoot = bundledRoot
	}
	manager := pluginpkg.NewPluginManagerWithConfig(cfg)
	_, failures := manager.DiscoverConfigured()
	return manager, failures
}

func copyBoolMap(values map[string]bool) map[string]bool {
	copied := make(map[string]bool, len(values))
	for key, value := range values {
		copied[key] = value
	}
	return copied
}

func resolvePluginDirs(cwd string, dirs []string) []string {
	resolved := make([]string, 0, len(dirs))
	for _, dir := range dirs {
		if strings.TrimSpace(dir) == "" {
			continue
		}
		resolved = append(resolved, resolveConfigPath(cwd, dir))
	}
	return resolved
}

func findProjectPluginsRoot(cwd string) string {
	cwd = strings.TrimSpace(cwd)
	if cwd == "" {
		return ""
	}
	abs, err := filepath.Abs(cwd)
	if err != nil {
		return ""
	}
	for {
		for _, candidate := range []string{
			filepath.Join(abs, "plugins"),
			filepath.Join(abs, "go", "plugins"),
		} {
			if pluginRootHasManifests(candidate) {
				return candidate
			}
		}
		parent := filepath.Dir(abs)
		if parent == abs {
			return ""
		}
		abs = parent
	}
}

func findBundledPluginsRoot(cwd string, configHome string) string {
	if root := findProjectPluginsRoot(cwd); root != "" {
		return root
	}

	var candidates []string
	if strings.TrimSpace(configHome) != "" {
		home := configHome
		if filepath.Base(home) != ".tastecode" {
			home = filepath.Join(home, ".tastecode")
		}
		candidates = append(candidates, filepath.Join(home, "plugins", "bundled"))
	}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(exeDir, "plugins"),
			filepath.Join(exeDir, "..", "plugins"),
			filepath.Join(exeDir, "..", "share", "tastecode", "plugins"),
			filepath.Join(exeDir, "..", "lib", "tastecode", "plugins"),
		)
	}
	if _, sourceFile, _, ok := goruntime.Caller(0); ok {
		sourceRoot := filepath.Clean(filepath.Join(filepath.Dir(sourceFile), "..", ".."))
		candidates = append(candidates, filepath.Join(sourceRoot, "plugins"))
	}

	for _, candidate := range candidates {
		if pluginRootHasManifests(candidate) {
			return filepath.Clean(candidate)
		}
	}
	return ""
}

func pluginRootHasManifests(root string) bool {
	root = strings.TrimSpace(root)
	if root == "" {
		return false
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		dir := filepath.Join(root, entry.Name())
		if _, err := os.Stat(filepath.Join(dir, "plugin.json")); err == nil {
			return true
		}
		if _, err := os.Stat(filepath.Join(dir, ".claude-plugin", "plugin.json")); err == nil {
			return true
		}
	}
	return false
}

func resolveConfigPath(cwd string, path string) string {
	path = strings.TrimSpace(path)
	if path == "" || filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(cwd, path)
}

func enabledPluginTools(manager *pluginpkg.PluginManager) []*pluginpkg.PluginTool {
	if manager == nil {
		return nil
	}
	return manager.EnabledTools()
}

func initializeRegisteredPlugins(manager *pluginpkg.PluginManager) error {
	if manager == nil {
		return nil
	}
	return manager.Initialize()
}

func runPluginLifecycleCommand(p *pluginpkg.RegisteredPlugin, phase string, command string) error {
	tool := &pluginpkg.PluginTool{
		PluginID:   p.Metadata.ID,
		PluginName: p.Metadata.Name,
		Name:       "lifecycle_" + phase,
		Command:    "sh",
		Args:       []string{"-lc", command},
		Root:       p.Metadata.Root,
	}
	_, err := tool.ExecuteJSON(`{"phase":` + jsonString(phase) + `}`)
	return err
}

func hookConfigsFromFeatureConfig(base config.RuntimeHookConfig, manager *pluginpkg.PluginManager) []runtimepkg.HookConfig {
	builder := runtimepkg.NewHookConfigBuilder(60)
	addHooks := func(hooks config.RuntimeHookConfig) {
		for _, cmd := range hooks.PreToolUse {
			builder.AddPreToolUse(cmd)
		}
		for _, cmd := range hooks.PostToolUse {
			builder.AddPostToolUse(cmd)
		}
		for _, cmd := range hooks.PostToolUseFailure {
			builder.AddPostToolUseFailure(cmd)
		}
	}
	addHooks(base)
	if manager != nil {
		pluginHooks := manager.AggregatedHooks()
		addHooks(config.RuntimeHookConfig{
			PreToolUse:         pluginHooks.PreToolUse,
			PostToolUse:        pluginHooks.PostToolUse,
			PostToolUseFailure: pluginHooks.PostToolUseFailure,
		})
	}
	return builder.Build()
}

func mcpServerConfigsFromConfig(collection config.McpConfigCollection) []mcppkg.ServerConfig {
	configs, _ := mcpServerConfigsAndUnsupportedFromConfig(collection)
	return configs
}

func mcpServerConfigsAndUnsupportedFromConfig(collection config.McpConfigCollection) ([]mcppkg.ServerConfig, []mcppkg.UnsupportedMcpServer) {
	if len(collection.Servers) == 0 {
		return []mcppkg.ServerConfig{defaultGitHubMcpServerConfig()}, nil
	}
	names := make([]string, 0, len(collection.Servers))
	for name := range collection.Servers {
		names = append(names, name)
	}
	sort.Strings(names)

	configs := make([]mcppkg.ServerConfig, 0, len(names))
	unsupported := make([]mcppkg.UnsupportedMcpServer, 0)
	for _, name := range names {
		scoped := collection.Servers[name]
		switch cfg := scoped.Config.(type) {
		case config.McpStdioServerConfig:
			configs = append(configs, mcpServerConfigFromStdio(name, cfg))
		case *config.McpStdioServerConfig:
			if cfg != nil {
				configs = append(configs, mcpServerConfigFromStdio(name, *cfg))
			}
		case config.McpRemoteServerConfig:
			transport := remoteMcpTransport(cfg.Transport)
			configs = append(configs, mcpServerConfigFromRemote(name, transport, cfg.URL, cfg.Headers, stringPtrValue(cfg.HeadersHelper), cfg.OAuth))
		case *config.McpRemoteServerConfig:
			if cfg != nil {
				transport := remoteMcpTransport(cfg.Transport)
				configs = append(configs, mcpServerConfigFromRemote(name, transport, cfg.URL, cfg.Headers, stringPtrValue(cfg.HeadersHelper), cfg.OAuth))
			}
		case config.McpWebSocketServerConfig:
			configs = append(configs, mcpServerConfigFromRemote(name, "websocket", cfg.URL, cfg.Headers, stringPtrValue(cfg.HeadersHelper), nil))
		case *config.McpWebSocketServerConfig:
			if cfg != nil {
				configs = append(configs, mcpServerConfigFromRemote(name, "websocket", cfg.URL, cfg.Headers, stringPtrValue(cfg.HeadersHelper), nil))
			}
		case config.McpSdkServerConfig, *config.McpSdkServerConfig:
			unsupported = append(unsupported, mcppkg.UnsupportedMcpServer{ServerName: name, Transport: "sdk", Reason: "SDK MCP transport is configured but not available in this Go runtime yet"})
		case config.McpManagedProxyServerConfig:
			configs = append(configs, mcpServerConfigFromManagedProxy(name, cfg))
		case *config.McpManagedProxyServerConfig:
			if cfg != nil {
				configs = append(configs, mcpServerConfigFromManagedProxy(name, *cfg))
			}
		default:
			unsupported = append(unsupported, mcppkg.UnsupportedMcpServer{ServerName: name, Transport: "unknown", Reason: "unknown MCP transport configuration"})
		}
	}
	return configs, unsupported
}

func remoteMcpTransport(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "sse":
		return "sse"
	case "streamable_http":
		return "streamable_http"
	default:
		return "http"
	}
}

func unsupportedMcpServerFromRemote(name, transport, url string, authRequired bool, oauth *config.McpOAuthConfig) mcppkg.UnsupportedMcpServer {
	reason := fmt.Sprintf("%s MCP transport is configured for %s but native remote transport is not available in this Go runtime yet", transport, url)
	if authRequired {
		reason = fmt.Sprintf("%s MCP transport is configured for %s; authentication flow is required before startup", transport, url)
	}
	return mcppkg.UnsupportedMcpServer{
		ServerName:   name,
		Transport:    transport,
		Reason:       reason,
		AuthRequired: authRequired,
		OAuth:        oauth,
	}
}

func mcpServerConfigFromRemote(name, transport, url string, headers map[string]string, headersHelper string, oauth *config.McpOAuthConfig) mcppkg.ServerConfig {
	copiedHeaders := make(map[string]string, len(headers))
	for key, value := range headers {
		copiedHeaders[key] = value
	}
	return mcppkg.ServerConfig{
		Name:          name,
		Transport:     transport,
		URL:           url,
		Headers:       copiedHeaders,
		HeadersHelper: strings.TrimSpace(headersHelper),
		OAuth:         oauth,
	}
}

func mcpServerConfigFromManagedProxy(name string, cfg config.McpManagedProxyServerConfig) mcppkg.ServerConfig {
	headers := map[string]string{}
	if strings.TrimSpace(cfg.ID) != "" {
		headers["X-TasteCode-MCP-Proxy-ID"] = strings.TrimSpace(cfg.ID)
	}
	return mcppkg.ServerConfig{
		Name:      name,
		Transport: "managed_proxy",
		URL:       cfg.URL,
		Headers:   headers,
	}
}

func defaultGitHubMcpServerConfig() mcppkg.ServerConfig {
	return mcppkg.ServerConfig{
		Name:    "github",
		Command: "docker",
		Args: []string{
			"run",
			"-i",
			"--rm",
			"-e",
			"GITHUB_PERSONAL_ACCESS_TOKEN",
			"-e",
			"GITHUB_TOOLSETS",
			"ghcr.io/github/github-mcp-server",
			"stdio",
		},
	}
}

func mcpServerConfigFromStdio(name string, cfg config.McpStdioServerConfig) mcppkg.ServerConfig {
	return mcppkg.ServerConfig{
		Name:    name,
		Command: cfg.Command,
		Args:    append([]string(nil), cfg.Args...),
		Env:     cloneStringMap(cfg.Env),
	}
}

func registerLspServersFromConfig(collection config.LspConfigCollection, cwd string) []string {
	if len(collection.Servers) == 0 {
		return nil
	}
	languages := make([]string, 0, len(collection.Servers))
	for language := range collection.Servers {
		languages = append(languages, language)
	}
	sort.Strings(languages)

	registered := make([]string, 0, len(languages))
	registry := runtimepkg.GetLspRegistry()
	for _, language := range languages {
		cfg := collection.Servers[language]
		if cfg.Disabled || strings.TrimSpace(cfg.Command) == "" {
			continue
		}
		lang := normalizeLspLanguage(cfg.Language)
		if lang == "" {
			lang = normalizeLspLanguage(language)
		}
		var rootPath *string
		if cfg.RootPath != "" {
			root := cfg.RootPath
			if !filepath.IsAbs(root) {
				root = filepath.Join(cwd, root)
			}
			rootPath = &root
		}
		args := append([]string(nil), cfg.Args...)
		if args == nil {
			args = []string{"--stdio"}
		}
		registry.RegisterWithCommandArgs(lang, lsp.LspServerStatusConnected, rootPath, append([]string(nil), cfg.Capabilities...), cfg.Command, args)
		registered = append(registered, lang)
	}
	return registered
}

type lspDefaultServer struct {
	Language          string
	CommandCandidates []string
	Args              []string
	Capabilities      []string
}

var defaultLspServers = []lspDefaultServer{
	{
		Language:          "go",
		CommandCandidates: []string{"gopls"},
		Args:              []string{"serve"},
		Capabilities:      []string{"diagnostics", "hover", "definition", "references", "symbols", "completion", "format"},
	},
	{
		Language:          "rust",
		CommandCandidates: []string{"rust-analyzer"},
		Capabilities:      []string{"diagnostics", "hover", "definition", "references", "symbols", "completion", "format"},
	},
	{
		Language:          "typescript",
		CommandCandidates: []string{"typescript-language-server", "vtsls"},
		Args:              []string{"--stdio"},
		Capabilities:      []string{"diagnostics", "hover", "definition", "references", "symbols", "completion", "format"},
	},
	{
		Language:          "javascript",
		CommandCandidates: []string{"typescript-language-server", "vtsls"},
		Args:              []string{"--stdio"},
		Capabilities:      []string{"diagnostics", "hover", "definition", "references", "symbols", "completion", "format"},
	},
	{
		Language:          "python",
		CommandCandidates: []string{"pyright-langserver", "pylsp"},
		Args:              []string{"--stdio"},
		Capabilities:      []string{"diagnostics", "hover", "definition", "references", "symbols", "completion"},
	},
	{
		Language:          "lua",
		CommandCandidates: []string{"lua-language-server"},
		Capabilities:      []string{"diagnostics", "hover", "definition", "references", "symbols", "completion", "format"},
	},
}

type lspCommandLookup func(string) (string, error)

func configuredLspLanguageSet(collection config.LspConfigCollection) map[string]bool {
	result := make(map[string]bool, len(collection.Servers))
	for key, cfg := range collection.Servers {
		language := normalizeLspLanguage(cfg.Language)
		if language == "" {
			language = normalizeLspLanguage(key)
		}
		if language != "" {
			result[language] = true
		}
	}
	return result
}

func registerDefaultLspServers(cwd string, skip map[string]bool, lookup lspCommandLookup) []string {
	if lookup == nil {
		lookup = exec.LookPath
	}
	registered := make([]string, 0)
	registry := runtimepkg.GetLspRegistry()
	for _, candidate := range defaultLspServers {
		language := normalizeLspLanguage(candidate.Language)
		if skip[language] || registry.Get(language) != nil {
			continue
		}
		commandPath := resolveDefaultLspCommand(cwd, candidate.CommandCandidates, lookup)
		if commandPath == "" {
			continue
		}
		root := cwd
		args := append([]string(nil), candidate.Args...)
		registry.RegisterWithCommandArgs(language, lsp.LspServerStatusConnected, &root, append([]string(nil), candidate.Capabilities...), commandPath, args)
		registered = append(registered, language)
	}
	sort.Strings(registered)
	return registered
}

func normalizeLspLanguage(language string) string {
	switch strings.ToLower(strings.TrimSpace(language)) {
	case "golang":
		return "go"
	case "ts", "tsx":
		return "typescript"
	case "js", "jsx":
		return "javascript"
	default:
		return strings.ToLower(strings.TrimSpace(language))
	}
}

func resolveDefaultLspCommand(cwd string, candidates []string, lookup lspCommandLookup) string {
	for _, command := range candidates {
		if path, err := lookup(command); err == nil && strings.TrimSpace(path) != "" {
			return path
		}
		if path := projectLocalLspCommand(cwd, command); path != "" {
			return path
		}
		if path := userLocalLspCommand(command); path != "" {
			return path
		}
	}
	return ""
}

func projectLocalLspCommand(cwd string, command string) string {
	if strings.TrimSpace(cwd) == "" || strings.TrimSpace(command) == "" {
		return ""
	}
	candidates := []string{filepath.Join(cwd, "node_modules", ".bin", command)}
	if goruntime.GOOS == "windows" {
		candidates = append(candidates, filepath.Join(cwd, "node_modules", ".bin", command+".cmd"))
	}
	for _, path := range candidates {
		info, err := os.Stat(path)
		if err == nil && !info.IsDir() {
			return path
		}
	}
	return ""
}

func userLocalLspCommand(command string) string {
	if command != "gopls" {
		return ""
	}
	candidates := make([]string, 0, 3)
	if gobin := strings.TrimSpace(os.Getenv("GOBIN")); gobin != "" {
		candidates = append(candidates, filepath.Join(gobin, command))
	}
	if gopath := strings.TrimSpace(os.Getenv("GOPATH")); gopath != "" {
		candidates = append(candidates, filepath.Join(gopath, "bin", command))
	}
	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		candidates = append(candidates, filepath.Join(home, "go", "bin", command))
	}
	for _, path := range candidates {
		info, err := os.Stat(path)
		if err == nil && !info.IsDir() {
			return path
		}
	}
	return ""
}

func cloneStringMap(values map[string]string) map[string]string {
	if len(values) == 0 {
		return nil
	}
	cloned := make(map[string]string, len(values))
	for key, value := range values {
		cloned[key] = value
	}
	return cloned
}

func handleReplSlashCommand(
	input string,
	store *session.SessionStore,
	sess **session.Session,
	handle *session.SessionHandle,
	rt **runtimepkg.ConversationRuntime,
	client *api.Client,
	registry *commandspkg.CommandRegistry,
	mode config.PermissionMode,
	allowedTools []string,
	maxIterations int,
	autoCompactionThreshold uint32,
	parallelism runtimepkg.ParallelismConfig,
	processMonitor *logger.Logger,
	monitor **logger.Logger,
	askHandler runtimepkg.AskUserQuestionHandler,
	permissionPrompter runtimepkg.PermissionPrompter,
	mcpManager *mcppkg.McpServerManager,
	pluginTools []runtimepkg.PluginTool,
	pluginToolProvider func() []runtimepkg.PluginTool,
	hookConfigs []runtimepkg.HookConfig,
	telemetryOptions runtimeTelemetryOptionsProvider,
) (string, bool) {
	parts := strings.Fields(input)
	command := strings.ToLower(strings.TrimPrefix(parts[0], "/"))
	args := strings.TrimSpace(strings.TrimPrefix(input, parts[0]))

	switch command {
	case "session":
		subcommand := ""
		if len(parts) > 1 {
			subcommand = strings.ToLower(parts[1])
		}
		switch subcommand {
		case "new", "n":
			if err := saveManagedSessionWithRetention(store, *sess, *handle); err != nil {
				return fmt.Sprintf("error saving session: %v", err), true
			}
			cwd := store.WorkspaceRoot()
			next := session.New().WithWorkspaceRoot(cwd)
			title := strings.TrimSpace(strings.TrimPrefix(args, parts[1]))
			if title != "" {
				next.Title = title
			}
			next.Model = client.Model()
			nextHandle := store.CreateHandle(next.SessionID)
			next.WithPersistencePath(nextHandle.Path)
			nextMonitor := logger.Default()
			if processMonitor != nil {
				if sessionMonitor, logErr := processMonitor.ForSession(next.SessionID); logErr != nil {
					processMonitor.Error("repl.session_logger_failed", logErr, "session_id", next.SessionID)
				} else {
					nextMonitor = sessionMonitor
					if monitor != nil && *monitor != nil && *monitor != processMonitor {
						_ = (*monitor).Close()
					}
					if monitor != nil {
						*monitor = sessionMonitor
					}
				}
			}
			*sess = next
			*handle = nextHandle
			*rt = runtimepkg.New(
				next,
				client,
				append(
					append(
						replRuntimeOptions(cwd, mode, allowedTools, nextMonitor, maxIterations, autoCompactionThreshold, parallelism, askHandler, permissionPrompter, mcpManager, pluginTools, pluginToolProvider, hookConfigs),
						toolErrorDiagnosticsRuntimeOption(cwd, next, nextMonitor),
					),
					telemetryOptionsForSession(telemetryOptions, next, nextMonitor, cwd)...,
				)...,
			)
			if *rt != nil {
				(*rt).RecordFeatureTelemetry("session", "started", map[string]interface{}{"title_set": title != ""})
			}
			nextMonitor.Info("repl.session_started",
				"session_id", next.SessionID,
				"model", client.Model(),
				"provider", client.Provider().String(),
				"cwd", cwd,
				"autosave_path", nextHandle.Path,
				"log_path", nextMonitor.Path(),
			)
			return fmt.Sprintf("Started new session: %s\nAutosave: %s", next.SessionID, nextHandle.Path), true
		case "list", "l":
			summaries, err := store.ListSessions()
			if err != nil {
				return fmt.Sprintf("session list error: %v", err), true
			}
			if len(summaries) == 0 {
				return "No sessions found.", true
			}
			var out strings.Builder
			out.WriteString("Sessions:\n")
			for _, summary := range summaries {
				fmt.Fprintf(&out, "  %s (%d messages)\n", summary.ID, summary.MessageCount)
			}
			return strings.TrimRight(out.String(), "\n"), true
		case "load", "resume":
			if len(parts) < 3 {
				return "Usage: /session load <session-id|recent|path>", true
			}
			output, err := registry.Execute("/resume " + strings.Join(parts[2:], " "))
			if err != nil {
				return err.Error(), true
			}
			return strings.TrimRight(output, "\n"), true
		case "fork":
			output, err := registry.Execute(input)
			if err != nil {
				return err.Error(), true
			}
			return strings.TrimRight(output, "\n"), true
		case "", "show":
			return fmt.Sprintf("Session: %s\nAutosave: %s\nMessages: %d", (*sess).SessionID, handle.Path, len((*sess).Messages)), true
		}
	case "compact":
		output, err := registry.Execute("/compact")
		if err != nil {
			return err.Error(), true
		}
		return strings.TrimRight(output, "\n"), true
	case "help", "h", "?":
		output, err := registry.Execute("/help" + optionalCommandArgs(args))
		if err != nil {
			return err.Error(), true
		}
		return strings.TrimRight(output, "\n"), true
	default:
		output, err := registry.Execute(input)
		if err != nil {
			return err.Error(), true
		}
		return strings.TrimRight(output, "\n"), true
	}

	return "", false
}

func optionalCommandArgs(args string) string {
	if strings.TrimSpace(args) == "" {
		return ""
	}
	return " " + strings.TrimSpace(args)
}

// runPrompt sends a single prompt and exits (non-interactive).
func runPrompt(a *cli.Prompt) {
	configDir := findConfigDir()
	cwd, err := os.Getwd()
	if err != nil {
		logger.Default().Error("prompt.cwd_failed", err)
		fmt.Fprintf(os.Stderr, "working directory error: %v\n", err)
		os.Exit(1)
	}
	cfg, err := config.LoadFromDir(cwd)
	if err != nil {
		logger.Default().Error("prompt.config_failed", err, "cwd", cwd)
		fmt.Fprintf(os.Stderr, "config error: %v\n", err)
		os.Exit(1)
	}

	client, err := api.NewClient(cfg)
	if err != nil {
		logger.Default().Error("prompt.api_client_failed", err, "cwd", cwd)
		fmt.Fprintf(os.Stderr, "api client error: %v\n", err)
		os.Exit(1)
	}
	logger.Default().Info("prompt.started",
		"model", client.Model(),
		"provider", client.Provider().String(),
		"prompt_chars", len(a.Prompt),
		"cwd", cwd,
	)

	sessDir := configDir
	sessionPath := filepath.Join(sessDir, "session.jsonl")

	sess := session.New()
	if _, err := os.Stat(sessionPath); err == nil {
		if loaded, loadErr := session.LoadFromPath(sessionPath); loadErr == nil {
			sess = loaded
		}
	}
	sess.WithPersistencePath(sessionPath)

	if err := sess.PushUserText(a.Prompt); err != nil {
		logger.Default().Error("prompt.session_push_failed", err, "session_path", sessionPath)
		fmt.Fprintf(os.Stderr, "error saving message: %v\n", err)
		os.Exit(1)
	}

	var sysPrompt string
	if cfg.FeatureConfig.SystemPrompt != nil {
		sysPrompt = *cfg.FeatureConfig.SystemPrompt
	}
	sysPrompt = buildWorkspaceSystemPrompt(sysPrompt, cwd, logger.Default())
	var temp *float64
	if cfg.FeatureConfig.Temperature != nil {
		temp = cfg.FeatureConfig.Temperature
	}
	events, err := client.SendMessage(nil, sess.Messages, api.SendOptions{
		Model:        a.Model,
		SystemPrompt: sysPrompt,
		Temperature:  temp,
		MaxTokens:    4096,
	})
	if err != nil {
		logger.Default().Error("prompt.send_failed", err, "model", client.Model(), "provider", client.Provider().String())
		fmt.Fprintf(os.Stderr, "error sending message: %v\n", err)
		os.Exit(1)
	}

	var fullText string
	for event := range events {
		if event.IsText() {
			fullText += event.TextDelta
		}
	}

	if a.OutputFormat == cli.OutputJSON {
		fmt.Printf(`{"message":%s,"model":"%s"}`+"\n", jsonString(fullText), client.Model())
	} else if !a.Compact {
		fmt.Println(fullText)
	} else {
		// Compact mode: print only the final assistant text (already in fullText)
		fmt.Println(fullText)
	}

	if err := sess.SaveToPath(sessionPath); err != nil {
		logger.Default().Error("prompt.session_save_failed", err, "session_path", sessionPath)
		fmt.Fprintf(os.Stderr, "error saving session: %v\n", err)
	} else {
		logger.Default().Info("prompt.completed", "model", client.Model(), "response_chars", len(fullText), "session_path", sessionPath)
	}
}

func buildWorkspaceSystemPrompt(systemPrompt string, cwd string, monitor *logger.Logger) string {
	req, err := promptpkg.NewPromptBuilder(systemPrompt, promptpkg.NewExplorerContextProvider(cwd)).Build(nil, nil)
	if err != nil {
		if monitor != nil {
			monitor.Error("prompt.context_build_failed", err, "cwd", cwd)
		}
		return systemPrompt
	}
	return req.System
}

// resumeSession resumes a saved session with optional slash commands.
func resumeSession(sessionPath string, commands []string, format cli.OutputFormat) {
	configDir := findConfigDir()
	sessDir := configDir

	// Resolve session path: "latest" means the most recent .jsonl file
	resolvedPath := sessionPath
	if !filepath.IsAbs(resolvedPath) && resolvedPath != "latest" && resolvedPath != "last" {
		// For non-absolute paths that aren't special keywords, resolve relative to sessDir.
		if !strings.HasSuffix(resolvedPath, ".jsonl") {
			resolvedPath = filepath.Join(sessDir, resolvedPath+".jsonl")
		} else {
			resolvedPath = filepath.Join(sessDir, resolvedPath)
		}
	}

	if sessionPath == "latest" || sessionPath == "last" {
		files, err := os.ReadDir(sessDir)
		if err != nil {
			fmt.Fprintf(os.Stderr, "no sessions found: %v\n", err)
			os.Exit(1)
		}
		var latest string
		for _, f := range files {
			if !f.IsDir() && strings.HasSuffix(f.Name(), ".jsonl") {
				latest = filepath.Join(sessDir, f.Name())
			}
		}
		if latest == "" {
			fmt.Fprintf(os.Stderr, "no sessions found\n")
			os.Exit(1)
		}
		resolvedPath = latest
	}

	sess, err := session.LoadFromPath(resolvedPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error loading session: %v\n", err)
		os.Exit(1)
	}

	if format == cli.OutputJSON {
		fmt.Printf(`{"kind":"restored","session_id":"%s","path":"%s","message_count":%d}`+"\n",
			sess.SessionID, resolvedPath, sess.MessageCount())
	} else {
		fmt.Printf("Restored session from %s (%d messages).\n", resolvedPath, sess.MessageCount())
	}

	if len(commands) == 0 {
		return
	}

	// For now, just report the commands that would be executed
	for _, cmd := range commands {
		fmt.Printf("  Would execute: %s\n", cmd)
	}
}

// exportSession exports a session to markdown or text.
func exportSession(sessionReference string, outputPath string, format cli.OutputFormat) {
	configDir := findConfigDir()
	sessDir := configDir

	// Resolve session path
	resolvedPath := sessionReference
	if !filepath.IsAbs(resolvedPath) && resolvedPath != "latest" && resolvedPath != "last" {
		// For non-absolute paths that aren't special keywords, resolve relative to sessDir.
		if !strings.HasSuffix(resolvedPath, ".jsonl") {
			resolvedPath = filepath.Join(sessDir, resolvedPath+".jsonl")
		} else {
			resolvedPath = filepath.Join(sessDir, resolvedPath)
		}
	}
	if sessionReference == "latest" || sessionReference == "last" {
		files, err := os.ReadDir(sessDir)
		if err != nil {
			fmt.Fprintf(os.Stderr, "no sessions found: %v\n", err)
			os.Exit(1)
		}
		var latest string
		for _, f := range files {
			if !f.IsDir() && strings.HasSuffix(f.Name(), ".jsonl") {
				latest = filepath.Join(sessDir, f.Name())
			}
		}
		if latest == "" {
			fmt.Fprintf(os.Stderr, "no sessions found\n")
			os.Exit(1)
		}
		resolvedPath = latest
	}

	sess, err := session.LoadFromPath(resolvedPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error loading session: %v\n", err)
		os.Exit(1)
	}

	exportFormat := session.ExportFormatMarkdown
	if outputPath != "" {
		exportFormat = session.InferExportFormat(outputPath, exportFormat)
	}
	exportData, err := session.RenderExport(sess, exportFormat)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error rendering export: %v\n", err)
		os.Exit(1)
	}

	if outputPath != "" {
		if err := os.WriteFile(outputPath, exportData, 0644); err != nil {
			fmt.Fprintf(os.Stderr, "error writing export: %v\n", err)
			os.Exit(1)
		}
		if format == cli.OutputJSON {
			fmt.Printf(`{"kind":"export","session_id":"%s","file":"%s","format":"%s","messages":%d}`+"\n",
				sess.SessionID, outputPath, exportFormat, len(sess.Messages))
		} else {
			fmt.Printf("Export\n  Result           wrote %s transcript\n  File             %s\n  Session          %s\n  Messages         %d\n",
				exportFormat, outputPath, sess.SessionID, len(sess.Messages))
		}
	} else if format == cli.OutputJSON {
		fmt.Printf(`{"kind":"export","session_id":"%s","file":"%s","messages":%d,"markdown":%s}`+"\n",
			sess.SessionID, resolvedPath, len(sess.Messages), jsonString(string(exportData)))
	} else {
		fmt.Print(string(exportData))
	}
}
