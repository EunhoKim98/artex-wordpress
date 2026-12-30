// artex-ego-bridge runs beside Ego Lite on the Windows host. It never installs
// software or accesses a personal browser profile.
package main

import (
	"context"
	"encoding/hex"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Autumn-27/artex/internal/egobridge"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:9477", "loopback address for the authenticated bridge")
	artexURL := flag.String("artex-url", "http://127.0.0.1:8787", "ARTEX origin reachable from Windows")
	tokenPath := flag.String("token-file", "keys/ego-bridge.token", "pairing token file shared with ARTEX")
	executable := flag.String("ego-executable", "", "installed ego.exe; discovered when empty")
	root := flag.String("profile-root", "", "private task profile directory")
	flag.Parse()
	if runtime.GOOS != "windows" {
		log.Fatal("run artex-ego-bridge on the Windows host that has Ego Lite installed")
	}
	host, _, err := net.SplitHostPort(*listen)
	if err != nil {
		log.Fatal("listen must be a loopback IP and port")
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		log.Fatal("listen must use a loopback IP")
	}
	raw, err := os.ReadFile(*tokenPath)
	if err != nil {
		log.Fatal("pairing token file is missing; generate keys/ego-bridge.token before starting")
	}
	token := strings.TrimSpace(string(raw))
	decoded, err := hex.DecodeString(token)
	if err != nil || len(decoded) != 32 {
		log.Fatal("pairing token must contain 64 hexadecimal characters")
	}
	if *executable == "" {
		*executable = egobridge.FindEgo()
	}
	if *root == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			log.Fatal("cannot locate the Windows application data directory")
		}
		*root = filepath.Join(base, "ARTEX", "ego-profiles")
	}
	bridge, err := egobridge.NewHost(egobridge.HostConfig{Token: token, CallbackBase: *artexURL, Executable: *executable, ProfileRoot: *root})
	if err != nil {
		log.Fatal(err)
	}
	defer bridge.Close()
	server := &http.Server{Addr: *listen, Handler: bridge, ReadHeaderTimeout: 10 * time.Second, MaxHeaderBytes: 16 << 10}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	go func() {
		<-ctx.Done()
		bridge.Close()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	fmt.Printf("ARTEX Ego bridge listening on %s\n", *listen)
	if *executable == "" {
		fmt.Println("Ego Lite is not installed; authenticated health checks work, browser sessions remain unavailable.")
	}
	if err = server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
