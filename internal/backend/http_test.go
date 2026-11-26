package backend

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestHTTPMatchesNativeOperations(t *testing.T) {
	service := New(DataPaths{})
	handler := service.Handler()
	read := func(path string) []byte {
		t.Helper()
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	call := func(path string, body []byte) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		return res
	}
	check := func(path string, body, expected []byte) {
		t.Helper()
		res := call(path, body)
		if res.Code != http.StatusOK || !bytes.Equal(res.Body.Bytes(), expected) {
			if res.Code != http.StatusOK {
				t.Log(res.Body.String())
			}
			t.Fatalf("%s: HTTP status %d or output differs from native operation", path, res.Code)
		}
	}
	var output bytes.Buffer
	axis := read("../sequence/testdata/memory.json")
	if err := service.Axis(bytes.NewReader(axis), &output, 150); err != nil {
		t.Fatal(err)
	}
	check("/v1/axis?limit=150", axis, output.Bytes())
	output.Reset()
	bot := read("../../deploy/bot-lite/example.json")
	if err := service.BotAxis(bytes.NewReader(bot), &output); err != nil {
		t.Fatal(err)
	}
	check("/v1/bot-axis", bot, output.Bytes())
	output.Reset()
	memory := read("../memory/testdata/trailblazer.json")
	if err := service.Simulate(bytes.NewReader(memory), nil, &output); err != nil {
		t.Fatal(err)
	}
	check("/v1/simulate", memory, output.Bytes())
	output.Reset()
	search := read("../phainon/testdata/search.json")
	if err := service.Simulate(bytes.NewReader(search), nil, &output); err != nil {
		t.Fatal(err)
	}
	check("/v1/simulate", search, output.Bytes())
	output.Reset()
	search = read("../collab/testdata/legal22-search.json")
	equipment := read("../freesr/testdata/collab.json")
	if err := service.Simulate(bytes.NewReader(search), bytes.NewReader(equipment), &output); err != nil {
		t.Fatal(err)
	}
	envelope, err := json.Marshal(map[string]json.RawMessage{"request": search, "freeSr": equipment})
	if err != nil {
		t.Fatal(err)
	}
	check("/v1/simulate-freesr", envelope, output.Bytes())
	output.Reset()
	memoryRequest := []byte(`{"team":"memory","config":{"limit":100,"allowExpectedDamage":true,"members":[{"cid":"8008","memospriteOnField":true,"trailblazer":{"skillEvery":1}}]}}`)
	memoryEquipment := read("../freesr/testdata/memory.json")
	if err := service.Simulate(bytes.NewReader(memoryRequest), bytes.NewReader(memoryEquipment), &output); err != nil {
		t.Fatal(err)
	}
	envelope, err = json.Marshal(map[string]json.RawMessage{"request": memoryRequest, "freeSr": memoryEquipment})
	if err != nil {
		t.Fatal(err)
	}
	check("/v1/simulate-freesr", envelope, output.Bytes())
	if res := call("/v1/simulate-freesr", append(envelope, []byte(` {}`)...)); res.Code != http.StatusBadRequest {
		t.Fatalf("additional JSON accepted: %d", res.Code)
	}
}
