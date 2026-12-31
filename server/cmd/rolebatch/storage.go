package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"dnflocal/internal/characters"
	"modernc.org/sqlite"
)

var errBusy = errors.New("存档正被使用，请关闭对应服务端和 GM 工具后刷新")
var errChanged = errors.New("存档已变化，请刷新并重新预览")

// NewBackup and NewRestore operate on a complete SQLite snapshot, including
// any committed WAL pages left by the last server. Never copy a live main
// file alone or remove a player's journal.
func copyDB(c *sql.Conn, path string, restore bool) error {
	return c.Raw(func(raw any) error {
		db, ok := raw.(interface {
			NewBackup(string) (*sqlite.Backup, error)
			NewRestore(string) (*sqlite.Backup, error)
		})
		if !ok {
			return errors.New("数据库驱动不支持备份")
		}
		var b *sqlite.Backup
		var err error
		if restore {
			b, err = db.NewRestore(path)
		} else {
			b, err = db.NewBackup(path)
		}
		if err != nil {
			return err
		}
		more, stepErr := b.Step(-1)
		finishErr := b.Finish()
		if stepErr != nil {
			return stepErr
		}
		if more {
			return errors.New("SQLite 快照未完成")
		}
		return finishErr
	})
}
func fingerprint(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}
func withDB(ctx context.Context, path string, write bool, fn func(*sql.Conn) error) error {
	p := filepath.ToSlash(path)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	mode := "mode=ro"
	if write {
		mode = "mode=rw"
	} else if _, err := os.Stat(path + "-wal"); os.IsNotExist(err) {
		// No WAL to replay. Avoid creating sidecar files during inspection.
		mode += "&immutable=1"
	}
	uri := url.URL{Scheme: "file", Path: p, RawQuery: mode}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return err
	}
	defer db.Close()
	c, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer c.Close()
	if write {
		if _, err = c.ExecContext(ctx, "PRAGMA locking_mode=EXCLUSIVE; PRAGMA synchronous=FULL; BEGIN EXCLUSIVE; COMMIT"); err != nil {
			return fmt.Errorf("无法独占存档 %w", err)
		}
	}
	return fn(c)
}
func verifyDB(ctx context.Context, path string) error {
	return withDB(ctx, path, false, func(c *sql.Conn) error {
		var check string
		if e := c.QueryRowContext(ctx, "PRAGMA quick_check").Scan(&check); e != nil {
			return e
		}
		if check != "ok" {
			return fmt.Errorf("存档校验未通过 %s", check)
		}
		return nil
	})
}
func (a *app) snapshot(ctx context.Context, dst string) (string, error) {
	info, err := os.Lstat(a.path)
	if os.IsNotExist(err) {
		for _, suffix := range []string{"-wal", "-shm", "-journal"} {
			if _, e := os.Stat(a.path + suffix); !os.IsNotExist(e) {
				return "", errors.New("存档文件缺失但有残留日志，请先恢复存档")
			}
		}
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return "", errors.New("存档为空、链接或不是普通文件，请核对路径")
	}
	if err = checkOffline(a.path); err != nil {
		return "", err
	}
	err = withDB(ctx, a.path, false, func(c *sql.Conn) error {
		var n int
		if err := c.QueryRowContext(ctx, "SELECT COUNT(*) FROM characters WHERE account<>?", account).Scan(&n); err != nil {
			return fmt.Errorf("无法识别 Go 服角色表 %w", err)
		}
		if n != 0 {
			return errors.New("发现其他账号，已停止。本工具只处理 Go 本地服 local-stage1 存档")
		}
		return copyDB(c, dst, false)
	})
	if err != nil {
		return "", err
	}
	return fingerprint(dst)
}

func (a *app) inspect(ctx context.Context) (state, string, error) {
	s := state{Account: account, DB: a.path, Limit: characters.ExpandedCharacterSlots, Roles: []player{}, Jobs: a.jobs, Gifts: a.gifts, MaxAmp: maxAmp}
	dir, err := os.MkdirTemp("", "rolebatch-view-")
	if err != nil {
		return s, "", err
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "view.sqlite")
	stamp, err := a.snapshot(ctx, file)
	if errors.Is(err, errBusy) {
		s.Online = true
		return s, "", nil
	}
	if err != nil || stamp == "" {
		return s, stamp, err
	}
	err = withDB(ctx, file, false, func(c *sql.Conn) error {
		owned, e := a.petsByRole(ctx, c)
		if e != nil {
			return e
		}
		rows, e := c.QueryContext(ctx, "SELECT id,name,level,profession,options FROM characters WHERE account=? ORDER BY slot", account)
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			var r player
			var opts []byte
			if e := rows.Scan(&r.ID, &r.Name, &r.Level, &r.Profession, &opts); e != nil {
				return e
			}
			r.Growth = characters.CreationGrowth(opts)
			r.Pets = owned[r.ID]
			r.Special = characters.CharacterMode(opts) != characters.CharacterModeOrdinary || r.Level > 115
			r.Title = "未转职或不支持"
			for _, j := range a.jobs {
				if r.Profession == j.Profession && r.Growth == j.Growth {
					r.Job = j.ID
					r.Title = j.Names[0]
					break
				}
			}
			s.Roles = append(s.Roles, r)
		}
		return rows.Err()
	})
	return s, stamp, err
}

