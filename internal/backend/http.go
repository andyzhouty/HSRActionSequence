package backend

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"runtime"
	"strconv"

	"hsractionsequence/internal/elation"
	"hsractionsequence/internal/memory"
	"hsractionsequence/internal/phainon"
)

const maxRequestBytes = 16 << 20

// Handler exposes the same operations as the CLI over JSON HTTP.
func (s *Service) Handler() http.Handler {
	mux := http.NewServeMux()
	workers := make(chan struct{}, runtime.GOMAXPROCS(0))
	mux.HandleFunc("GET /v1/info", func(w http.ResponseWriter, _ *http.Request) {
		data, err := s.metadata()
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, struct {
			Version string   `json:"version"`
			Teams   []string `json:"teams"`
		}{data.Version, []string{team, phainon.TeamName, phainon.CerydraTeamName, elation.TeamName, elation.YaoTeamName, memory.TeamName}})
	})
	bind := func(path string, op func(*http.Request, io.Writer) error) {
		mux.HandleFunc("POST "+path, func(w http.ResponseWriter, r *http.Request) {
			media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if err != nil || media != "application/json" {
				writeError(w, http.StatusUnsupportedMediaType, fmt.Errorf("expected application/json"))
				return
			}
			select {
			case workers <- struct{}{}:
				defer func() { <-workers }()
			default:
				writeError(w, http.StatusServiceUnavailable, fmt.Errorf("all simulation slots are busy"))
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, maxRequestBytes)
			var result bytes.Buffer
			if err := op(r, &result); err != nil {
				var limitErr *http.MaxBytesError
				if errors.As(err, &limitErr) {
					writeError(w, http.StatusRequestEntityTooLarge, err)
					return
				}
				writeError(w, http.StatusBadRequest, err)
				return
			}
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			_, _ = result.WriteTo(w)
		})
	}
	bind("/v1/axis", func(r *http.Request, out io.Writer) error {
		limit, err := queryLimit(r)
		if err != nil {
			return err
		}
		return s.Axis(r.Body, out, limit)
	})
	bind("/v1/axis-damage", func(r *http.Request, out io.Writer) error {
		limit, err := queryLimit(r)
		if err != nil {
			return err
		}
		expected := r.URL.Query().Get("expected")
		if expected != "" && expected != "true" && expected != "false" {
			return fmt.Errorf("expected must be true or false")
		}
		return s.AxisDamage(r.Body, out, limit, expected == "true")
	})
	bind("/v1/bot-axis", func(r *http.Request, out io.Writer) error {
		return s.BotAxis(r.Body, out)
	})
	bind("/v1/simulate", func(r *http.Request, out io.Writer) error {
		return s.SimulateContext(r.Context(), r.Body, nil, out)
	})
	bind("/v1/simulate-freesr", func(r *http.Request, out io.Writer) error {
		var body struct {
			Request json.RawMessage `json:"request"`
			FreeSR  json.RawMessage `json:"freeSr"`
		}
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			return err
		}
		if err := decodeStrict(raw, &body); err != nil {
			return err
		}
		if err := requireObject("request", body.Request); err != nil {
			return err
		}
		if err := requireObject("freeSr", body.FreeSR); err != nil {
			return err
		}
		return s.SimulateContext(r.Context(), bytes.NewReader(body.Request), bytes.NewReader(body.FreeSR), out)
	})
	return mux
}

func queryLimit(r *http.Request) (float64, error) {
	value := r.URL.Query().Get("limit")
	if value == "" {
		return 0, nil
	}
	limit, err := strconv.ParseFloat(value, 64)
	if err != nil || !(limit > 0 && limit <= 10000) {
		return 0, fmt.Errorf("limit must be in (0, 10000]")
	}
	return limit, nil
}

func requireObject(name string, raw json.RawMessage) error {
	if len(raw) == 0 || raw[0] != '{' {
		return fmt.Errorf("%s must be a JSON object", name)
	}
	return nil
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
