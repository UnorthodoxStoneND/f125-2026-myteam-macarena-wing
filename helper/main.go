package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const supplierID = "mildtdesign.more-engine-suppliers"
const addonID = "unorthodoxstonendmodding.myteam-macarena-wing"

type message struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
	Result json.RawMessage `json:"result"`
	Error  string          `json:"error"`
}

type addon struct {
	ID      string `json:"id"`
	Enabled bool   `json:"enabled"`
	Dir     string `json:"dir"`
}

type hello struct {
	DataDir  string `json:"data_dir"`
	CacheDir string `json:"cache_dir"`
}

type engine struct {
	StatID int      `json:"stat_id"`
	Cars   []string `json:"my_team_cars"`
}

type batch struct {
	Ops   []map[string]any `json:"ops"`
	Lines []string         `json:"lines"`
}

var teamName = regexp.MustCompile(`^mes([0-9]+)_(audi|ferrari|honda|mercedes|redbull_ford)$`)

func build(h hello, addons []addon) (batch, error) {
	result := batch{Ops: []map[string]any{}, Lines: []string{}}
	enabled := false
	for _, a := range addons {
		if a.ID == supplierID && a.Enabled {
			enabled = true
		}
	}
	if !enabled {
		return result, nil
	}
	// hello's data/cache folders belong to this addon under the same launcher
	// data root. Do not consult a global profile or installation.
	dataRoot := filepath.Dir(h.DataDir)
	var catalog struct {
		Schema  int      `json:"schema_version"`
		Engines []engine `json:"engines"`
	}
	raw, err := os.ReadFile(filepath.Join(dataRoot, supplierID, "suppliers.json"))
	if err != nil {
		return result, fmt.Errorf("read enabled suppliers: %w", err)
	}
	if err = json.Unmarshal(raw, &catalog); err != nil {
		return result, err
	}
	if catalog.Schema != 2 {
		return result, fmt.Errorf("unsupported More Engine Suppliers catalogue schema %d", catalog.Schema)
	}
	active := map[string]bool{}
	for _, e := range catalog.Engines {
		for _, car := range e.Cars {
			if strings.HasPrefix(car, "myteam_mes_") && strings.HasSuffix(car, "_2026") {
				active[fmt.Sprint(e.StatID)] = true
			}
		}
	}
	cars := filepath.Join(filepath.Dir(h.CacheDir), supplierID, "cars", "f1_2026_vehicle_package", "teams")
	entries, err := os.ReadDir(cars)
	if os.IsNotExist(err) {
		return result, nil
	} // Suppliers reusing stock car files need no extra patch.
	if err != nil {
		return result, err
	}
	patched := 0
	for _, entry := range entries {
		m := teamName.FindStringSubmatch(entry.Name())
		if !entry.IsDir() || m == nil || !active[m[1]] {
			continue
		}
		name := entry.Name()
		archive := filepath.Join(cars, name, "wep", name+".erp")
		resource, data, stats, err := readVTF(archive)
		if err != nil {
			return result, fmt.Errorf("%s: %w", name, err)
		}
		expected := "eaid://f1_2026_vehicle_package/teams/" + name + "/handling/" + name + ".vtf"
		if resource != expected {
			return result, fmt.Errorf("%s: unexpected handling resource %s", name, resource)
		}
		data, stats, err = patchVTF(data, stats)
		if err != nil {
			return result, fmt.Errorf("%s: %w", name, err)
		}
		// Content-addressed immutable fragments keep retained build replies valid.
		sum := sha256.Sum256(append(append([]byte{}, data...), stats...))
		folder := fmt.Sprintf("mes-wing/%x", sum)
		dst := filepath.Join(h.CacheDir, filepath.FromSlash(folder))
		if err = os.MkdirAll(dst, 0755); err != nil {
			return result, err
		}
		for i, fragment := range [][]byte{data, stats} {
			rel := fmt.Sprintf("%s/fragment-%d.bin", folder, i)
			if err = os.WriteFile(filepath.Join(h.CacheDir, filepath.FromSlash(rel)), fragment, 0644); err != nil {
				return result, err
			}
			result.Ops = append(result.Ops, map[string]any{
				"op":       "erp.replace-resource",
				"erp":      "2025_asset_groups/f1_2026_vehicle_package/teams/" + name + "/wep/" + name + ".erp",
				"resource": resource, "fragment": i,
				"source": map[string]string{"root": "cache", "path": rel},
			})
		}
		patched++
	}
	result.Lines = append(result.Lines, fmt.Sprintf("More Engine Suppliers: wing angle applied to %d generated 2026 car archive(s)", patched))
	return result, nil
}

func main() {
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 4096), 8<<20)
	out := json.NewEncoder(os.Stdout)
	var h hello
	var helloParams json.RawMessage
	callID := 1000000
	host := func(method string, params json.RawMessage) (json.RawMessage, error) {
		callID++
		if err := out.Encode(map[string]any{"id": callID, "method": method, "params": params}); err != nil {
			return nil, err
		}
		if !in.Scan() {
			return nil, fmt.Errorf("launcher host closed")
		}
		var reply message
		if err := json.Unmarshal(in.Bytes(), &reply); err != nil {
			return nil, err
		}
		if string(reply.ID) != fmt.Sprint(callID) {
			return nil, fmt.Errorf("unexpected host reply id")
		}
		if reply.Error != "" {
			return nil, fmt.Errorf("%s", reply.Error)
		}
		return reply.Result, nil
	}
	for in.Scan() {
		var req message
		if err := json.Unmarshal(in.Bytes(), &req); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return
		}
		if len(req.ID) == 0 {
			continue
		}
		var result any
		var err error
		switch req.Method {
		case "hello":
			err = json.Unmarshal(req.Params, &h)
			helloParams = append(json.RawMessage{}, req.Params...)
			result = map[string]int{"api": 1}
		case "build":
			// The host returns enabled state for this build's profile.
			var addons []addon
			var value json.RawMessage
			value, err = host("addons", nil)
			if err == nil {
				err = json.Unmarshal(value, &addons)
			}
			if err == nil {
				result, err = supplierBuild(h, helloParams, req.Params, addons, host)
			}
		default:
			result = nil
		}
		if err != nil {
			out.Encode(map[string]any{"id": req.ID, "error": err.Error()})
		} else {
			out.Encode(map[string]any{"id": req.ID, "result": result})
		}
	}
}