// Read only the six preset templates from the same snapshot that is signed
// for the preview. Equipped items and duplicates count as already owned.
func (a *app) petsByRole(ctx context.Context, c *sql.Conn) (map[int64][6]uint32, error) {
	var present bool
	if err := c.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name='items')").Scan(&present); err != nil || !present {
		return nil, err
	}
	index := make(map[uint32]int)
	for _, g := range a.gifts {
		if g.Pet {
			index[g.Item] = len(index)
		}
	}
	rows, err := c.QueryContext(ctx, "SELECT character_id,template FROM items WHERE space=7 OR (space=3 AND slot IN(26,27,28,29,33))")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	owned := make(map[int64][6]uint32)
	for rows.Next() {
		var id int64
		var item uint32
		if err := rows.Scan(&id, &item); err != nil {
			return nil, err
		}
		if i, ok := index[item]; ok {
			set := owned[id]
			set[i] = item
			owned[id] = set
		}
	}
	return owned, rows.Err()
}

// Check the stamp a second time under an exclusive SQLite lock. Publish
// through SQLite's atomic restore so a failed batch cannot partially apply.
func (a *app) publish(ctx context.Context, stage, stamp string) (string, error) {
	if stamp == "" {
		for _, suffix := range []string{"", "-shm", "-wal", "-journal"} {
			if _, e := os.Stat(a.path + suffix); !os.IsNotExist(e) {
				return "", errChanged
			}
		}
		return "", publishNew(stage, a.path)
	}
	if err := checkOffline(a.path); err != nil {
		return "", err
	}
	backup := ""
	err := withDB(ctx, a.path, true, func(c *sql.Conn) error {
		before := filepath.Join(filepath.Dir(stage), "original.sqlite")
		if err := copyDB(c, before, false); err != nil {
			return err
		}
		now, err := fingerprint(before)
		if err != nil {
			return err
		}
		if now != stamp {
			return errChanged
		}
		if err = verifyDB(ctx, before); err != nil {
			return err
		}
		dir := filepath.Join(filepath.Dir(a.path), "backups")
		if err = os.MkdirAll(dir, 0700); err != nil {
			return err
		}
		backup = filepath.Join(dir, "before-v5-"+time.Now().Format("20060102-150405.000000000")+".sqlite")
		if err = publishNew(before, backup); err != nil {
			return err
		}
		return copyDB(c, stage, true)
	})
	return backup, err
}
func (a *app) apply(ctx context.Context, ticket string) (result, error) {
	p := a.pending
	if p == nil || p.Ticket != ticket || time.Now().After(p.expires) {
		return result{}, errors.New("预览已失效或已执行，请刷新存档并重新预览")
	}
	a.pending = nil
	parent := filepath.Dir(a.path)
	if e := os.MkdirAll(parent, 0700); e != nil {
		return result{}, e
	}
	dir, err := os.MkdirTemp(parent, ".rolebatch-")
	if err != nil {
		return result{}, err
	}
	defer os.RemoveAll(dir)
	stage := filepath.Join(dir, "stage.sqlite")
	stamp, err := a.snapshot(ctx, stage)
	if err != nil {
		return result{}, err
	}
	if stamp != p.stamp {
		return result{}, errChanged
	}
	msg, err := a.execute(ctx, stage, p)
	if err != nil {
		return result{}, err
	}
	if info, e := os.Stat(stage + "-wal"); e == nil && info.Size() != 0 {
		return result{}, errors.New("测试副本仍有未合并日志，已停止提交")
	}
	if err = verifyDB(ctx, stage); err != nil {
		return result{}, err
	}
	backup, err := a.publish(ctx, stage, stamp)
	if err != nil {
		return result{}, fmt.Errorf("写入失败 %w", err)
	}
	return result{Summary: msg, Backup: backup, Warnings: []string{}}, nil
}
