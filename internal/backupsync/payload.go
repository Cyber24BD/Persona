package backupsync

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

const payloadFormatVersion = 1

// payloadDoc is the decrypted JSON document stored for one synced row or
// setting. References are stored as global object UIDs, never local row IDs.
type payloadDoc struct {
	V       int                `json:"v"`
	Table   string             `json:"table"`
	UID     string             `json:"uid"`
	Clock   int64              `json:"clock"`
	Device  string             `json:"device,omitempty"`
	Deleted bool               `json:"deleted,omitempty"`
	Data    map[string]any     `json:"data,omitempty"`
	Refs    map[string]*string `json:"refs,omitempty"`
}

func (p payloadDoc) normalized() payloadDoc {
	p.V = payloadFormatVersion
	if len(p.Data) == 0 {
		p.Data = nil
	}
	if len(p.Refs) == 0 {
		p.Refs = nil
	}
	if p.Deleted {
		p.Data = nil
		p.Refs = nil
	}
	return p
}

// contentHash hashes the logical content of a payload, excluding clocks,
// device ids and provider versions.
func contentHash(p payloadDoc) string {
	p = p.normalized()
	canonical := struct {
		V       int                `json:"v"`
		Table   string             `json:"table"`
		UID     string             `json:"uid"`
		Deleted bool               `json:"deleted,omitempty"`
		Data    map[string]any     `json:"data,omitempty"`
		Refs    map[string]*string `json:"refs,omitempty"`
	}{
		V:       p.V,
		Table:   p.Table,
		UID:     p.UID,
		Deleted: p.Deleted,
		Data:    p.Data,
		Refs:    p.Refs,
	}
	raw, _ := json.Marshal(canonical)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func tombstoneHash(table, uid string) string {
	return contentHash(payloadDoc{V: payloadFormatVersion, Table: table, UID: uid, Deleted: true})
}

func encodePayload(p payloadDoc) ([]byte, error) {
	p = p.normalized()
	raw, err := json.Marshal(p)
	if err != nil {
		return nil, errors.New("could not encode sync object")
	}
	if len(raw) > maxObjectPayloadBytes {
		return nil, errors.New("sync object is larger than the allowed limit")
	}
	return raw, nil
}

func decodePayload(raw []byte) (payloadDoc, error) {
	if len(raw) > maxObjectPayloadBytes {
		return payloadDoc{}, errors.New("sync object is larger than the allowed limit")
	}
	var p payloadDoc
	if err := json.Unmarshal(raw, &p); err != nil {
		return payloadDoc{}, errors.New("sync object is not valid JSON")
	}
	if p.V != payloadFormatVersion {
		return payloadDoc{}, errors.New("unsupported sync object format")
	}
	if p.Clock < 0 {
		return payloadDoc{}, errors.New("sync object has an invalid clock")
	}
	if p.Device != "" && !validDeviceID(p.Device) {
		return payloadDoc{}, errors.New("sync object has an invalid device id")
	}
	if p.Deleted && (len(p.Data) > 0 || len(p.Refs) > 0) {
		return payloadDoc{}, errors.New("sync tombstone contains data")
	}
	if p.Data != nil {
		for k, v := range p.Data {
			if k == "" || len(k) > 128 {
				return payloadDoc{}, errors.New("sync object has an invalid column name")
			}
			switch tv := v.(type) {
			case nil, string, float64, bool:
				if s, ok := tv.(string); ok && len(s) > maxObjectPayloadBytes {
					return payloadDoc{}, errors.New("sync object value is too large")
				}
			default:
				return payloadDoc{}, errors.New("sync object has an unsupported value type")
			}
		}
	}
	if p.Refs != nil {
		for k, v := range p.Refs {
			if k == "" || len(k) > 128 {
				return payloadDoc{}, errors.New("sync object has an invalid ref column")
			}
			if v != nil {
				if !validUID(*v) {
					return payloadDoc{}, errors.New("sync object has an invalid reference")
				}
			}
		}
	}
	return p, nil
}

func validatePayloadKey(p payloadDoc, table, uid string) error {
	if p.Table != table || p.UID != uid {
		return errors.New("sync object does not match its key")
	}
	if !validUID(uid) {
		return errors.New("sync object has an invalid id")
	}
	if table == "settings" {
		if p.Deleted {
			return nil
		}
		key, _ := p.Data["key"].(string)
		value, ok := p.Data["value"]
		if !ok {
			return errors.New("setting sync object has no value")
		}
		if _, ok := value.(string); !ok {
			return errors.New("setting sync object value is invalid")
		}
		if !isSyncableSettingKey(key) {
			return errors.New("setting is not allowed to sync")
		}
		if deterministicSettingUID(key) != uid {
			return errors.New("setting sync object has a mismatched id")
		}
		return nil
	}
	if specFor(table) == nil {
		return errors.New("unsupported sync table")
	}
	return nil
}

// normalizeRefUID returns nil for an empty reference.
func normalizeRefUID(s string) *string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	return &s
}

// remotePayloadWins reports whether the remote version wins a last-writer-wins
// comparison against a local dirty object. The comparison is deterministic
// across devices.
func remotePayloadWins(localClock int64, localDevice, localHash string, remoteClock int64, remoteDevice, remoteHash string) bool {
	if remoteClock != localClock {
		return remoteClock > localClock
	}
	if remoteDevice != localDevice {
		return remoteDevice > localDevice
	}
	if remoteHash != localHash {
		return remoteHash > localHash
	}
	return false
}

func refUIDFor(module string) string {
	return strings.ToLower(strings.TrimSpace(module))
}

func describeTable(table string) string {
	if table == "" {
		return "object"
	}
	return fmt.Sprintf("%s object", table)
}
