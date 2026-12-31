// Command rolebatch provides an offline V5 batch editor for the local Go server.
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"dnflocal/internal/characters"
)

//go:embed ui.html
var html []byte

func exists(p string) bool {
	f, err := os.Stat(p)
	return err == nil && f.Mode().IsRegular()
}
func findServer(root string) (string, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	candidates := []string{filepath.Join(abs, "server"), abs}
	if strings.EqualFold(filepath.Base(abs), "launcher") {
		candidates = append(candidates, filepath.Join(filepath.Dir(abs), "server"))
	}
	for _, p := range candidates {
		if exists(filepath.Join(p, "configs", "characters.json")) && exists(filepath.Join(p, "catalogs", "cn-permanent", "starter.json")) {
			return p, nil
		}
	}
	return "", fmt.Errorf("没有找到 Go 服务端。请将覆盖包解压到 1-启动服务端.cmd 所在目录，并保留 server 子目录。当前路径 %s", abs)
}

func newApp(root, db string) (*app, error) {
	server, err := findServer(root)
	if err != nil {
		return nil, err
	}
	cat := filepath.Join(server, "catalogs", "cn-permanent")
	for _, f := range []string{"quests.json", "gameplay.json", "scripts-conquest.db"} {
		if !exists(filepath.Join(cat, f)) {
			return nil, fmt.Errorf("缺少 %s，请使用完整的 Go 服目录", f)
		}
	}
	policy, err := characters.LoadPolicy(filepath.Join(server, "configs", "characters.json"))
	if err != nil {
		return nil, err
	}
	if db == "" {
		if !exists(filepath.Join(server, "bin", "channelprobe-v5-cn.exe")) {
			return nil, errors.New("缺少配套的 channelprobe-v5-cn.exe。请将整个覆盖包解压到服务端根目录，旧版无法读取扩展角色和邮件增幅")
		}
		db = filepath.Join(server, "data", "characters.sqlite")
		dev := filepath.Join(filepath.Dir(server), "launcher", "data", "cn-merged", "characters.sqlite")
		if exists(filepath.Join(server, "go.mod")) && exists(dev) && !exists(db) {
			db = dev
		}
	}
	db, err = filepath.Abs(db)
	if err != nil {
		return nil, err
	}
	a := &app{path: db, catalog: cat, policy: policy}
	return a, a.presets()
}

func decode(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return errors.New("操作参数无效，请刷新页面")
	}
	if dec.Decode(&struct{}{}) != io.EOF {
		return errors.New("请求内容过长或格式有误")
	}
	return nil
}
func (a *app) endpoint(r *http.Request) (any, error) {
	switch r.URL.Path {
	case "/api/state":
		if err := decode(r, &struct{}{}); err != nil {
			return nil, err
		}
		s, _, err := a.inspect(r.Context())
		return s, err
	case "/api/preview":
		var q request
		if err := decode(r, &q); err != nil {
			return nil, err
		}
		return a.preview(r.Context(), q)
	case "/api/apply":
		var q struct {
			Ticket string `json:"ticket"`
		}
		if err := decode(r, &q); err != nil {
			return nil, err
		}
		// Completing an explicitly confirmed batch is independent of the tab.
		return a.apply(context.Background(), q.Ticket)
	}
	return nil, errors.New("未知操作")
}
func (a *app) handler(host, token string) http.Handler {
	page := bytes.ReplaceAll(html, []byte("__BATCH_TOKEN__"), []byte(token))
	var mu sync.Mutex
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; img-src data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		if origin := r.Header.Get("Origin"); r.Host != host || (origin != "" && origin != "http://"+host) {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		if r.Method == "GET" && r.URL.Path == "/" {
			h.Set("Content-Type", "text/html; charset=utf-8")
			w.Write(page)
			return
		}
		typ, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if r.Method != "POST" || typ != "application/json" || r.Header.Get("X-Session") != token {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 65536)
		h.Set("Content-Type", "application/json; charset=utf-8")
		mu.Lock()
		defer mu.Unlock()
		value, err := a.endpoint(r)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			value = map[string]string{"error": err.Error()}
		}
		json.NewEncoder(w).Encode(value)
	})
}

func run() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	root := flag.String("root", filepath.Dir(exe), "Go 服务端根目录")
	db := flag.String("db", "", "指定独立的角色存档路径")
	noBrowser := flag.Bool("no-browser", false, "不自动打开浏览器")
	check := flag.Bool("check", false, "只检查目录与存档，随后退出")
	flag.Parse()
	a, err := newApp(*root, *db)
	if err != nil {
		return err
	}
	fmt.Printf("史诗之路 · V5 一键起号工具（Go 本地服）\n存档 %s\n", a.path)
	if *check {
		s, _, err := a.inspect(context.Background())
		if err != nil {
			return err
		}
		fmt.Printf("转职 %d，已有角色 %d，存档占用 %t\n", len(a.jobs), len(s.Roles), s.Online)
		return nil
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer listener.Close()
	host := listener.Addr().String()
	url := "http://" + host + "/"
	fmt.Printf("打开 %s\n请保留本窗口，操作结束后按 Ctrl+C 或关闭窗口退出。\n", url)
	if !*noBrowser && runtime.GOOS == "windows" {
		cmd := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "rundll32.exe"), "url.dll,FileProtocolHandler", url)
		if err = cmd.Start(); err == nil {
			go cmd.Wait()
		} else {
			fmt.Println("请在浏览器手动打开上方地址。")
		}
	}
	srv := &http.Server{Handler: a.handler(host, rand.Text()), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 8192}
	return srv.Serve(listener)
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, strings.TrimSpace(err.Error()))
		if len(os.Args) == 1 {
			fmt.Println("按回车退出")
			fmt.Scanln()
		}
		os.Exit(1)
	}
}
