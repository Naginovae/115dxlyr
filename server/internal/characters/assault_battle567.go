package characters

import (
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"encoding/json"
	"fmt"

	"time"
)

// Server-only candidate, never called from uncertain C15/C16 dispatch. The
// connection and attempt are server-owned, not fields trusted from a peer.
type AssaultRun567 struct {
	Role                                              int64
	ID, Source, Selection, Account, Connection, State string
	Dungeon, Map, CardGold                            uint32
	Attempt                                           uint32
	Started, Finished                                 int64
	Deaths                                            map[uint32]map[uint32]bool
	Spent                                             uint16
	Replay                                            bool
}
type AssaultAction567 struct {
	Kind                           string
	Map, Row, Monster, Destination uint32
}

const assaultBattleSchema567 = `CREATE TABLE IF NOT EXISTS assault_runs567(role INTEGER NOT NULL,id TEXT NOT NULL,account TEXT NOT NULL,state TEXT NOT NULL,payload BLOB NOT NULL,PRIMARY KEY(role,id));
CREATE UNIQUE INDEX IF NOT EXISTS assault_active567 ON assault_runs567(role) WHERE state IN ('fighting','dead','succeeded');
CREATE TABLE IF NOT EXISTS assault_operations567(role INTEGER NOT NULL,id TEXT NOT NULL,request TEXT NOT NULL,payload BLOB NOT NULL,result BLOB NOT NULL,PRIMARY KEY(role,id,request));
CREATE UNIQUE INDEX IF NOT EXISTS assault_used_selection567 ON assault_runs567(role,json_extract(payload,'$.Selection'),json_extract(payload,'$.Source'));`

