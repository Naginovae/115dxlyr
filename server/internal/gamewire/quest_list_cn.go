package gamewire

import (
	"bytes"
	"compress/zlib"
	"fmt"
)

// CN's completed quest list can contain hundreds of IDs after an F1 skip.
// Keep the ordinary small-list representation when zlib saves no space.
// Callers keep the uncompressed payload for diagnostics and replays.
func PackQuestListCN(kind byte, id uint16, body []byte) ([]byte, bool, error) {
	if kind != 0 || id != 342 || len(body) < 32 {
		return body, false, nil
	}
	return packCN(body)
}

// CN compresses ordinary results, armory snapshots and account display settings.
func PackNotificationCN(kind byte, id uint16, body []byte) ([]byte, bool, error) {
	if kind == 0 && (id == 13 && len(body) >= 9 && body[0] == 12 || id == 1754 && len(body) == 522 || id == 1382 && len(body) >= 4) {
		var buf bytes.Buffer
		w := zlib.NewWriter(&buf)
		if _, err := w.Write(body); err != nil {
			return nil, false, err
		}
		if err := w.Close(); err != nil {
			return nil, false, err
		}
		return buf.Bytes(), true, nil
	}
	if kind == 0 && (id == 13 && len(body) >= 3 && body[0] == 36 || id == 35 && (len(body) == 373 || isConquestReward(body)) ||
		id == 2610 && len(body) == EquipmentArmorySize ||
		id == 2820 && len(body) == displaySnapshotSizeCN ||
		id == 2821 && len(body) == CharacterSettingsSnapshotSizeCN ||
		id == 2822 && len(body) == hotkeySnapshotSizeCN ||
		id == 2849 && len(body) == odysseyAccountSize) {
		return packCN(body)
	}
	return PackQuestListCN(kind, id, body)
}

func packCN(body []byte) ([]byte, bool, error) {
	var buf bytes.Buffer
	w := zlib.NewWriter(&buf)
	if _, err := w.Write(body); err != nil {
		return nil, false, fmt.Errorf("write CN notification: %w", err)
	}
	if err := w.Close(); err != nil {
		return nil, false, err
	}
	if buf.Len() >= len(body) {
		return body, false, nil
	}
	return buf.Bytes(), true, nil
}

// In the CN game header, byte 15 identifies a zlib body.
func QuestListFrameCN(encoded []byte) []byte {
	return PackedNotificationFrameCN(342, encoded)
}

func PackedNotificationFrameCN(id uint16, encoded []byte) []byte {
	frame := ServerFrame(0, id, encoded)
	frame[15] = 1
	return frame
}
