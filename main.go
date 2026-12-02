// Package main is the entry point of the Z-UI panel: it runs the web server
// and offers the `z-ui setting|cert|migrate-db` commands the installer uses.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	_ "net/http/pprof"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"z-ui/internal/config"
	"z-ui/internal/database"
	"z-ui/internal/logger"
	"z-ui/internal/util/sys"
	"z-ui/internal/web"
	"z-ui/internal/web/global"
	"z-ui/internal/web/service"
	"z-ui/internal/web/service/panel"

	"github.com/joho/godotenv"
	"github.com/op/go-logging"
)

// cliFallbackTokenName is the single token the CLI regenerates, so `-getApiToken`
// cannot pile up admin credentials that are never revoked.
const cliFallbackTokenName = "cli-fallback"

// installTokenName is minted once on a panel with no tokens, so the credential
// the installer recorded keeps working after later CLI calls.
const installTokenName = "install"

func initLogger() {
	switch config.GetLogLevel() {
	case config.Debug:
		logger.InitLogger(logging.DEBUG)
	case config.Info:
		logger.InitLogger(logging.INFO)
	case config.Notice:
		logger.InitLogger(logging.NOTICE)
	case config.Warning:
		logger.InitLogger(logging.WARNING)
	case config.Error:
		logger.InitLogger(logging.ERROR)
	default:
		log.Fatalf("Unknown log level: %v", config.GetLogLevel())
	}
}

// runWebServer starts the panel and serves until SIGTERM/SIGINT; SIGHUP restarts it in place.
func runWebServer() {
	log.Printf("Starting %v %v", config.GetName(), config.GetPanelVersion())
	initLogger()
	_ = godotenv.Load()

	for _, line := range sys.ApplyMemoryTuning() {
		logger.Info(line)
	}

	if os.Getenv("ZUI_PPROF") == "true" {
		go func() {
			logger.Info("pprof profiling server listening on 127.0.0.1:6060")
			if err := http.ListenAndServe("127.0.0.1:6060", nil); err != nil {
				logger.Warning("pprof server stopped: ", err)
			}
		}()
	}

	if err := database.InitDB(config.GetDBPath()); err != nil {
		log.Fatalf("Error initializing database: %v", err)
	}
	// Logged here rather than in InitDB: this log is where an operator reads the first login.
	username, password, err := database.EnsureFirstUser()
	if err != nil {
		log.Fatalf("Error creating the first panel user: %v", err)
	}
	if password != "" {
		log.Printf("No panel user existed, so one was generated. Username: %s  Password: %s  (shown once; change it in Panel Settings)", username, password)
	}

	server := web.NewServer()
	global.SetWebServer(server)
	if err := server.Start(); err != nil {
		log.Fatalf("Error starting web server: %v", err)
	}

	sigCh := make(chan os.Signal, 8)
	signal.Notify(sigCh, syscall.SIGHUP, syscall.SIGTERM, sys.SIGUSR1, os.Interrupt)
	global.SetRestartHook(func() {
		select {
		case sigCh <- syscall.SIGHUP:
		default:
		}
	})

	for shutdown := false; !shutdown; {
		switch <-sigCh {
		case syscall.SIGHUP:
			logger.Info("Received SIGHUP signal. Restarting the panel...")
			var next *web.Server
			pending, err := runPanelRestart(sigCh, panelRestartTimeout,
				panelRestartPhase{"panel shutdown", server.StopWithContext},
				panelRestartPhase{"panel startup", func(context.Context) error {
					next = web.NewServer()
					global.SetWebServer(next)
					return next.Start()
				}},
			)
			if err != nil {
				if errors.Is(err, context.DeadlineExceeded) {
					logPanelRestartStacks()
				}
				log.Fatalf("Panel restart failed, exiting for supervisor recovery: %v", err)
			}
			server = next
			log.Println("Web server restarted successfully.")
			shutdown = pending.shutdown
		case sys.SIGUSR1:
			// Kept for scripts written for 3x-ui: there is no core process to restart.
			logger.Info("Received USR1 signal; nothing to restart in Z-UI")
		default:
			shutdown = true
		}
	}

	if err := server.Stop(); err != nil {
		logger.Error("Server shutdown failed:", err)
	}
	log.Println("Shutting down the panel.")
}

