package main

import (
	"context"
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/Lewblue-pp/pokernight-pp/internal/server"
)

//go:embed all:web
var webAssets embed.FS

func main() {
	port := flag.Int("port", 8080, "HTTP server port")
	noBrowser := flag.Bool("no-browser", false, "Do not open browser automatically")
	flag.Parse()

	subFS, err := fs.Sub(webAssets, "web")
	if err != nil {
		log.Fatalf("failed to load embedded web assets: %v", err)
	}

	hub := server.NewHub()
	mux := http.NewServeMux()
	mux.HandleFunc("/ws", hub.HandleWS)
	mux.Handle("/", http.FileServer(http.FS(subFS)))

	addr := fmt.Sprintf(":%d", *port)
	srv := &http.Server{
		Addr:    addr,
		Handler: mux,
	}

	// Эндпоинт для остановки сервера из интерфейса (разрешен только с localhost)
	mux.HandleFunc("/api/shutdown", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		host, _, _ := net.SplitHostPort(r.RemoteAddr)
		ip := net.ParseIP(host)
		if ip == nil || !ip.IsLoopback() {
			http.Error(w, "Forbidden: only host can stop server", http.StatusForbidden)
			return
		}

		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("OK"))
		log.Println("Получена команда остановки из браузера. Завершение работы...")

		go func() {
			time.Sleep(200 * time.Millisecond)
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			_ = srv.Shutdown(ctx)
			os.Exit(0)
		}()
	})

	localURL := fmt.Sprintf("http://localhost:%d", *port)
	printBanner(*port, localURL)

	// Автооткрытие браузера через 400мс
	if !*noBrowser {
		go func() {
			time.Sleep(400 * time.Millisecond)
			openBrowser(localURL)
		}()
	}

	// Обработка Ctrl+C / SIGTERM
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Ошибка запуска сервера: %v", err)
		}
	}()

	<-stop
	log.Println("\nСервер остановлен. До встречи за столом!")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}

func printBanner(port int, localURL string) {
	fmt.Println("====================================================")
	fmt.Println("  ♠ pokernight-pp успешно запущен!")
	fmt.Printf("  Для вас:      %s\n", localURL)
	for _, ip := range getLocalIPs() {
		fmt.Printf("  Для друзей:   http://%s:%d\n", ip, port)
	}
	fmt.Println("----------------------------------------------------")
	fmt.Println("  Как закрыть:  нажмите Ctrl+C в этом окне")
	fmt.Println("                или кнопку «Выключить сервер» в игре")
	fmt.Println("====================================================")
}

func getLocalIPs() []string {
	var ips []string
	ifaces, err := net.Interfaces()
	if err != nil {
		return ips
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		if strings.HasPrefix(iface.Name, "docker") || strings.HasPrefix(iface.Name, "br-") {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			var ip net.IP
			switch v := addr.(type) {
				case *net.IPNet:
					ip = v.IP
				case *net.IPAddr:
					ip = v.IP
			}
			if ip == nil || ip.IsLoopback() {
				continue
			}
			if ip4 := ip.To4(); ip4 != nil {
				ips = append(ips, ip4.String())
			} else if len(ip) == net.IPv6len && (ip[0]&0xfe) == 0x02 {
				// Адрес сети Yggdrasil (200::/7)
				ips = append(ips, "["+ip.String()+"]")
			}
		}
	}
	return ips
}


func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "linux":
		cmd = exec.Command("xdg-open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	}
	if cmd != nil {
		_ = cmd.Start()
	}
}
