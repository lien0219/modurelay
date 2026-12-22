package main

//go:generate go run github.com/google/wire/cmd/wire

import (
	"context"
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	_ "github.com/Wei-Shaw/sub2api/ent/runtime"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/Wei-Shaw/sub2api/internal/pkg/sysutil"
	"github.com/Wei-Shaw/sub2api/internal/server/graceful"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/setup"
	"github.com/Wei-Shaw/sub2api/internal/web"

	"github.com/gin-gonic/gin"
)

//go:embed VERSION
var embeddedVersion string

// Build-time variables (can be set by ldflags)
var (
	Version        = ""
	Commit         = "unknown"
	Date           = "unknown"
	BuildType      = "source" // "source" for manual builds, "release" for CI builds (set by ldflags)
	DeploymentMode = ""       // "source", "binary", or "docker" (empty falls back from BuildType)
)

func init() {
	// 如果 Version 已通过 ldflags 注入（例如 -X main.Version=...），则不要覆盖。
	if strings.TrimSpace(Version) != "" {
		return
	}

	// 默认从 embedded VERSION 文件读取版本号（编译期打包进二进制）。
	Version = strings.TrimSpace(embeddedVersion)
	if Version == "" {
		Version = "0.0.0-dev"
	}
}

func main() {
	// Parse command line flags before heavy bootstrap so supervisor capability
	// probes (-graceful-check) and -version return immediately.
	setupMode := flag.Bool("setup", false, "Run setup wizard in CLI mode")
	bootstrapDB := flag.Bool("bootstrap-db", false, "Migrate the database and bootstrap its first admin without serving HTTP")
	showVersion := flag.Bool("version", false, "Show version information")
	gracefulCheck := flag.Bool(graceful.CheckFlag, false, "Internal probe for zero-downtime reload support")
	flag.Parse()

	if *gracefulCheck {
		fmt.Println(graceful.CheckResponse)
		return
	}

	logger.InitBootstrap()
	defer logger.Sync()

	if *showVersion {
		log.Printf("Sub2API %s (commit: %s, built: %s)\n", Version, Commit, Date)
		return
	}

	if *bootstrapDB {
		if *setupMode {
			log.Fatal("-bootstrap-db and -setup cannot be used together")
		}
		if err := setup.BootstrapDatabaseFromEnv(); err != nil {
			log.Fatalf("Database bootstrap failed: %v", err)
		}
		return
	}

	// CLI setup mode runs directly without spawning a background supervisor.
	if *setupMode {
		if err := setup.RunCLI(); err != nil {
			log.Fatalf("Setup failed: %v", err)
		}
		return
	}

	// Resident process-level blue-green supervisor on Unix platforms (Linux, macOS, FreeBSD).
	if graceful.ShouldSupervise() {
		exePath, err := sysutil.ExecutablePath()
		if err != nil {
			log.Printf("Warning: could not resolve executable path for supervisor (%v); falling back to single-process mode", err)
		} else {
			exitCode := graceful.RunSupervisor(graceful.SupervisorConfig{
				ExecutablePath:         exePath,
				Args:                   os.Args[1:],
				ResolveAddress:         config.GetServerAddress,
				ResolveHardStopTimeout: config.GetServerShutdownHardTimeout,
			})
			if exitCode != 0 {
				logger.Sync()
				os.Exit(exitCode)
			}
			return
		}
	}

	rt, err := graceful.InitRuntime()
	if err != nil {
		log.Fatalf("Failed to initialize server runtime: %v", err)
	}
	defer rt.Close()

	// Check if setup is needed
	if setup.NeedsSetup() {
		// Check if auto-setup is enabled (for Docker deployment)
		if setup.AutoSetupEnabled() {
			log.Println("Auto setup mode enabled...")
			if err := setup.AutoSetupFromEnv(); err != nil {
				log.Fatalf("Auto setup failed: %v", err)
			}
			// Continue to main server after auto-setup
		} else {
			log.Println("First run detected, starting setup wizard...")
			runSetupServer(rt)
			return
		}
	}

	// Normal server mode
	if err := runMainServer(rt); err != nil {
		log.Printf("Server exited with error: %v", err)
		logger.Sync()
		os.Exit(1)
	}
}