// resetSetting resets all panel settings to their default values.
func resetSetting() error {
	if err := database.InitDB(config.GetDBPath()); err != nil {
		fmt.Println("Failed to initialize database:", err)
		return err
	}
	if err := (&service.SettingService{}).ResetSettings(); err != nil {
		fmt.Println("Failed to reset settings:", err)
		return err
	}
	fmt.Println("Settings successfully reset.")
	return nil
}

// showSetting prints the settings the management script shows the operator.
func showSetting() {
	settingService := service.SettingService{}
	port, err := settingService.GetPort()
	if err != nil {
		fmt.Println("get current port failed, error info:", err)
	}
	webBasePath, err := settingService.GetBasePath()
	if err != nil {
		fmt.Println("get webBasePath failed, error info:", err)
	}
	certFile, err := settingService.GetCertFile()
	if err != nil {
		fmt.Println("get cert file failed, error info:", err)
	}
	keyFile, err := settingService.GetKeyFile()
	if err != nil {
		fmt.Println("get key file failed, error info:", err)
	}
	hasDefaultCredential, err := (&panel.UserService{}).HasDefaultCredential()
	if err != nil {
		fmt.Println("get current user info failed, error info:", err)
	}

	fmt.Println("current panel settings as follows:")
	if certFile == "" || keyFile == "" {
		fmt.Println("Warning: Panel is not secure with SSL")
	} else {
		fmt.Println("Panel is secure with SSL")
	}
	fmt.Println("hasDefaultCredential:", hasDefaultCredential)
	fmt.Println("port:", port)
	fmt.Println("webBasePath:", webBasePath)
}

// updateSetting applies the port, credentials, base path, listen IP and 2FA reset flags.
func updateSetting(port int, username, password, webBasePath, listenIP string, resetTwoFactor bool) error {
	if err := database.InitDB(config.GetDBPath()); err != nil {
		fmt.Println("Database initialization failed:", err)
		return err
	}
	settingService := service.SettingService{}

	if port > 0 {
		if err := settingService.SetPort(port); err != nil {
			fmt.Println("Failed to set port:", err)
		} else {
			fmt.Printf("Port set successfully: %v\n", port)
		}
	}
	if username != "" || password != "" {
		if err := (&panel.UserService{}).UpdateFirstUser(username, password); err != nil {
			fmt.Println("Failed to update username and password:", err)
		} else {
			fmt.Println("Username and password updated successfully")
		}
	}
	if webBasePath != "" {
		if err := settingService.SetBasePath(webBasePath); err != nil {
			fmt.Println("Failed to set base URI path:", err)
		} else {
			fmt.Println("Base URI path set successfully")
		}
	}
	if resetTwoFactor {
		if err := settingService.SetTwoFactorEnable(false); err != nil {
			fmt.Println("Failed to reset two-factor authentication:", err)
		} else {
			_ = settingService.SetTwoFactorToken("")
			fmt.Println("Two-factor authentication reset successfully")
		}
	}
	if listenIP != "" {
		if err := settingService.SetListen(listenIP); err != nil {
			fmt.Println("Failed to set listen IP:", err)
		} else {
			fmt.Printf("listen %v set successfully\n", listenIP)
		}
	}
	return nil
}

// updateCert sets (or, with both empty, clears) the panel certificate files.
func updateCert(publicKey, privateKey string) {
	if err := database.InitDB(config.GetDBPath()); err != nil {
		fmt.Println(err)
		return
	}
	if (privateKey == "") != (publicKey == "") {
		fmt.Println("both public and private key should be entered.")
		return
	}
	settingService := service.SettingService{}
	if err := settingService.SetCertFile(publicKey); err != nil {
		fmt.Println("set certificate public key failed:", err)
	} else {
		fmt.Println("set certificate public key success")
	}
	if err := settingService.SetKeyFile(privateKey); err != nil {
		fmt.Println("set certificate private key failed:", err)
	} else {
		fmt.Println("set certificate private key success")
	}
}

func showCertificate() {
	settingService := service.SettingService{}
	certFile, err := settingService.GetCertFile()
	if err != nil {
		fmt.Println("get cert file failed, error info:", err)
	}
	keyFile, err := settingService.GetKeyFile()
	if err != nil {
		fmt.Println("get key file failed, error info:", err)
	}
	fmt.Println("cert:", certFile)
	fmt.Println("key:", keyFile)
}

