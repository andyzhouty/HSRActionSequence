package backend

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"

	"hsractionsequence/internal/sequence"
)

func (s *Service) Axis(in io.Reader, out io.Writer, limit float64) error {
	raw, err := io.ReadAll(in)
	if err != nil {
		return err
	}
	var save sequence.Save
	if err := json.Unmarshal(bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf}), &save); err != nil {
		return fmt.Errorf("decode manual axis: %w", err)
	}
	catalog, err := s.catalog()
	if err != nil {
		return err
	}
	result, err := sequence.Simulate(save, catalog, limit)
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(result)
}

func readSequenceCatalog(characterPath, mechanicPath string) (sequence.Catalog, error) {
	characters, err := openData(characterPath, "characters.json")
	if err != nil {
		return nil, err
	}
	defer characters.Close()
	mechanics, err := openData(mechanicPath, "characterMechanics.json")
	if err != nil {
		return nil, err
	}
	defer mechanics.Close()
	catalog, err := sequence.ReadCatalog(characters, mechanics)
	if err != nil {
		return nil, fmt.Errorf("read character mechanics: %w", err)
	}
	return catalog, nil
}
