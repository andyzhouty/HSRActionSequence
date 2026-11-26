package backend

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"testing"
)

func TestFixedAxisFromFreeSR(t *testing.T) {
	service := New(DataPaths{})
	input, err := os.ReadFile("../collab/testdata/legal22-search.json")
	if err != nil {
		t.Fatal(err)
	}
	freeSR, err := os.ReadFile("../freesr/testdata/collab.json")
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := service.Simulate(bytes.NewReader(input), bytes.NewReader(freeSR), &out); err != nil {
		t.Fatalf("FreeSR replay: %v", err)
	}
	var result response
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Version != "4.7.53" || result.Evaluated != 1 || len(result.Rows) != 123 || math.Abs(result.Total-15651492.590192) > 1e-5 {
		t.Fatalf("unexpected imported replay version=%s rows=%d total=%f", result.Version, len(result.Rows), result.Total)
	}
}

func TestMemoryTeamFromFreeSR(t *testing.T) {
	service := New(DataPaths{})
	input := []byte(`{"team":"memory","config":{"limit":100,"allowExpectedDamage":true,"members":[{"cid":"8008","memospriteOnField":true,"trailblazer":{"skillEvery":1}}]}}`)
	freeSR, err := os.ReadFile("../freesr/testdata/memory.json")
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := service.Simulate(bytes.NewReader(input), bytes.NewReader(freeSR), &out); err != nil {
		t.Fatalf("FreeSR memory replay: %v", err)
	}
	var result struct {
		Total float64 `json:"total"`
		Rows  []struct {
			Damage float64 `json:"damage"`
		} `json:"rows"`
		Events []struct {
			Detail string `json:"detail"`
		} `json:"events"`
	}
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Total <= 0 || len(result.Rows) == 0 || len(result.Events) == 0 {
		t.Fatalf("FreeSR memory replay omitted combat results: %+v", result)
	}
}