func showListenIP() {
	listenIP, err := (&service.SettingService{}).GetListen()
	if err != nil {
		log.Printf("Failed to retrieve listen IP: %v", err)
		return
	}
	fmt.Println("listenIP:", listenIP)
}

// printApiToken mints the installer's token, or rotates the CLI one when tokens already exist.
func printApiToken(tokenName, tokenScope string) {
	name := strings.TrimSpace(tokenName)
	if err := database.InitDB(config.GetDBPath()); err != nil {
		fmt.Println("open database failed, error info:", err)
		return
	}
	apiTokenService := panel.ApiTokenService{}
	tokens, err := apiTokenService.List()
	if err != nil {
		fmt.Println("get apiToken failed, error info:", err)
		return
	}
	if len(tokens) > 0 {
		fmt.Printf("There are %d API token(s) configured. Existing tokens cannot be retrieved in plaintext because only hashes are stored.\n", len(tokens))
		fmt.Println("If you have lost your token, you can manage and generate new tokens through the Panel UI (Settings -> API Tokens).")
		rotated := name
		if rotated == "" {
			rotated = cliFallbackTokenName
		}
		created, err := apiTokenService.RecreateByName(rotated, tokenScope)
		if err != nil {
			fmt.Println("Failed to create a fallback API token:", err)
			return
		}
		fmt.Printf("\nThe API token %q has been regenerated (any previous one is now invalid):\n", rotated)
		fmt.Println("apiToken:", created.Token)
		return
	}
	if name == "" {
		name = installTokenName
	}
	created, err := apiTokenService.Create(name, tokenScope, 0)
	if err != nil {
		fmt.Println("create apiToken failed, error info:", err)
		return
	}
	fmt.Println("apiToken:", created.Token)
}

// loadServiceEnvFile loads the systemd EnvironmentFile so CLI subcommands hit the
// same database as the service; godotenv never overrides variables already set.
func loadServiceEnvFile() {
	for _, path := range config.GetEnvFilePaths() {
		if _, err := os.Stat(path); err != nil {
			continue
		}
		if err := godotenv.Load(path); err != nil {
			log.Printf("warning: failed to load env file %s: %v", path, err)
		}
		return
	}
}

func runMigrateDb(args []string) {
	cmd := flag.NewFlagSet("migrate-db", flag.ExitOnError)
	dsn := cmd.String("dsn", "", "Destination PostgreSQL DSN (postgres://user:pass@host:port/db?sslmode=disable)")
	src := cmd.String("src", "", "Source SQLite file (defaults to the configured z-ui.db)")
	dump := cmd.String("dump", "", "Write a portable SQL text dump of --src to this file (.db -> .dump)")
	restore := cmd.String("restore", "", "Rebuild a SQLite database from this SQL text dump (.dump -> .db); requires --out")
	out := cmd.String("out", "", "Destination SQLite file for --restore (must not already exist)")
	if err := cmd.Parse(args); err != nil {
		fmt.Println(err)
		return
	}
	source := *src
	if source == "" {
		source = config.GetDBPath()
	}
	switch {
	case *dump != "":
		if err := database.DumpSQLite(source, *dump); err != nil {
			fmt.Println("dump failed:", err)
			os.Exit(1)
		}
		fmt.Printf("Dumped %s -> %s\n", source, *dump)
	case *restore != "":
		if *out == "" {
			fmt.Println("--out is required when using --restore: the destination .db path (must not exist)")
			return
		}
		if err := database.RestoreSQLite(*restore, *out); err != nil {
			fmt.Println("restore failed:", err)
			os.Exit(1)
		}
		fmt.Printf("Restored %s -> %s\n", *restore, *out)
	case *dsn != "":
		if err := database.MigrateData(source, *dsn); err != nil {
			fmt.Println("migration failed:", err)
			os.Exit(1)
		}
	default:
		fmt.Println("nothing to do: pass --dump <file>, --restore <file> --out <db>, or --dsn <postgres-dsn>")
	}
}

