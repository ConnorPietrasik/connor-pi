// SPDX-License-Identifier: MIT

package app

import (
	"github.com/Pi-in-Go/PiG/chord/next/store"
	"testing"
)

func describeParts(t *testing.T, parts store.PartIterator) piDescription {
	t.Helper()
	described := piDescription{Tables: map[string]piTable{}}
	defer func() { _ = parts.Close() }()
	for {
		part, ok, err := parts.Next(background)
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			return described
		}
		switch part := part.(type) {
		case *store.TableDefinitionWrite:
			described.Tables[part.Table] = piTable{Version: part.Version, Fingerprint: part.Fingerprint, Key: part.Key, Indexes: map[string][]string{}}
		case *store.IndexWrite:
			described.Tables[part.Table].Indexes[part.Name] = part.Columns
		case *store.PutWrite:
			table := described.Tables[part.Table]
			table.Puts++
			described.Tables[part.Table] = table
		case *store.DocumentCreate:
			described.Documents.Creates++
		case *store.DocumentRevisionWrite:
			described.Documents.Revisions++
		case *store.EndPart:
			described.Writes = part.Writes
		}
	}
}

type piDescription struct {
	Tables    map[string]piTable `json:"tables"`
	Documents struct {
		Creates   int64 `json:"creates"`
		Revisions int64 `json:"revisions"`
	} `json:"documents"`
	Writes int64 `json:"writes"`
	Files  struct {
		Report      []string          `json:"report"`
		Texts       map[string]string `json:"texts"`
		UploadsDocs int               `json:"uploadsDocs"`
		Summary     struct {
			Files    float64 `json:"files"`
			Versions float64 `json:"versions"`
		} `json:"summary"`
	} `json:"files"`
	StagingEntries []string `json:"stagingEntries"`
	Error          string   `json:"error"`
}

type piTable struct {
	Puts        int64               `json:"puts"`
	Version     int                 `json:"version"`
	Fingerprint string              `json:"fingerprint"`
	Key         []string            `json:"key"`
	Indexes     map[string][]string `json:"indexes"`
}
