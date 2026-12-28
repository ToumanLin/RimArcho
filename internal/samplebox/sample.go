// Package samplebox seals opted-in evidence. It is not an archive: filenames are
// metadata only and never become paths on the receiving computer.
package samplebox

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"

	"filippo.io/age"
	"github.com/ToumanLin/RimArcho/internal/feedback"
)

const MaxBytes = 20 << 20
const MaxWire = 21 << 20
const maxHeader = 16384

var errInvalid = errors.New("invalid sample or digest")

type manifest struct {
	Format int
	Report int
	Files  []feedback.SuspectFile
}

func valid(files []feedback.SuspectFile, data []byte) bool {
	if len(files) == 0 || len(files) > 12 || len(data) > MaxBytes {
		return false
	}
	for _, f := range files {
		if f.Size < 0 || f.Size > int64(len(data)) {
			return false
		}
		sum := sha256.Sum256(data[:f.Size])
		if hex.EncodeToString(sum[:]) != f.SHA256 {
			return false
		}
		data = data[f.Size:]
	}
	return len(data) == 0
}

// Seal binds the exact previewed bytes and report number inside the encrypted message.
func Seal(recipient string, number int, files []feedback.SuspectFile, data []byte) ([]byte, error) {
	key, err := age.ParseX25519Recipient(recipient)
	if err != nil || number <= 0 || !valid(files, data) {
		return nil, errInvalid
	}
	header, err := json.Marshal(manifest{1, number, files})
	if err != nil || len(header) > maxHeader {
		return nil, errInvalid
	}
	var b bytes.Buffer
	w, err := age.Encrypt(&b, key)
	if err != nil {
		return nil, err
	}
	if err = binary.Write(w, binary.BigEndian, uint32(len(header))); err == nil {
		_, err = w.Write(header)
	}
	if err == nil {
		_, err = w.Write(data)
	}
	if err == nil {
		err = w.Close()
	}
	if err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// Open verifies the entire authenticated stream before exposing any bytes.
func Open(key *age.X25519Identity, number int, ciphertext []byte) ([]feedback.SuspectFile, []byte, error) {
	if len(ciphertext) > MaxWire || number <= 0 {
		return nil, nil, errInvalid
	}
	r, err := age.Decrypt(bytes.NewReader(ciphertext), key)
	if err != nil {
		return nil, nil, errInvalid
	}
	var n uint32
	if binary.Read(r, binary.BigEndian, &n) != nil || n > maxHeader {
		return nil, nil, errInvalid
	}
	header := make([]byte, n)
	var m manifest
	if _, err = io.ReadFull(r, header); err != nil || json.Unmarshal(header, &m) != nil || m.Format != 1 || m.Report != number {
		return nil, nil, errInvalid
	}
	data, err := io.ReadAll(io.LimitReader(r, MaxBytes+1))
	if err != nil || !valid(m.Files, data) {
		return nil, nil, errInvalid
	}
	return m.Files, data, nil
}