func main() {
	loadServiceEnvFile()

	if len(os.Args) < 2 {
		runWebServer()
		return
	}

	var showVersion bool
	flag.BoolVar(&showVersion, "v", false, "show version")

	runCmd := flag.NewFlagSet("run", flag.ExitOnError)

	settingCmd := flag.NewFlagSet("setting", flag.ExitOnError)
	var (
		port                                       int
		username, password, webBasePath, listenIP  string
		webCertFile, webKeyFile, tokenName, scope  string
		getListen, reset, show, getCert, getApiTok bool
		resetTwoFactor                             bool
	)
	settingCmd.BoolVar(&reset, "reset", false, "Reset all settings")
	settingCmd.BoolVar(&show, "show", false, "Display current settings")
	settingCmd.IntVar(&port, "port", 0, "Set panel port number")
	settingCmd.StringVar(&username, "username", "", "Set login username")
	settingCmd.StringVar(&password, "password", "", "Set login password")
	settingCmd.StringVar(&webBasePath, "webBasePath", "", "Set base path for Panel")
	settingCmd.StringVar(&listenIP, "listenIP", "", "set panel listenIP IP")
	settingCmd.BoolVar(&resetTwoFactor, "resetTwoFactor", false, "Reset two-factor authentication settings")
	settingCmd.BoolVar(&getListen, "getListen", false, "Display current panel listenIP IP")
	settingCmd.BoolVar(&getCert, "getCert", false, "Display current certificate settings")
	settingCmd.BoolVar(&getApiTok, "getApiToken", false, "Print an API token for CLI use, regenerating it and invalidating the previous one; on a panel with no tokens yet it mints one instead")
	settingCmd.StringVar(&tokenName, "tokenName", "", "Name of the token -getApiToken acts on (default: "+cliFallbackTokenName+", or "+installTokenName+" on a panel with no tokens)")
	settingCmd.StringVar(&scope, "tokenScope", "", "Scope of the token -getApiToken issues: admin or monitor (default: the scope of the token it replaces, or admin for a new one)")
	settingCmd.StringVar(&webCertFile, "webCert", "", "Set path to public key file for panel")
	settingCmd.StringVar(&webKeyFile, "webCertKey", "", "Set path to private key file for panel")

	oldUsage := flag.Usage
	flag.Usage = func() {
		oldUsage()
		fmt.Print(commandHelp())
	}

	flag.Parse()
	if showVersion {
		fmt.Println(config.GetPanelVersion())
		return
	}

	switch os.Args[1] {
	case "run":
		if err := runCmd.Parse(os.Args[2:]); err != nil {
			fmt.Println(err)
			return
		}
		runWebServer()
	case "migrate-db":
		runMigrateDb(os.Args[2:])
	case "setting":
		if err := settingCmd.Parse(os.Args[2:]); err != nil {
			fmt.Println(err)
			return
		}
		// flag stops at the first positional argument, so say what it dropped.
		if rest := settingCmd.Args(); len(rest) > 0 {
			fmt.Printf("warning: ignored %q and any flags after it; put flags before positional arguments\n", strings.Join(rest, " "))
		}
		if reset {
			if resetSetting() != nil {
				return
			}
		} else if updateSetting(port, username, password, webBasePath, listenIP, resetTwoFactor) != nil {
			return
		}
		if webCertFile != "" || webKeyFile != "" {
			updateCert(webCertFile, webKeyFile)
		}
		if show {
			showSetting()
		}
		if getListen {
			showListenIP()
		}
		if getCert {
			showCertificate()
		}
		if getApiTok {
			printApiToken(tokenName, scope)
		}
	case "cert":
		if err := settingCmd.Parse(os.Args[2:]); err != nil {
			fmt.Println(err)
			return
		}
		if reset {
			updateCert("", "")
		} else {
			updateCert(webCertFile, webKeyFile)
		}
	default:
		fmt.Println("Invalid subcommands")
		fmt.Println()
		runCmd.Usage()
		fmt.Println()
		settingCmd.Usage()
	}
}

func commandHelp() string {
	return `
Commands:
    run            run web panel
    migrate-db     SQLite <-> .dump (--dump/--restore) or copy into PostgreSQL (--dsn)
    setting        set settings
    cert           set or reset the panel certificate
`
}
