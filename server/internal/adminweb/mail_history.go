package adminweb

import (
	"context"
	"dnflocal/internal/characters"
)

type mailView struct {
	ID            uint64 `json:"id"`
	Sender        string `json:"sender"`
	Body          string `json:"body"`
	Created       uint32 `json:"created"`
	Claimed       bool   `json:"claimed"`
	Template      uint32 `json:"template"`
	Name          string `json:"name"`
	Quantity      uint32 `json:"quantity"`
	Reinforcement byte   `json:"reinforcement"`
	AmplifyType   byte   `json:"amplify_type"`
	Gold          uint32 `json:"gold"`
}

func (s *Server) mailHistory(ctx context.Context, role int64) ([]mailView, error) {
	rows, err := s.Store.AdminMailHistory(ctx, role)
	if err != nil {
		return nil, err
	}
	result := make([]mailView, 0, len(rows))
	labels := make([]inspectedItem, 0, len(rows))
	for _, m := range rows {
		items := m.Assets.Items
		if len(items) == 0 {
			items = []characters.MailAttachment{{}}
		}
		for _, it := range items {
			result = append(result, mailView{
				ID: m.ID, Sender: m.Sender, Body: m.Body, Created: m.Created, Claimed: m.Claimed,
				Template: it.Template, Quantity: it.Count, Reinforcement: max(it.Reinforcement, it.AmplifyLevel), AmplifyType: it.AmplifyType, Gold: m.Assets.Gold,
			})
			labels = append(labels, inspectedItem{Template: it.Template})
		}
	}
	if len(labels) > 0 {
		if err := s.inspectItemLabels(ctx, labels); err != nil {
			return nil, err
		}
		for i, v := range labels {
			result[i].Name = v.Name
		}
	}
	return result, nil
}
