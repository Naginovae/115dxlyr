package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"dnflocal/internal/adminweb"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
)

type settings struct {
	Database, Index, Out, Catalog, Source, Addr string
	ScriptCache, Build, AutoRoot                string
	ExpectedSave                                string
	Permanent, Open, CNMail                     bool
}
type session struct {
	PID      int    `json:"pid"`
	URL      string `json:"url"`
	Database string `json:"database"`
	Index    string `json:"index"`
}

func main() {
	var cfg settings
	var launcher string
	flag.StringVar(&cfg.Database, "database", "", "existing Go save database")
	flag.StringVar(&cfg.Index, "index", "", "legacy PVF item index")
	flag.StringVar(&cfg.Out, "out", "", "private runtime and backup directory")
	flag.StringVar(&cfg.Addr, "addr", "127.0.0.1:18088", "loopback only")
	flag.StringVar(&cfg.Catalog, "catalog", "", "CN catalog folder")
	flag.StringVar(&launcher, "launcher", "", "read paths from launcher.json")
	flag.StringVar(&cfg.ExpectedSave, "expect-save", "", "refuse to open a different save from the signed-in desktop profile")
	flag.BoolVar(&cfg.Open, "open", len(os.Args) == 1, "open management UI in the system browser")
	flag.Parse()
	// Explorer supplies the folder as one positional argument on drag and drop.
	if flag.NArg() == 1 {
		cfg.AutoRoot = flag.Arg(0)
		if len(os.Args) == 2 {
			cfg.Open = true
		}
	} else if flag.NArg() > 1 {
		showError("一次只能选择一个服务端文件夹。")
		return
	}
	if err := run(cfg, launcher); err != nil {
		if errors.Is(err, errSelectionCanceled) {
			return
		}
		fmt.Fprintln(os.Stderr, err)
		if cfg.Open {
			showError(err.Error())
		}
		os.Exit(1)
	}
}

func resolve(base, p string) string {
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Join(base, p)
}
func (c *settings) configure(launcher string) error {
	auto := launcher == "" && c.Database == "" && c.Index == "" && c.Catalog == ""
	if c.AutoRoot != "" && !auto {
		return errors.New("服务端文件夹不能与手动配置路径同时指定")
	}
	if auto {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		c.AutoRoot, launcher, err = c.discoverLauncher(filepath.Dir(exe), localServerRunning, chooseServerFolder)
		if err != nil {
			return err
		}
	}
	if launcher != "" {
		if c.Database != "" || c.Index != "" || c.Catalog != "" {
			return errors.New("登录器配置和手动目录不能同时指定")
		}
		abs, err := filepath.Abs(launcher)
		if err != nil {
			return err
		}
		raw, err := os.ReadFile(abs)
		if err != nil {
			return err
		}
		var src struct {
			Server struct {
				DatabaseFile, Cwd string
				Args              []string
			}
		}
		if err = json.Unmarshal(raw, &src); err != nil {
			return err
		}
		srv := src.Server
		if srv.DatabaseFile == "" || len(srv.Args)%2 != 0 {
			return errors.New("登录器缺少存档路径或启动参数不完整")
		}
		flags := map[string]string{}
		for i := 0; i < len(srv.Args); i += 2 {
			flags[srv.Args[i]] = srv.Args[i+1]
		}
		if flags["-source-pvf-sha256"] == "" || flags["-item-name-index"] == "" {
			return errors.New("当前登录器没有设置国服物品目录")
		}
		base := filepath.Dir(abs)
		c.Database = resolve(base, srv.DatabaseFile)
		c.Database, err = desktopSave(c.AutoRoot, launcher, c.Database)
		if err != nil {
			return err
		}
		cwd := resolve(base, srv.Cwd)
		c.Index = resolve(cwd, flags["-item-name-index"])
		c.ScriptCache = resolve(cwd, flags["-script-cache"])
		c.Catalog = filepath.Dir(c.Index)
		c.Source = flags["-source-pvf-sha256"]
		c.Permanent = flags["-permanent-items"] == "true"
		c.Build = flags["-client-build"]
		c.CNMail = c.Build == "56.0.21.0" || c.Build == "56.7.15.0"
		for _, k := range []string{"-script-cache", "-gameplay-catalog", "-quest-catalog"} {
			if filepath.Dir(resolve(cwd, flags[k])) != c.Catalog {
				return fmt.Errorf("登录器的 %s 和物品目录不一致", k)
			}
		}
	}
	if c.Database == "" {
		return errors.New("必须指定已有存档")
	}
	if c.Out == "" {
		c.Out = filepath.Join(filepath.Dir(c.Database), "gm")
	}
	if c.Catalog != "" {
		if c.ScriptCache == "" {
			c.ScriptCache = filepath.Join(c.Catalog, "scripts.db")
		}
		raw, err := os.ReadFile(filepath.Join(c.Catalog, "source.json"))
		if err != nil {
			return err
		}
		var src pvf.ArchiveSnapshot
		if err = json.Unmarshal(raw, &src); err != nil {
			return err
		}
		if src.Checksum == "" || (c.Source != "" && (src.Checksum != c.Source || src.PermanentItems != c.Permanent)) {
			return errors.New("服务端和目录的版本或物品期限模式不一致")
		}
		c.Source, c.Permanent = src.Checksum, src.PermanentItems
		if c.Index == "" {
			c.Index = filepath.Join(c.Catalog, "items.db")
		}
	} else {
		if c.Index == "" {
			return errors.New("未指定物品索引")
		}
		c.Source = "1efd0c5a1d8250656f66a874069387218766104cad515efaf1751bf3ebdc9e07"
	}
	for _, p := range []*string{&c.Database, &c.Index, &c.Out} {
		path, e := filepath.Abs(*p)
		if e != nil {
			return e
		}
		*p = path
	}
	for _, p := range []string{c.Database, c.Index} {
		fi, e := os.Stat(p)
		if os.IsNotExist(e) && c.AutoRoot != "" {
			if p == c.Database {
				return fmt.Errorf("所选服务端还没有当前账号的存档。请先用该目录的启动器登录，启动服务端并创建角色。\n%s", c.AutoRoot)
			}
			return fmt.Errorf("未找到物品索引，请检查所选服务端的资料是否完整。\n%s", p)
		}
		if e != nil {
			return e
		}
		if !fi.Mode().IsRegular() || fi.Size() == 0 {
			return fmt.Errorf("文件为空或无效 %s", p)
		}
	}
	return nil
}

