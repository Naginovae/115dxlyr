package main

import (
	"encoding/xml"
	"fmt"
	"strings"

	"dnflocal/internal/pvf"
	"golang.org/x/text/encoding/unicode"
)

const (
	raidUIArtifact      = "text-v1:ui/raidwindow/raidmodeselectwindow.xui"
	raidStringsArtifact = "text-v1:string/ui.chn.str"
	judgementRewardKey  = "Michaela_Judgement_RewardTitle"
)

type raidButton struct {
	Template, Button, Key, Name string
}

// A translated reward title is independent of a selectable mode. Keep it
// separate from the static CNButton bindings in the shared picker.
type raidUIReport struct {
	Templates, HeroesCount      int
	Bindings                    []raidButton
	RewardTitleKey, RewardTitle string
	RewardTitleBound            bool
}

func raidCacheText(filename, artifact string) (string, error) {
	a, err := pvf.OpenInspectionCache(filename)
	if err != nil {
		return "", err
	}
	defer a.Close()
	var text string
	err = a.VisitCacheEntries(func(table, name string, data []byte) error {
		if table != "artifacts" || name != artifact {
			return nil
		}
		if len(data)%2 != 0 || text != "" {
			return fmt.Errorf("invalid or duplicate UTF-16LE artifact %s", artifact)
		}
		decoded, err := unicode.UTF16(unicode.LittleEndian, unicode.UseBOM).NewDecoder().Bytes(data)
		text = strings.TrimRight(string(decoded), "\x00")
		return err
	})
	if err != nil {
		return "", err
	}
	if text == "" {
		return "", fmt.Errorf("missing %s", artifact)
	}
	return text, nil
}

func inspectRaidUI(uiFile, stringsFile string) (raidUIReport, error) {
	var out raidUIReport
	if uiFile == "" || stringsFile == "" {
		return out, fmt.Errorf("both -cn-raid-ui-cache and -cn-raid-strings-cache are required")
	}
	window, err := raidCacheText(uiFile, raidUIArtifact)
	if err != nil {
		return out, fmt.Errorf("-cn-raid-ui-cache: %w", err)
	}
	labels, err := raidCacheText(stringsFile, raidStringsArtifact)
	if err != nil {
		return out, fmt.Errorf("-cn-raid-strings-cache: %w", err)
	}
	var root struct {
		Tabs []struct {
			ID      string `xml:"ID,attr"`
			Buttons []struct {
				ID   string `xml:"ID,attr"`
				Name string `xml:"ButtonName,attr"`
			} `xml:"CNButton"`
		} `xml:"CONTROL>CNBoardImage>CNUIControlImage>CNBoardImage"`
	}
	if err := xml.Unmarshal([]byte(window), &root); err != nil {
		return out, fmt.Errorf("%s: %w", raidUIArtifact, err)
	}
	names := map[string]string{}
	for line := range strings.SplitSeq(labels, "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(line), ">"); ok {
			names[k] = v
		}
	}
	out.RewardTitleKey = judgementRewardKey
	out.RewardTitle = names[judgementRewardKey]
	for _, t := range root.Tabs {
		id := strings.TrimPrefix(t.ID, "STR:")
		if !strings.HasPrefix(id, "tab_bt") {
			continue
		}
		out.Templates++
		for _, b := range t.Buttons {
			button := strings.TrimPrefix(b.ID, "STR:")
			if button == "heroes" {
				out.HeroesCount++
			}
			if b.Name == "" && button != "heroes" {
				continue
			}
			key, ok := strings.CutPrefix(b.Name, "STR:<20::")
			if !ok || !strings.HasSuffix(key, ">") {
				if button == "heroes" {
					return out, fmt.Errorf("missing heroes binding in %s", id)
				}
				continue
			}
			key = strings.TrimSuffix(key, ">")
			if key == judgementRewardKey {
				out.RewardTitleBound = true
			}
			if button != "basic" && button != "hard" && button != "heroes" {
				continue
			}
			if names[key] == "" {
				return out, fmt.Errorf("%s/%s refers to missing UI key %s", id, button, key)
			}
			out.Bindings = append(out.Bindings, raidButton{id, button, key, names[key]})
		}
	}
	if out.Templates == 0 || len(out.Bindings) == 0 {
		return out, fmt.Errorf("no raid mode button bindings in %s", raidUIArtifact)
	}
	return out, nil
}
