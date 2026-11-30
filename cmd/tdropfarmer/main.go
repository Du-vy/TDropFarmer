package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/Du-vy/TDropFarmer/internal/app"
	"github.com/Du-vy/TDropFarmer/internal/auth"
	"github.com/Du-vy/TDropFarmer/internal/config"
	"github.com/Du-vy/TDropFarmer/internal/logging"
	"github.com/Du-vy/TDropFarmer/internal/netutil"
	"github.com/Du-vy/TDropFarmer/internal/store"
)

const version = "0.1.0-dev"

func main() {
	if err := run(os.Args); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(exitCode(err))
	}
}

func run(args []string) error {
	if len(args) < 2 {
		usage(args[0])
		return errUsage
	}

	switch args[1] {
	case "run":
		return runCommand(args[1:])
	case "login":
		return loginCommand(args[1:])
	case "validate":
		return validateCommand(args[1:])
	case "version":
		fmt.Println(version)
		return nil
	case "help", "--help", "-h":
		usage(args[0])
		return nil
	default:
		usage(args[0])
		return fmt.Errorf("unknown command %q: %w", args[1], errUsage)
	}
}

func runCommand(args []string) error {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	configPath := fs.String("config", "./config.json", "path to JSON config")
	logLevel := fs.String("log-level", "", "override log level: debug, info, warn, error")
	dryRun := fs.Bool("dry-run", false, "enable dry-run mode")
	dataDir := fs.String("data-dir", "", "override data directory")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}

	cfg, err := loadConfigWithOverrides(*configPath, *logLevel, *dryRun, *dataDir)
	if err != nil {
		return err
	}

	logSetup, err := logging.Setup(cfg.Logging)
	if err != nil {
		return err
	}
	defer logSetup.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	application := app.New(cfg, logSetup.Logger, store.NewTokenStore(cfg.Storage.Path))
	return application.Run(ctx)
}

func loginCommand(args []string) error {
	fs := flag.NewFlagSet("login", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	configPath := fs.String("config", "./config.json", "path to JSON config")
	tokenInput := fs.String("token", "", "access token or redirected URL to import")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		return err
	}

	logSetup, err := logging.Setup(cfg.Logging)
	if err != nil {
		return err
	}
	defer logSetup.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	httpClient, err := netutil.NewHTTPClient(cfg.Network.ProxyURL, 20*time.Second)
	if err != nil {
		return fmt.Errorf("configure proxy: %w", err)
	}
	return importTokenCommand(ctx, logSetup.Logger, store.NewTokenStore(cfg.Storage.Path), httpClient, *tokenInput)
}

// importTokenCommand imports a token from Twitch's Android app implicit grant.
// Twitch only exposes the drop campaign directory to that client.
func importTokenCommand(ctx context.Context, logger *slog.Logger, tokenStore store.TokenStore, httpClient *http.Client, tokenInput string) error {
	client := auth.Client{HTTPClient: httpClient, Store: tokenStore}

	if strings.TrimSpace(tokenInput) == "" {
		if _, validation, err := client.ValidToken(ctx); err == nil {
			logger.Info("existing token is valid",
				slog.String("login", validation.Login),
				slog.String("user_id", validation.UserID),
			)
			return nil
		}

		fmt.Fprintln(os.Stdout, "Recommended: run this on your PC/host, then copy data/token.json to the server.")
		fmt.Fprintln(os.Stdout, "Open this URL while signed in to Twitch:")
		fmt.Fprintln(os.Stdout, "   "+auth.AuthorizeURL())
		fmt.Fprintln(os.Stdout, "Twitch redirects to https://www.twitch.tv/#access_token=...")
		fmt.Fprintln(os.Stdout, "Copy the full redirected URL (or just the token) and paste it below.")
		fmt.Fprintln(os.Stdout, "If the address bar no longer shows it, open your browser history and copy it from there.")
		fmt.Fprint(os.Stdout, "Access token or redirect URL: ")

		scanner := bufio.NewScanner(os.Stdin)
		if !scanner.Scan() {
			if err := scanner.Err(); err != nil {
				return fmt.Errorf("read access token: %w", err)
			}
			return fmt.Errorf("access token is required")
		}
		tokenInput = scanner.Text()
	}

	token, validation, err := client.ImportToken(ctx, tokenInput)
	if err != nil {
		return err
	}
	logger.Info("login completed",
		slog.String("login", validation.Login),
		slog.String("user_id", validation.UserID),
		slog.String("client_id", token.ClientID),
	)
	return nil
}

func validateCommand(args []string) error {
	fs := flag.NewFlagSet("validate", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	configPath := fs.String("config", "./config.json", "path to JSON config")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}

	if _, err := config.Load(*configPath); err != nil {
		return err
	}

	fmt.Printf("config %s is valid\n", *configPath)
	return nil
}

func loadConfigWithOverrides(path, logLevel string, dryRun bool, dataDir string) (config.Config, error) {
	cfg, err := config.Load(path)
	if err != nil {
		return config.Config{}, err
	}
	if logLevel != "" {
		cfg.Logging.Level = logLevel
	}
	if dryRun {
		cfg.Features.DryRun = config.Bool(true)
	}
	if dataDir != "" {
		cfg.Storage.Path = dataDir
	}
	return cfg, nil
}

func usage(program string) {
	fmt.Fprintf(os.Stderr, "Usage: %s <command> [flags]\n\n", program)
	fmt.Fprintln(os.Stderr, "Commands:")
	fmt.Fprintln(os.Stderr, "  run       start the farmer")
	fmt.Fprintln(os.Stderr, "  login     authenticate with Twitch")
	fmt.Fprintln(os.Stderr, "  validate  validate config")
	fmt.Fprintln(os.Stderr, "  version   print version")
}

var errUsage = errors.New("usage error")

func exitCode(err error) int {
	if errors.Is(err, errUsage) || errors.Is(err, flag.ErrHelp) {
		return 2
	}
	return 1
}
