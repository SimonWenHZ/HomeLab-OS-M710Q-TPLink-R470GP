package main

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"flag"
	"fmt"
	"homelab-agent/internal/auth"
	"homelab-agent/internal/guardian"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"
	"syscall"
	"time"
)

const AgentVersion = "1.0.0"

type Config struct {
	ListenAddr   string
	StaticDir    string
	DataDir      string
	DockerSocket string
	MihomoURL    string
	MihomoSecret string

	// Optional HTTPS listener. Empty TLSListenAddr keeps the agent HTTP-only.
	// The certificate is re-read from disk when its mtime changes, so an
	// external ACME renewal (e.g. /etc/init.d/acme renew) takes effect without
	// restarting the agent.
	TLSListenAddr string
	TLSCertFile   string
	TLSKeyFile    string
}

var (
	lanSpeedChunk []byte
	cstZone       = time.FixedZone("Asia/Shanghai", 8*3600)
)

func (g gzipResponseWriter) Unwrap() http.ResponseWriter { return g.ResponseWriter }

func init() {
	time.Local = cstZone
	if len(os.Args) >= 2 && (os.Args[1] == "--guardian" || os.Args[1] == "--wan-worker" || os.Args[1] == "--proxy-worker" || os.Args[1] == "--init-auth" || os.Args[1] == "--session-token") {
		return
	}
	lanSpeedChunk = make([]byte, 1024*1024)
	_, _ = rand.Read(lanSpeedChunk)
}
func defaultDataDir() string {
	if v := strings.TrimSpace(os.Getenv("HOMELAB_DATA_DIR")); v != "" {
		return v
	}
	if site := activeSite(); site != nil {
		if d := site.RouterDataDirPath(); d != "" {
			return d
		}
		if len(site.DriveRoots) > 0 && strings.TrimSpace(site.DriveRoots[0].Path) != "" {
			return filepath.Join(strings.TrimSpace(site.DriveRoots[0].Path), "apps", "hl-home")
		}
	}
	return routerDataDir
}

// volatileMount reports the filesystem type backing abs when it is a RAM-backed
// mount (OpenWrt maps /var -> /tmp, and /tmp is tmpfs). A data directory there
// survives only until reboot, so the agent refuses it instead of silently
// losing history. Reads /proc/mounts so the check stays portable and compiles on
// every GOOS; it simply no-ops where /proc/mounts is absent.
func volatileMount(abs string) (string, bool) {
	b, err := os.ReadFile("/proc/mounts")
	if err != nil {
		return "", false
	}
	bestMount, bestFS := "", ""
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) < 3 {
			continue
		}
		mp, fs := f[1], f[2]
		prefix := strings.TrimSuffix(mp, "/") + "/"
		if abs != mp && !strings.HasPrefix(abs, prefix) {
			continue
		}
		if len(mp) >= len(bestMount) {
			bestMount, bestFS = mp, fs
		}
	}
	switch bestFS {
	case "tmpfs", "ramfs", "devtmpfs":
		return bestMount + " (" + bestFS + ")", true
	}
	return bestMount + " (" + bestFS + ")", false
}

// verifyDataDir refuses to start on a data directory that cannot be trusted:
// missing, not a directory, unwritable, RAM-backed, or empty without an init
// marker (which is what a failed persistent-partition mount looks like).
// The agent never creates the directory: creating it on a stale tmpfs mount
// would fork history into a throwaway database.
func verifyDataDir(dir string) error {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return fmt.Errorf("data directory is not configured")
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return fmt.Errorf("resolve data directory %q: %w", dir, err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("data directory %s does not exist; create it first (the persistent partition may not be mounted)", abs)
		}
		return fmt.Errorf("data directory %s is not accessible: %w", abs, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("data directory %s is not a directory", abs)
	}
	if mount, volatile := volatileMount(abs); volatile && os.Getenv("HOMELAB_ALLOW_VOLATILE_DATA") != "1" {
		return fmt.Errorf("data directory %s lives on %s, which is lost on reboot; pick a persistent partition or set HOMELAB_ALLOW_VOLATILE_DATA=1", abs, mount)
	}
	probe := filepath.Join(abs, ".hl-write-probe")
	f, err := os.OpenFile(probe, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("data directory %s is not writable: %w", abs, err)
	}
	_ = f.Close()
	_ = os.Remove(probe)
	if _, err := os.Stat(filepath.Join(abs, ".homelab-initialized")); os.IsNotExist(err) {
		if entries, err := os.ReadDir(abs); err == nil {
			meaningful := 0
			for _, e := range entries {
				if !strings.HasPrefix(e.Name(), ".") {
					meaningful++
				}
			}
			if meaningful == 0 {
				return fmt.Errorf("data directory %s is empty and has no .homelab-initialized marker; the persistent partition may not be mounted, refusing to start a fresh database there", abs)
			}
		}
	}
	// Record that this directory is a real, vetted data home, so a later start
	// that finds it empty can tell "fresh install" from "mount went missing".
	_ = os.WriteFile(filepath.Join(abs, ".homelab-initialized"), []byte(time.Now().Format(time.RFC3339)+"\n"), 0o600)
	return nil
}

