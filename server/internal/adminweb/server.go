package adminweb

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed index.html gm.css gm.js v18/index.html v18/gm.js v18/gm.css
var webFiles embed.FS

type Server struct {
	SaveName, SavePath, Build      string
	CheckTarget                    func() error
	Store                          *characters.Store
	Index                          *sql.DB
	Token, Host                    string
	PermanentItems, Direct, CNMail bool
	QuestNames                     map[uint32]string
	Game                           *catalog.Gameplay
	Amplification                  *catalog.Amplification
	AvatarEquipment                *catalog.PVFEquipmentLookup
	SpecialPackages                *catalog.GMPackageCatalog
	Backup                         func(context.Context) (string, error)
	Shutdown                       func()
	mutation                       sync.Mutex
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Frame-Options", "DENY")
	if r.Host != s.Host {
		http.Error(w, "invalid host", 403)
		return
	}
	if origin := r.Header.Get("Origin"); origin != "" && origin != "http://"+s.Host {
		http.Error(w, "invalid origin", 403)
		return
	}
	if r.Method == "GET" {
		if r.URL.Path == "/favicon.ico" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		name := map[string]string{"/": "index.html", "/gm.js": "gm.js", "/gm.css": "gm.css", "/v18/": "v18/index.html", "/v18/gm.js": "v18/gm.js", "/v18/gm.css": "v18/gm.css"}[r.URL.Path]
		if name != "" {
			w.Header().Set("Content-Type", map[string]string{"index.html": "text/html", "gm.js": "text/javascript", "gm.css": "text/css"}[strings.TrimPrefix(name, "v18/")]+"; charset=utf-8")
			w.Header().Set("Content-Security-Policy", "default-src 'self'; object-src 'none'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
			data, _ := webFiles.ReadFile(name)
			w.Write(data)
			return
		}
	}
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if token == "" || !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") || len(token) != len(s.Token) || subtle.ConstantTimeCompare([]byte(token), []byte(s.Token)) != 1 {
		http.Error(w, "管理授权无效，请通过启动器提供的链接打开", 401)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	r = r.WithContext(ctx)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	var value any
	var err error
	if r.Method == "POST" {
		s.mutation.Lock()
		defer s.mutation.Unlock()
	}
	switch {
	case r.Method == "GET" && r.URL.Path == "/api/roles":
		if s.Game != nil {
			value, err = s.Store.AdminProgressRoles(ctx, s.Game)
		} else {
			value, err = s.Store.AdminRoles(ctx)
		}
	case r.Method == "GET" && r.URL.Path == "/api/mails" && (!s.Direct || s.CNMail):
		var role int64
		role, err = strconv.ParseInt(r.URL.Query().Get("role"), 10, 64)
		if err == nil {
			value, err = s.mailHistory(ctx, role)
		}
	case r.Method == "GET" && r.URL.Path == "/api/inspect":
		var role int64
		role, err = strconv.ParseInt(r.URL.Query().Get("role"), 10, 64)
		if err == nil {
			value, err = s.inspect(ctx, role)
		}
	case r.Method == "GET" && r.URL.Path == "/api/history":
		var exists bool
		exists, err = s.Store.HasAdminHistory(ctx)
		if err == nil && exists {
			value, err = s.Store.AdminHistory(ctx)
		} else {
			value = []characters.AdminOperation{}
		}
	case r.Method == "GET" && r.URL.Path == "/api/meta":
		var counts, hash string
		err = s.Index.QueryRowContext(ctx, `SELECT value FROM meta WHERE key='counts'`).Scan(&counts)
		if err == nil {
			err = s.Index.QueryRowContext(ctx, `SELECT value FROM meta WHERE key='source'`).Scan(&hash)
		}
		value = map[string]any{"saveName": s.SaveName, "savePath": s.SavePath, "build": s.Build, "counts": json.RawMessage(counts), "source": hash, "permanent": s.PermanentItems, "direct": s.Direct, "cnMail": s.Direct && s.CNMail, "progress": s.Game != nil, "backup": s.Backup != nil, "shutdown": s.Shutdown != nil,
			"specialPackages": s.SpecialPackages != nil, "itemParts": itemParts, "armorFabrics": armorFabrics, "jobTags": jobTags,
		}
	case r.Method == "GET" && r.URL.Path == "/api/items":
		value, err = s.search(ctx, r)
	case r.Method == "POST" && r.URL.Path == "/api/backup" && s.Backup != nil:
		var path string
		if err = decode(w, r, &struct{}{}); err == nil {
			path, err = s.Backup(ctx)
		}
		value = map[string]string{"file": path}
	case r.Method == "POST" && r.URL.Path == "/api/stop" && s.Shutdown != nil:
		if err = decode(w, r, &struct{}{}); err == nil {
			value = map[string]bool{"stopped": true}
			defer s.Shutdown()
		}
	case r.Method == "POST" && r.URL.Path == "/api/native-preview" && s.SpecialPackages != nil:
		var req nativePackageRequest
		if err = decode(w, r, &req); err == nil {
			value, err = s.nativePreview(ctx, req)
		}
	case r.Method == "POST" && r.URL.Path == "/api/native-send" && s.SpecialPackages != nil:
		var req nativePackageRequest
		if err = decode(w, r, &req); err == nil {
			value, err = s.nativeSend(ctx, req)
		}
	case r.Method == "POST" && r.URL.Path == "/api/grant" && s.Direct:
		var req grantRequest
		if err = decode(w, r, &req); err == nil {
			value, err = s.grant(ctx, req)
		}
	case r.Method == "POST" && r.URL.Path == "/api/progress" && s.Game != nil:
		var req struct {
			Key    string
			Role   int64
			Action string
			Value  uint32
		}
		err = decode(w, r, &req)
		if err == nil {
			err = s.beforeWrite(ctx, req.Role)
		}
		if err == nil {
			var result string
			result, err = s.Store.AdminProgress(ctx, req.Key, req.Role, req.Action, req.Value, s.Game)
			value = json.RawMessage(result)
		}
	case r.Method == "POST" && r.URL.Path == "/api/recharge":
		var req struct {
			Key      string
			Role     int64
			Currency string
			Amount   uint32
		}
		err = decode(w, r, &req)
		if err == nil {
			err = s.beforeWrite(ctx, req.Role)
		}
		if err == nil {
			var result string
			result, err = s.Store.AdminRecharge(ctx, req.Key, req.Role, req.Currency, req.Amount)
			value = json.RawMessage(result)
		}
	case r.Method == "POST" && r.URL.Path == "/api/mail" && (!s.Direct || s.CNMail):
		var req struct {
			Key                        string
			Role                       int64
			Body                       string
			Gold, Item, Count          uint32
			Reinforcement, AmplifyType byte
		}
		err = decode(w, r, &req)
		if err == nil {
			assets := characters.MailAssets{Gold: req.Gold}
			if req.Item != 0 {
				var item Item
				item, err = s.item(ctx, req.Item)
				if err == nil && item.MailReason != "" {
					err = fmt.Errorf("%s", item.MailReason)
				}
				if err == nil && (req.Count == 0 || req.Count > maxMailCount(item)) {
					err = fmt.Errorf("数量须在1与PVF堆叠上限之间")
				}
				if err == nil {
					var content characters.MailAttachment
					content, err = s.resolveGrowth(item, req.Count, req.Reinforcement, req.AmplifyType)
					if err == nil {
						assets.Items = []characters.MailAttachment{content}
					}
				}
			} else if req.Reinforcement != 0 || req.AmplifyType != 0 {
				err = fmt.Errorf("请选择可强化或增幅的装备")
			}
			if err == nil && s.Direct {
				if len(assets.Items) != 1 || req.Gold != 0 || !(characters.CNMail{Attachment: assets.Items[0]}).Supported() {
					err = fmt.Errorf("角色邮件仅支持一件普通装备或一组可堆叠道具")
				}
			} else if err == nil {
				_, err = gamewire.MailTextList([]characters.Mail{{ID: 1, SenderID: req.Role, Sender: "测试管理员", Body: req.Body, State: 1, Created: uint32(time.Now().Unix()), Assets: assets}})
			}
			if err == nil {
				err = s.beforeWrite(ctx, req.Role)
			}
			if err == nil {
				var result string
				result, err = s.Store.AdminSendMail(ctx, req.Key, req.Role, req.Body, assets)
				value = json.RawMessage(result)
			}
		}
	default:
		http.Error(w, "not found", 404)
		return
	}
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	json.NewEncoder(w).Encode(value)
}
func decode(w http.ResponseWriter, r *http.Request, v any) error {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		return fmt.Errorf("JSON required")
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	d.DisallowUnknownFields()
	if e := d.Decode(v); e != nil {
		return e
	}
	if d.Decode(new(any)) != io.EOF {
		return fmt.Errorf("extra JSON body")
	}
	return nil
}
