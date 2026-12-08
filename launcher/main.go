package main

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"time"
)

//go:embed jogo.zip
var jogoZip []byte

const porta = 47831

func main() {
	zr, err := zip.NewReader(bytes.NewReader(jogoZip), int64(len(jogoZip)))
	if err != nil {
		fatal("Ficheiro do jogo danificado: " + err.Error())
	}
	raiz, err := fs.Sub(zr, "HM2027")
	if err != nil {
		fatal(err.Error())
	}
	url := fmt.Sprintf("http://127.0.0.1:%d/", porta)

	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", porta))
	if err != nil {
		// já está aberto (ou a porta está ocupada pelo próprio jogo): abre só outra janela
		abrir(url, nil)
		return
	}
	var ultimo atomic.Int64
	ultimo.Store(time.Now().UnixNano())
	fsrv := http.FileServer(http.FS(raiz))
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ultimo.Store(time.Now().UnixNano())
		w.Header().Set("Cache-Control", "no-cache")
		fsrv.ServeHTTP(w, r)
	})}
	go srv.Serve(ln)

	cmd := abrir(url, &ultimo)
	if cmd != nil {
		cmd.Wait() // janela própria: quando se fecha, o jogo termina
		return
	}
	// browser por defeito: termina ao fim de 3 h sem pedidos
	for {
		time.Sleep(time.Minute)
		if time.Since(time.Unix(0, ultimo.Load())) > 3*time.Hour {
			return
		}
	}
}

func dados() string {
	d, err := os.UserConfigDir()
	if err != nil {
		d = os.TempDir()
	}
	p := filepath.Join(d, "HoqueiManager2027", "perfil")
	os.MkdirAll(p, 0o755)
	return p
}

// abrir abre o jogo numa janela própria (Edge/Chrome em modo aplicação) e devolve o processo; nil se usou o browser por defeito.
func abrir(url string, _ *atomic.Int64) *exec.Cmd {
	for _, b := range browsers() {
		if _, err := os.Stat(b); err != nil {
			continue
		}
		c := exec.Command(b, "--app="+url, "--start-fullscreen", "--user-data-dir="+dados(), "--no-first-run", "--no-default-browser-check", "--disable-features=Translate")
		if err := c.Start(); err == nil {
			return c
		}
	}
	var c *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		c = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		c = exec.Command("open", url)
	default:
		c = exec.Command("xdg-open", url)
	}
	c.Start()
	return nil
}

func browsers() []string {
	switch runtime.GOOS {
	case "windows":
		var l []string
		for _, v := range []string{"ProgramFiles(x86)", "ProgramFiles", "LocalAppData"} {
			b := os.Getenv(v)
			if b == "" {
				continue
			}
			l = append(l, filepath.Join(b, `Microsoft\Edge\Application\msedge.exe`), filepath.Join(b, `Google\Chrome\Application\chrome.exe`))
		}
		return l
	case "darwin":
		return []string{"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", "/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge"}
	}
	return nil
}

func fatal(m string) {
	fmt.Fprintln(os.Stderr, m)
	os.Exit(1)
}
