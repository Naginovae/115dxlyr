package adminweb

import (
	"context"
	"crypto/sha256"
	"dnflocal/internal/characters"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
)

type nativePackageRequest struct {
	Key, Kind, Digest string
	Roles             []int64
	All               bool
}
type nativePackagePreview struct {
	Plan   characters.AdminNativePlan
	Digest string
	Items  int
}

func (s *Server) nativePreview(ctx context.Context, req nativePackageRequest) (nativePackagePreview, error) {
	var out nativePackagePreview
	if s.SpecialPackages == nil || !s.Direct || !s.CNMail || s.Build != "56.7.15.0" {
		return out, fmt.Errorf("native GM packages unavailable")
	}
	if req.All && len(req.Roles) != 0 || !req.All && len(req.Roles) == 0 || len(req.Roles) > 200 {
		return out, fmt.Errorf("explicit current or all roles required")
	}
	roles, e := s.Store.AdminNativeRoles(ctx)
	if e != nil {
		return out, e
	}
	selected := map[int64]bool{}
	for _, id := range req.Roles {
		if id <= 0 || selected[id] {
			return out, fmt.Errorf("invalid role selection")
		}
		selected[id] = true
	}
	out.Plan.Kind = req.Kind
	for _, r := range roles {
		if !req.All && !selected[r.Role] {
			continue
		}
		p := characters.AdminNativeRolePlan{Role: r.Role, Name: r.Name, Profession: r.Profession, Growth: r.Growth}
		if req.Kind == "slots" {
			p.SlotBefore = r.SlotFlags
			p.SlotAfter = r.SlotFlags | characters.SlotSupport | characters.SlotMagicStone | characters.SlotEarring
		} else {
			p.Items, e = s.SpecialPackages.Plan(r.Profession, r.Growth, req.Kind)
			if e != nil {
				return out, fmt.Errorf("%s: %w", r.Name, e)
			}
		}
		out.Items += len(p.Items)
		out.Plan.Roles = append(out.Plan.Roles, p)
	}
	if len(out.Plan.Roles) == 0 || len(out.Plan.Roles) > 200 || !req.All && len(out.Plan.Roles) != len(selected) {
		return out, fmt.Errorf("selected local roles unavailable")
	}
	sort.Slice(out.Plan.Roles, func(i, j int) bool { return out.Plan.Roles[i].Role < out.Plan.Roles[j].Role })
	raw, e := json.Marshal(out.Plan)
	if e != nil {
		return out, e
	}
	digest := sha256.Sum256(raw)
	out.Digest = hex.EncodeToString(digest[:])
	return out, nil
}
func (s *Server) nativeSend(ctx context.Context, req nativePackageRequest) (any, error) {
	if len(req.Key) < 16 || len(req.Key) > 128 || len(req.Digest) != 64 {
		return nil, fmt.Errorf("missing operation key or preview digest")
	}
	if result, ok, e := s.Store.AdminNativeReceipt(ctx, req.Key, req.Digest); e != nil || ok {
		return json.RawMessage(result), e
	}
	p, e := s.nativePreview(ctx, req)
	if e != nil {
		return nil, e
	}
	if req.Digest == "" || req.Digest != p.Digest {
		return nil, fmt.Errorf("preview changed; regenerate and confirm")
	}
	if len(req.Key) < 16 || len(req.Key) > 128 {
		return nil, fmt.Errorf("missing operation key")
	}
	if e = s.beforeWrite(ctx, p.Plan.Roles[0].Role); e != nil {
		return nil, e
	}
	result, e := s.Store.AdminSendNativePackage(ctx, req.Key, p.Plan)
	return json.RawMessage(result), e
}