func runSetupServer(rt *graceful.Runtime) {
	r := gin.New()
	r.Use(middleware.Recovery())
	r.Use(middleware.CORS(config.CORSConfig{}))
	r.Use(middleware.SecurityHeaders(config.CSPConfig{Enabled: true, Policy: config.DefaultCSPPolicy}, nil))

	// Register setup routes
	setup.RegisterRoutes(r)

	// Serve embedded frontend if available
	if web.HasEmbeddedFrontend() {
		r.Use(web.ServeEmbeddedFrontend())
	}

	addr := config.GetServerAddress()
	if ln := rt.Listener(); ln != nil {
		addr = ln.Addr().String()
	}
	log.Printf("Setup wizard available at http://%s", addr)
	log.Println("Complete the setup wizard to configure Sub2API")

	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	protocols.SetUnencryptedHTTP2(true)

	server := &http.Server{
		Addr:              addr,
		Handler:           r,
		ReadHeaderTimeout: 30 * time.Second,
		IdleTimeout:       120 * time.Second,
		Protocols:         protocols,
	}

	serveErrCh := startHTTPServer(server, rt.Listener())
	if err := rt.NotifyReady(); err != nil {
		log.Printf("Warning: failed to notify supervisor of setup server readiness: %v", err)
	}

	select {
	case err := <-serveErrCh:
		if err != nil {
			log.Fatalf("Failed to start setup server: %v", err)
		}
	case sig := <-waitShutdownChan(rt, nil):
		if sig.Mode == graceful.ModeBlueGreenDrain {
			rt.PrepareBlueGreenDrain(server, sig)
		}
		if err := shutdownWorker(server, config.ServerConfig{
			ShutdownTimeoutSeconds:       5,
			GracefulReloadTimeoutSeconds: 30,
		}, sig, nil, nil); err != nil {
			log.Printf("Setup server shutdown: %v", err)
		}
	}
}

func runMainServer(rt *graceful.Runtime) error {
	// A supervisor command or OS signal must also interrupt admission bootstrap.
	// The runtime is the sole signal consumer, including during initialization.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	shutdownCh := waitShutdownChan(rt, cancel)
	cfg, err := config.LoadForBootstrap()
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}
	if err := logger.Init(logger.OptionsFromConfig(cfg.Log)); err != nil {
		log.Fatalf("Failed to initialize logger: %v", err)
	}
	if cfg.RunMode == config.RunModeSimple {
		log.Println("WARNING: Running in SIMPLE mode - billing and quota checks are DISABLED")
	}

	buildInfo := handler.BuildInfo{
		Version:        Version,
		BuildType:      BuildType,
		DeploymentMode: DeploymentMode,
	}

	app, err := initializeApplication(ctx, buildInfo)
	if err != nil {
		return err
	}
	opts := shutdownOptionsFromConfig(cfg.Server)
	cleanup := cleanupWithGatewayAdmission(app.GatewayAdmission, app.Cleanup)
	if ctx.Err() != nil {
		// A grant may have committed while SIGTERM was being delivered.
		// Do not start the listener; return it through normal cleanup.
		opts.drainDelay = 0
		return shutdownServer(app.Server, cleanup, opts)
	}
	if app.PluginManager != nil {
		if err := app.PluginManager.Start(context.WithoutCancel(ctx)); err != nil {
			log.Printf("Plugin manager started in degraded state: %v", err)
		}
	}
	if app.PromptAudit != nil {
		if err := app.PromptAudit.Start(context.WithoutCancel(ctx)); err != nil {
			// Startup continues so unrelated APIs stay up. Fail-closed (unavailable)
			// applies only when a persisted blocking policy was observed; without
			// blocking intent, Prompt Audit stays ModeOff so the gateway remains
			// usable and administrators can still disable the feature (#4560).
			log.Printf("Prompt Audit started in degraded state: %v", err)
		}
	}

	if ctx.Err() != nil {
		opts.drainDelay = 0
		return shutdownServer(app.Server, cleanup, opts)
	}

	listenAddr := app.Server.Addr
	if ln := rt.Listener(); ln != nil {
		listenAddr = ln.Addr().String()
	}

	serveErrCh := startHTTPServer(app.Server, rt.Listener())
	if err := rt.NotifyReady(); err != nil {
		log.Printf("Warning: failed to notify supervisor of readiness: %v", err)
	}
	log.Printf("Server started on %s (pid=%d, boot_id=%s)", listenAddr, os.Getpid(), sysutil.BootID())

	var sig graceful.ShutdownSignal
	var serveErr error
	select {
	case serveErr = <-serveErrCh:
		// There is no listener left to propagate a readiness change through.
		cfg.Server.DrainDelaySeconds = 0
	case sig = <-shutdownCh:
		log.Printf("Shutting down server (pid=%d, mode=%d)...", os.Getpid(), sig.Mode)
		if sig.Mode == graceful.ModeBlueGreenDrain {
			rt.PrepareBlueGreenDrain(app.Server, sig)
		}
	}
	shutdownErr := shutdownWorker(app.Server, cfg.Server, sig, app.Lifecycle.StopBackground, cleanup)
	if err := errors.Join(serveErr, shutdownErr); err != nil {
		return err
	}
	log.Println("Server exited cleanly")
	return nil
}

func startHTTPServer(server *http.Server, inherited net.Listener) <-chan error {
	errCh := make(chan error, 1)
	go func() {
		var err error
		if inherited != nil {
			err = server.Serve(inherited)
		} else {
			err = server.ListenAndServe()
		}
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		close(errCh)
	}()
	return errCh
}

func waitShutdownChan(rt *graceful.Runtime, cancel context.CancelFunc) <-chan graceful.ShutdownSignal {
	ch := make(chan graceful.ShutdownSignal, 1)
	go func() {
		sig := rt.WaitShutdown()
		if cancel != nil {
			cancel()
		}
		ch <- sig
	}()
	return ch
}