func sqlitePath(p, mode string) string {
	path := filepath.ToSlash(p)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	u := url.URL{Scheme: "file", Path: path, RawQuery: "mode=" + mode}
	return u.String()
}

func checkSave(c settings) error {
	d, err := sql.Open("sqlite", sqlitePath(c.Database, "ro"))
	if err != nil {
		return err
	}
	defer d.Close()
	var n int
	err = d.QueryRow("SELECT count(*) FROM sqlite_schema WHERE type='table' AND name IN ('characters','items','stackable_items','experience','wallets','account_cera_v109','quests','item_growth','tutorial_progress')").Scan(&n)
	if err != nil {
		return err
	}
	if n != 9 {
		return errors.New("当前文件不是已初始化的 Go 服务端存档，请先登录一次游戏")
	}
	var ok bool
	if err = d.QueryRow("SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE name='character_initial_state')").Scan(&ok); err != nil {
		return err
	}
	if ok {
		if err = d.QueryRow("SELECT count(*) FROM character_initial_state WHERE source_sha256<>?", c.Source).Scan(&n); err != nil {
			return err
		}
		if n != 0 {
			return errors.New("角色与物品目录的数据来源不一致，未打开存档")
		}
	}
	return nil
}

// Keep the session URL compatible with existing desktop profile discovery.
func dashboardURL(u, build string) string {
	if build == "56.7.15.0" {
		return strings.Replace(u, "/#", "/v18/#", 1)
	}
	return u
}