func defaultStaticDir(dataDir string) string {
	if v := strings.TrimSpace(os.Getenv("HOMELAB_STATIC_DIR")); v != "" {
		return v
	}
	if dataDir != "" {
		return filepath.Join(dataDir, "dist")
	}
	return "./dist"
}

func defaultInitAuthPath() string {
	if v := strings.TrimSpace(os.Getenv("HOMELAB_AUTH_FILE")); v != "" {
		return v
	}
	if d := defaultDataDir(); d != "" {
		return filepath.Join(d, "auth.json")
	}
	return "auth.json"
}

func shutdownAgent(agent *Agent, servers ...*http.Server) {
	agent.life.cancel()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, srv := range servers {
		if srv == nil {
			continue
		}
		if err := srv.Shutdown(ctx); err != nil {
			_ = srv.Close()
		}
	}

	workersDone := make(chan struct{})
	go func() {
		defer recoverTask("shutdown_workers_wait")
		agent.life.workers.Wait()
		close(workersDone)
	}()

	workersStopped := false
	select {
	case <-workersDone:
		workersStopped = true
	case <-time.After(5 * time.Second):
		log.Printf("shutdown: background workers did not exit within 5s, skipping unsynchronized telemetry/DB close")
	}

	// saveRates (via rateSaveMu), radioHistory.Flush (via saveMu), and
	// portHistory.Flush (via saveMu) are safe to run even if a slow probe
	// worker has not exited yet.
	if workersStopped {
		agent.publishTelemetryOnce()
	}
	agent.saveRates()
	if agent.sub.radioHistory != nil {
		agent.sub.radioHistory.Flush()
	}
	if agent.sub.portHistory != nil {
		agent.sub.portHistory.Flush()
	}
	if !workersStopped {
		select {
		case <-workersDone:
			workersStopped = true
		case <-time.After(2 * time.Second):
			log.Printf("shutdown: workers still active after grace window; skipping unsynchronized traffic/SQLite teardown")
		}
	}
	if workersStopped {
		agent.sub.traffic.Shutdown()
		(dbBridge{agent}).closeSQLiteStore()
	}
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--guardian" {
		if err := guardian.Run(); err != nil {
			log.Fatal(err)
		}
		return
	}
	if len(os.Args) >= 2 && os.Args[1] == "--wan-worker" {
		if err := runWANWorker(strings.Join(os.Args[2:], "")); err != nil {
			os.Exit(1)
		}
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "--proxy-worker" {
		if err := runProxyWorker(); err != nil {
			os.Exit(1)
		}
		return
	}
	if len(os.Args) >= 2 && os.Args[1] == "--init-auth" {
		fs := flag.NewFlagSet("init-auth", flag.ExitOnError)
		outPath := fs.String("out", defaultInitAuthPath(), "Output auth.json path")
		whitelist := fs.String("whitelist", "", "Comma-separated MAC=Label entries")
		_ = fs.Parse(os.Args[2:])
		if err := runInitAuthCLI(*outPath, *whitelist); err != nil {
			log.Fatalf("init-auth failed: %v", err)
		}
		return
	}
	if len(os.Args) >= 2 && os.Args[1] == "--session-token" {
		path := defaultInitAuthPath()
		if len(os.Args) > 2 {
			path = os.Args[2]
		}
		token, err := auth.LocalSessionToken(path, time.Now())
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(token)
		return
	}
	if os.Getenv("GOMEMLIMIT") == "" {
		debug.SetMemoryLimit(160 << 20)
	}
	if os.Getenv("GOGC") == "" {
		debug.SetGCPercent(50)
	}
	time.Local = cstZone
	dataDefault := defaultDataDir()
	cfg := Config{}
	flag.StringVar(&cfg.ListenAddr, "listen", "127.0.0.1:4180", "HTTP listen address")
	flag.StringVar(&cfg.StaticDir, "static", defaultStaticDir(dataDefault), "Static frontend dist directory")
	flag.StringVar(&cfg.DataDir, "data", dataDefault, "Persistent data directory")
	flag.StringVar(&cfg.DockerSocket, "docker-sock", "/var/run/docker.sock", "Docker unix socket path")
	flag.StringVar(&cfg.MihomoURL, "mihomo-url", "http://127.0.0.1:9090", "Mihomo external controller URL")
	flag.StringVar(&cfg.MihomoSecret, "mihomo-secret", os.Getenv("MIHOMO_SECRET"), "Mihomo external controller secret")
	flag.StringVar(&cfg.TLSListenAddr, "listen-tls", "", "HTTPS listen address (empty disables the HTTPS listener)")
	flag.StringVar(&cfg.TLSCertFile, "tls-cert", "", "TLS certificate chain file (PEM)")
	flag.StringVar(&cfg.TLSKeyFile, "tls-key", "", "TLS private key file (PEM)")
	flag.Parse()

	if err := verifyDataDir(cfg.DataDir); err != nil {
		log.Fatalf("data directory check: %v", err)
	}
	if err := prepareRouter(cfg); err != nil {
		log.Fatalf("router resource protection: %v", err)
	}
	agent := NewAgent(cfg)
	if installedRouter {
		agent.startWorker(func() {
			for agent.life.ctx.Err() == nil {
				if err := serveRescue(agent.life.ctx); err != nil {
					log.Printf("recovery endpoint unavailable: %v", err)
				}
				select {
				case <-agent.life.ctx.Done():
					return
				case <-time.After(30 * time.Second):
				}
			}
		})
	}

	log.Printf("homelab-agent v%s listening on %s (static=%s, mihomo=%s)", AgentVersion, cfg.ListenAddr, cfg.StaticDir, cfg.MihomoURL)
	newServer := func(addr string) *http.Server {
		return &http.Server{
			Addr:              addr,
			Handler:           agent.routes(),
			BaseContext:       func(net.Listener) context.Context { return agent.life.ctx },
			ReadHeaderTimeout: 10 * time.Second,
			ReadTimeout:       60 * time.Second,
			IdleTimeout:       120 * time.Second,
			// WriteTimeout stays 0 globally because SSE/WebSocket/speedtest/download
			// streams are long-lived; streaming handlers clear/manage deadlines via
			// http.NewResponseController where needed.
		}
	}
	srv := newServer(cfg.ListenAddr)
	var tlsSrv *http.Server
	if addr := strings.TrimSpace(cfg.TLSListenAddr); addr != "" {
		if cfg.TLSCertFile == "" || cfg.TLSKeyFile == "" {
			log.Fatal("-listen-tls requires both -tls-cert and -tls-key")
		}
		certs, err := newReloadingCert(cfg.TLSCertFile, cfg.TLSKeyFile)
		if err != nil {
			log.Fatalf("load TLS certificate: %v", err)
		}
		tlsSrv = newServer(addr)
		tlsSrv.TLSConfig = &tls.Config{
			MinVersion:     tls.VersionTLS12,
			GetCertificate: certs.GetCertificate,
		}
		log.Printf("homelab-agent HTTPS listening on %s (cert=%s)", addr, cfg.TLSCertFile)
		go func() {
			defer recoverTask("tls-listen")
			if err := tlsSrv.ListenAndServeTLS("", ""); err != nil && err != http.ErrServerClosed {
				log.Printf("https listener stopped: %v", err)
			}
		}()
	}
	sigCh := make(chan os.Signal, 2)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	done := make(chan struct{})
	go func() {
		defer recoverTask("main")
		defer close(done)
		sig := <-sigCh
		log.Printf("received signal %v, flushing telemetry & shutting down...", sig)
		shutdownAgent(agent, srv, tlsSrv)
	}()
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
	<-done
}
