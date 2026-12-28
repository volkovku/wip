package store

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
)

// TranslationKey identifies the exact prose and translation settings. An
// approval without a change of text does not change this key.
type TranslationKey struct {
	SessionID                 string
	Revision                  int64
	Source                    [32]byte
	From, To, Provider, Model string
	Format                    int
}

func (key TranslationKey) args() []any {
	return []any{key.SessionID, key.Revision, key.Source[:], key.From, key.To, key.Provider, key.Model, key.Format}
}

// Bind the payload to its key so a corrupt row cannot replay another plan.
func (key TranslationKey) checksum(parts string) []byte {
	data, _ := json.Marshal(key)
	h := sha256.New()
	h.Write(data)
	h.Write([]byte(parts))
	return h.Sum(nil)
}

// ReadTranslation returns plain text fragments in source order.
func ReadTranslation(ctx context.Context, db *sql.DB, key TranslationKey) ([]string, error) {
	var data string
	var digest []byte
	err := db.QueryRowContext(ctx, `SELECT parts,checksum FROM plan_translations
 WHERE session_id=? AND revision=? AND source_hash=? AND source_language=? AND target_language=?
 AND provider=? AND model=? AND format=?`, key.args()...).Scan(&data, &digest)
	if err != nil {
		return nil, err
	}
	var parts []string
	if !bytes.Equal(key.checksum(data), digest) || json.Unmarshal([]byte(data), &parts) != nil {
		return nil, sql.ErrNoRows
	}
	return parts, nil
}

// SaveTranslation saves a complete response in one operation.
func SaveTranslation(ctx context.Context, db *sql.DB, key TranslationKey, parts []string) error {
	data, err := json.Marshal(parts)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, `INSERT INTO plan_translations
 (session_id,revision,source_hash,source_language,target_language,provider,model,format,parts,checksum)
 VALUES (?,?,?,?,?,?,?,?,?,?)
 ON CONFLICT DO UPDATE SET parts=excluded.parts,checksum=excluded.checksum`,
		append(key.args(), string(data), key.checksum(string(data)))...)
	return err
}