func run(c settings, launcher string) error {
	host, _, err := net.SplitHostPort(c.Addr)
	if err != nil || host != "127.0.0.1" {
		return errors.New("仅允许本机 127.0.0.1")
	}
	if err = c.configure(launcher); err != nil {
		return err
	}
	if c.ExpectedSave != "" && !strings.EqualFold(filepath.Clean(c.ExpectedSave), c.Database) {
		return errors.New("当前服务端与所选账号的存档不一致，请先启动该账号的新版服务端")
	}
	runFile := filepath.Join(c.Out, "run.json")
	ln, err := net.Listen("tcp4", c.Addr)
	// On an account change the old dashboard releases its port on the next
	// profile check. Allow time for that update on a quick second launch.
	if err != nil && c.ExpectedSave != "" {
		for n := 0; n < 10 && err != nil; n++ {
			if _, e := os.Stat(runFile); e == nil {
				break
			}
			time.Sleep(200 * time.Millisecond)
			ln, err = net.Listen("tcp4", c.Addr)
		}
	}
	if err != nil {
		// A second double click reopens the existing local dashboard.
		if c.Open {
			if raw, e := os.ReadFile(runFile); e == nil {
				var prev session
				if json.Unmarshal(raw, &prev) == nil && prev.PID > 0 && strings.EqualFold(filepath.Clean(prev.Database), c.Database) && strings.EqualFold(filepath.Clean(prev.Index), c.Index) {
					prefix := "http://" + c.Addr + "/#"
					token, ok := strings.CutPrefix(prev.URL, prefix)
					if _, e = hex.DecodeString(token); ok && e == nil && len(token) == 64 {
						return openPage(dashboardURL(prev.URL, c.Build))
					}
				}
			}
		}
		return fmt.Errorf("GM 端口不可用。若有其他存档的 GM 正在运行，请先在原页面点击「关闭 GM 工具」再重试。\n%w", err)
	}
	defer ln.Close()
	db, err := sql.Open("sqlite", sqlitePath(c.Index, "ro"))
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(3)
	var hash string
	if err = db.QueryRow("SELECT value FROM meta WHERE key='source'").Scan(&hash); err != nil {
		return err
	}
	if hash != c.Source {
		return errors.New("物品索引与服务端版本不一致")
	}
	if err = checkSave(c); err != nil {
		return err
	}
	web := &adminweb.Server{Index: db, Host: ln.Addr().String(), PermanentItems: c.Permanent, Direct: c.Catalog != "", CNMail: c.CNMail}
	web.SaveName = filepath.Base(filepath.Dir(c.Database))
	web.SavePath = c.Database
	web.Build = c.Build
	if c.AutoRoot != "" {
		web.SaveName = desktopSaveLabel(c.AutoRoot, c.Database)
		web.CheckTarget = func() error { return c.checkTarget(localServerRunning) }
	}
	if web.Direct {
		a, e := pvf.OpenScriptCache(c.ScriptCache)
		if e != nil {
			return e
		}
		defer a.Close()
		a.SetPermanentItems(c.Permanent)
		web.AvatarEquipment, e = catalog.NewPVFEquipmentLookup(a)
		if e != nil {
			return e
		}
		g, e := catalog.ImportGMGrowth(a)
		if e == nil && (c.Build == "56.7.15.0" || c.Build == "56.0.21.0") {
			web.Amplification, e = adminweb.GMAmplification(a)
		}
		if e == nil && c.Build == "56.7.15.0" && c.CNMail {
			packages, packageErr := catalog.ImportGMPackages(a)
			if packageErr != nil {
				fmt.Fprintln(os.Stderr, "Native GM package disabled:", packageErr)
			} else {
				web.SpecialPackages = packages
			}
		}
		if e != nil {
			return e
		}
		if g.Source.Checksum != hash || g.ExperienceForLevel(115) == 0 {
			return errors.New("角色成长表与当前资料不匹配")
		}
		web.Game = &g
		web.QuestNames, err = adminweb.LoadInspectQuests(filepath.Join(c.Catalog, "quests.json"), hash)
		if err != nil {
			return err
		}
	}
	// The save exists and has been checked before opening a writable handle.
	s, err := characters.Open(c.Database)
	if err != nil {
		return err
	}
	defer s.Close()
	web.Store = s
	if !web.Direct || web.CNMail {
		if err = s.OpenMail(context.Background()); err != nil {
			return err
		}
	}
	if err = os.MkdirAll(c.Out, 0700); err != nil {
		return err
	}
	web.Backup = func(ctx context.Context) (string, error) {
		folder := filepath.Join(c.Out, "backups")
		if e := os.MkdirAll(folder, 0700); e != nil {
			return "", e
		}
		target := filepath.Join(folder, "characters-"+time.Now().Format("20060102-150405.000000000")+".sqlite")
		if e := s.AdminSnapshot(ctx, target); e != nil {
			return "", e
		}
		return target, nil
	}
	b := make([]byte, 32)
	if _, err = rand.Read(b); err != nil {
		return err
	}
	web.Token = hex.EncodeToString(b)
	run := session{os.Getpid(), "http://" + web.Host + "/#" + web.Token, c.Database, c.Index}
	raw, err := json.Marshal(run)
	if err != nil {
		return err
	}
	if err = os.WriteFile(runFile, raw, 0600); err != nil {
		return err
	}
	defer func() {
		if latest, e := os.ReadFile(runFile); e == nil && string(latest) == string(raw) {
			_ = os.Remove(runFile)
		}
	}()
	srv := http.Server{Handler: web, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 25 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16384}
	stop := make(chan struct{}, 1)
	web.Shutdown = func() {
		select {
		case stop <- struct{}{}:
		default:
		}
	}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()
	// A new selected profile owns a different database. Retire the old
	// dashboard so opening GM again cannot silently reuse its port.
	if c.AutoRoot != "" {
		quit := make(chan struct{})
		defer close(quit)
		go func() {
			tick := time.NewTicker(1500 * time.Millisecond)
			defer tick.Stop()
			for {
				select {
				case <-quit:
					return
				case <-tick.C:
					if c.checkTarget(localServerRunning) != nil {
						web.Shutdown()
						return
					}
				}
			}
		}()
	}
	fmt.Println("ADMIN_READY http://" + web.Host)
	if c.Open {
		if err = openPage(dashboardURL(run.URL, c.Build)); err != nil {
			_ = srv.Close()
			return err
		}
	}
	select {
	case <-stop:
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		return srv.Shutdown(ctx)
	case err = <-done:
		return err
	}
}
