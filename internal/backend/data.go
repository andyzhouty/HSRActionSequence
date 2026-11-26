package backend

import (
	"bytes"
	"io"
	"os"
	"sync"

	"hsractionsequence/internal/bot"
	"hsractionsequence/internal/gamedata"
	"hsractionsequence/internal/memory"
	"hsractionsequence/internal/sequence"
	bundled "hsractionsequence/src/data"
)

// DataPaths overrides the data bundled into the executable.
type DataPaths struct {
	Metadata, Affixes, Characters, Mechanics string
}

// Service shares version data across requests. Each request owns its battle state.
type Service struct {
	metadata      func() (*gamedata.DamageMetadata, error)
	catalog       func() (sequence.Catalog, error)
	affixes       func() (io.Reader, error)
	bot           func() (*bot.Simulator, error)
	memoryAffixes func() (*memory.Affixes, error)
}

func New(paths DataPaths) *Service {
	readAffixes := sync.OnceValues(func() ([]byte, error) {
		file, err := openData(paths.Affixes, "damageRelicAffixes.json")
		if err != nil {
			return nil, err
		}
		defer file.Close()
		return io.ReadAll(file)
	})
	service := &Service{
		metadata: sync.OnceValues(func() (*gamedata.DamageMetadata, error) { return readMetadata(paths.Metadata) }),
		catalog:  sync.OnceValues(func() (sequence.Catalog, error) { return readSequenceCatalog(paths.Characters, paths.Mechanics) }),
		affixes: func() (io.Reader, error) {
			raw, err := readAffixes()
			if err != nil {
				return nil, err
			}
			return bytes.NewReader(raw), nil
		},
	}
	service.bot = sync.OnceValues(func() (*bot.Simulator, error) {
		catalog, err := service.catalog()
		if err != nil {
			return nil, err
		}
		return bot.New(catalog)
	})
	service.memoryAffixes = sync.OnceValues(func() (*memory.Affixes, error) {
		r, err := service.affixes()
		if err != nil {
			return nil, err
		}
		return memory.ReadAffixes(r)
	})
	return service
}

func (s *Service) BotAxis(in io.Reader, out io.Writer) error {
	simulator, err := s.bot()
	if err != nil {
		return err
	}
	return simulator.Axis(in, out)
}

func openData(path, bundledName string) (io.ReadCloser, error) {
	if path != "" {
		return os.Open(path)
	}
	return bundled.Open(bundledName)
}