func writeAssaultRun567(ctx context.Context, tx *sql.Tx, r AssaultRun567, create bool) error {
	b, e := json.Marshal(r)
	if e != nil {
		return e
	}
	if create {
		_, e = tx.ExecContext(ctx, "INSERT INTO assault_runs567 VALUES(?,?,?,?,?)", r.Role, r.ID, r.Account, r.State, b)
		return e
	}
	res, e := tx.ExecContext(ctx, "UPDATE assault_runs567 SET state=?,payload=? WHERE role=? AND id=? AND account=?", r.State, b, r.Role, r.ID, r.Account)
	if e != nil {
		return e
	}
	n, e := res.RowsAffected()
	if e != nil || n != 1 {
		return fmt.Errorf("missing assault owner")
	}
	return nil
}
func readAssaultRun567(ctx context.Context, tx *sql.Tx, role int64, id string) (AssaultRun567, error) {
	var r AssaultRun567
	var b []byte
	var acc, own, state string
	e := tx.QueryRowContext(ctx, "SELECT r.payload,r.account,c.account,r.state FROM assault_runs567 r JOIN characters c ON c.id=r.role WHERE r.role=? AND r.id=?", role, id).Scan(&b, &acc, &own, &state)
	if e != nil {
		return r, e
	}
	if acc != own || acc == "" {
		return r, fmt.Errorf("assault owner changed")
	}
	e = json.Unmarshal(b, &r)
	if e != nil || r.Role != role || r.ID != id || r.Account != acc || r.State != state {
		return r, fmt.Errorf("invalid assault checkpoint")
	}
	return r, nil
}
func (s *Store) BeginAssault567(ctx context.Context, role int64, p *catalog.AssaultBattlePlan567, source string, pos Position, at time.Time, selection, id, conn string) (AssaultRun567, error) {
	var out AssaultRun567
	if !p.Verified() || id == "" || conn == "" || selection == "" || len(id) > 240 || len(conn) > 240 || len(selection) > 240 {
		return out, fmt.Errorf("invalid assault admission identity")
	}
	if e := s.RefreshDailyFatigue(ctx, at); e != nil {
		return out, e
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, assaultBattleSchema567); e != nil {
		return out, e
	}
	prior, e := readAssaultRun567(ctx, tx, role, id)
	if e == nil {
		priorDay, _ := catalog.AssaultDayKey567(time.Unix(0, prior.Started))
		if prior.Selection != priorDay+":"+selection || prior.Source != p.Plan.Source || prior.Connection != conn {
			return out, fmt.Errorf("assault admission replay mismatch")
		}
		prior.Replay = true
		return prior, tx.Commit()
	}
	if e != sql.ErrNoRows {
		return out, e
	}
	st, e := assaultStatusTx567(ctx, tx, role, p.Plan, source, pos, at)
	if e != nil {
		return out, e
	}
	var root, dung uint32
	var fp string
	if e = tx.QueryRowContext(ctx, "SELECT root,dungeon,source FROM assault_choices567 WHERE role=? AND day=? AND request_key=?", role, st.Day, selection).Scan(&root, &dung, &fp); e != nil || fp != p.Plan.Source {
		return out, fmt.Errorf("missing valid assault selection")
	}
	var usedSelection bool
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM assault_runs567 WHERE role=? AND json_extract(payload,'$.Selection')=? AND json_extract(payload,'$.Source')=?)", role, st.Day+":"+selection, p.Plan.Source).Scan(&usedSelection); e != nil || usedSelection {
		return out, fmt.Errorf("assault selection already used")
	}
	allowed := false
	for _, m := range p.Plan.Available(st.Weekday, root, st.Normal, st.Hidden, st.Level) {
		allowed = allowed || m.Dungeon == dung
	}
	if !allowed {
		return out, fmt.Errorf("assault limit reached")
	}
	scene, ok := p.Scenes[dung]
	if !ok {
		return out, fmt.Errorf("missing assault scene")
	}
	mission := p.Plan.Missions[dung]
	var account string
	var used, limit uint16
	if e = tx.QueryRowContext(ctx, "SELECT account,fatigue_used,fatigue FROM characters WHERE id=?", role).Scan(&account, &used, &limit); e != nil || used >= limit {
		return out, fmt.Errorf("insufficient fatigue")
	}
	var mapID uint32
	for _, r := range scene.Dungeon.Rooms {
		if [2]byte{r.X, r.Y} == scene.Dungeon.Start {
			mapID = r.ID
		}
	}
	out = AssaultRun567{Role: role, ID: id, Account: account, Selection: st.Day + ":" + selection, Source: p.Plan.Source, Connection: conn, State: "fighting", Dungeon: dung, Map: mapID, Attempt: 1, Started: at.UnixNano(), Deaths: map[uint32]map[uint32]bool{}, Spent: min(uint16(mission.Fatigue), limit-used)}
	if e = writeAssaultRun567(ctx, tx, out, true); e != nil {
		return AssaultRun567{}, e
	}
	if _, e = planDungeonMaterials(ctx, tx, role, []DungeonEntryCost{{Amount: mission.Cost, Alternatives: []DungeonEntryMaterial{{Template: mission.Ticket}}}}, true); e != nil {
		return AssaultRun567{}, e
	}
	if _, e = tx.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS fatigue_events(event_key TEXT PRIMARY KEY,character_id INTEGER NOT NULL,amount INTEGER NOT NULL)"); e != nil {
		return AssaultRun567{}, e
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO fatigue_events VALUES(?,?,?)", fmt.Sprintf("assault:%d:%d:%s", role, at.UnixNano(), id), role, out.Spent); e != nil {
		return AssaultRun567{}, e
	}
	if _, e = tx.ExecContext(ctx, "UPDATE characters SET fatigue_used=? WHERE id=?", used+out.Spent, role); e != nil {
		return AssaultRun567{}, e
	}
	if e = s.grantCreatureExperienceTx(ctx, tx, role, out.Spent); e != nil {
		return AssaultRun567{}, e
	}
	if e = tx.Commit(); e != nil {
		return AssaultRun567{}, e
	}
	return out, nil
}
func (s *Store) AssaultAction567(ctx context.Context, role int64, p *catalog.AssaultBattlePlan567, id, conn, key string, attempt uint32, at time.Time, a AssaultAction567) (AssaultRun567, error) {
	var out AssaultRun567
	if !p.Verified() || role <= 0 || id == "" || conn == "" || key == "" || len(key) > 240 || at.IsZero() {
		return out, fmt.Errorf("invalid assault action")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, assaultBattleSchema567); e != nil {
		return out, e
	}
	r, e := readAssaultRun567(ctx, tx, role, id)
	if e != nil {
		return out, e
	}
	if r.Connection != conn || r.Attempt != attempt || r.Source != p.Plan.Source || at.UnixNano() < r.Started {
		return out, fmt.Errorf("assault session mismatch")
	}
	var req, prior []byte
	body, _ := json.Marshal(a)
	e = tx.QueryRowContext(ctx, "SELECT payload,result FROM assault_operations567 WHERE role=? AND id=? AND request=?", role, id, key).Scan(&req, &prior)
	if e == nil {
		if string(req) != string(body) {
			return out, fmt.Errorf("assault action replay conflict")
		}
		if e = json.Unmarshal(prior, &out); e != nil {
			return out, e
		}
		out.Replay = true
		return out, tx.Commit()
	}
	if e != sql.ErrNoRows {
		return out, e
	}
	scene, ok := p.Scenes[r.Dungeon]
	if !ok {
		return out, fmt.Errorf("missing assault scene")
	}
	room, ok := scene.Room(r.Map)
	if !ok {
		return out, fmt.Errorf("invalid assault map")
	}
	switch a.Kind {
	case "kill":
		if r.State != "fighting" || a.Map != r.Map || int(a.Row) >= len(room.Monsters) || room.Monsters[a.Row].Template != a.Monster || room.Monsters[a.Row].Team == 0 {
			return out, fmt.Errorf("invalid assault monster")
		}
		if r.Deaths[r.Map] == nil {
			r.Deaths[r.Map] = map[uint32]bool{}
		}
		if r.Deaths[r.Map][a.Row] {
			return out, fmt.Errorf("assault actor already dead")
		}
		r.Deaths[r.Map][a.Row] = true
		if r.Map == scene.Dungeon.ClearMap {
			bosses, alive := 0, 0
			for _, m := range room.Monsters {
				if m.Team != 0 && m.Rank == 3 {
					bosses++
					if !r.Deaths[r.Map][m.Row] {
						alive++
					}
				}
			}
			if bosses > 0 && alive == 0 {
				// Old C# clear count belongs to successfully defeated result period;
				// freeze genuine card gold and reserve its credit in this same transaction.
				day, _ := catalog.AssaultDayKey567(at)
				var level uint32
				if e = tx.QueryRowContext(ctx, "SELECT level FROM characters WHERE id=?", role).Scan(&level); e != nil {
					return out, e
				}
				r.CardGold, e = scene.CardGold(level)
				if e != nil {
					return out, e
				}
				if _, e = tx.ExecContext(ctx, "INSERT INTO assault_usage567 VALUES(?,?,0,0) ON CONFLICT DO NOTHING", role, day); e != nil {
					return out, e
				}
				q := "UPDATE assault_usage567 SET normal=normal+1 WHERE role=? AND day=? AND normal<3"
				if p.Plan.Missions[r.Dungeon].Root == p.Plan.HiddenRoot {
					q = "UPDATE assault_usage567 SET hidden=hidden+1 WHERE role=? AND day=? AND hidden<1"
				}
				res, e := tx.ExecContext(ctx, q, role, day)
				if e != nil {
					return out, e
				}
				n, e := res.RowsAffected()
				if e != nil || n != 1 {
					return out, fmt.Errorf("assault clear quota exhausted")
				}
				r.State = "succeeded"
				r.Finished = at.UnixNano()
			}
		}
	case "move":
		if r.State != "fighting" || a.Map != r.Map {
			return out, fmt.Errorf("invalid assault move")
		}
		for _, m := range room.Monsters {
			if m.Team != 0 && !r.Deaths[r.Map][m.Row] {
				return out, fmt.Errorf("room not cleared")
			}
		}
		if !scene.Move(r.Map, a.Destination) {
			return out, fmt.Errorf("assault doors do not connect")
		}
		r.Map = a.Destination
	case "death":
		if r.State != "fighting" || a.Map != r.Map {
			return out, fmt.Errorf("invalid assault death")
		}
		r.State = "dead"
	case "abandon":
		if r.State != "fighting" && r.State != "dead" {
			return out, fmt.Errorf("invalid assault abandon")
		}
		r.State = "abandoned"
	case "claim":
		if r.State != "succeeded" {
			return out, fmt.Errorf("assault card not available")
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO wallets(character_id,gold) VALUES(?,0) ON CONFLICT DO NOTHING", role); e != nil {
			return out, e
		}
		res, e := tx.ExecContext(ctx, "UPDATE wallets SET gold=gold+? WHERE character_id=? AND gold<=4294967295-?", r.CardGold, role, r.CardGold)
		if e != nil {
			return out, e
		}
		n, e := res.RowsAffected()
		if e != nil || n != 1 {
			return out, fmt.Errorf("gold wallet capacity")
		}
		r.State = "complete"
	default:
		return out, fmt.Errorf("unsupported assault action")
	}
	if e = writeAssaultRun567(ctx, tx, r, false); e != nil {
		return out, e
	}
	result, e := json.Marshal(r)
	if e != nil {
		return out, e
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO assault_operations567 VALUES(?,?,?,?,?)", role, id, key, body, result); e != nil {
		return out, e
	}
	if e = tx.Commit(); e != nil {
		return out, e
	}
	return r, nil
}
