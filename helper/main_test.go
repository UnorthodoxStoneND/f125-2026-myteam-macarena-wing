package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func bxmlRecord(kind byte, name string, attrs ...string) []byte {
	body := []byte{}
	if kind == 0 {
		body = append(body, append([]byte(name), 0)...)
	}
	for _, s := range attrs {
		body = append(body, append([]byte(s), 0)...)
	}
	out := binary.LittleEndian.AppendUint16(nil, uint16(4+len(body)))
	out = append(out, kind, 0)
	out = binary.LittleEndian.AppendUint16(out, uint16(len(attrs)/2))
	return append(out, body...)
}

func fixtureVTF() ([]byte, []byte) {
	data := []byte("\x01BXML")
	for _, rec := range [][]byte{
		bxmlRecord(0, "Car"), bxmlRecord(0, "F1Aero"),
		bxmlRecord(0, "DRSRotationAngleRadians", "value", "0.35"), bxmlRecord(5, ""),
		bxmlRecord(0, "DRSOpenCloseSpeed", "value", "13"), bxmlRecord(5, ""),
		bxmlRecord(5, ""), bxmlRecord(5, ""),
	} {
		data = append(data, rec...)
	}
	stats := make([]byte, 120)
	copy(stats, "TSMD")
	binary.LittleEndian.PutUint32(stats[4:], 1)
	return data, stats
}

func writeERP(t *testing.T, path, name string, data, stats []byte) {
	t.Helper()
	entry := binary.LittleEndian.AppendUint16(nil, uint16(len(name)+1))
	entry = append(entry, append([]byte(name), 0)...)
	entry = append(entry, make([]byte, 22)...)
	entry = append(entry, 2)
	offset := uint64(0)
	for _, part := range [][]byte{data, stats} {
		entry = append(entry, make([]byte, 4)...)
		entry = binary.LittleEndian.AppendUint64(entry, offset)
		entry = binary.LittleEndian.AppendUint64(entry, uint64(len(part)))
		entry = binary.LittleEndian.AppendUint32(entry, 0)
		entry = append(entry, 0x91)
		entry = binary.LittleEndian.AppendUint64(entry, uint64(len(part)))
		offset += uint64(len(part))
	}
	entry = append(entry, make([]byte, 16)...)
	index := binary.LittleEndian.AppendUint32(nil, 1)
	index = binary.LittleEndian.AppendUint32(index, 2)
	index = binary.LittleEndian.AppendUint32(index, uint32(len(entry)))
	index = append(index, entry...)
	header := make([]byte, 48)
	copy(header, "ERPK")
	binary.LittleEndian.PutUint32(header[4:], 4)
	binary.LittleEndian.PutUint64(header[32:], uint64(48+len(index)))
	all := append(append(append(header, index...), data...), stats...)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, all, 0644); err != nil {
		t.Fatal(err)
	}
}

func TestOptionalSupplierBuild(t *testing.T) {
	base := t.TempDir()
	h := hello{DataDir: filepath.Join(base, "addon-data", addonID), CacheDir: filepath.Join(base, "cache", "addons", addonID)}
	data, stats := fixtureVTF()
	supplier := filepath.Join(base, "addon-data", supplierID)
	os.MkdirAll(supplier, 0755)
	catalog := map[string]any{"schema_version": 2, "engines": []engine{{StatID: 242, Cars: []string{"myteam_mes_custom_2026"}}}}
	raw, _ := json.Marshal(catalog)
	os.WriteFile(filepath.Join(supplier, "suppliers.json"), raw, 0644)
	name := "mes242_mercedes"
	resource := "eaid://f1_2026_vehicle_package/teams/" + name + "/handling/" + name + ".vtf"
	src := filepath.Join(base, "cache", "addons", supplierID, "cars", "f1_2026_vehicle_package", "teams", name, "wep", name+".erp")
	writeERP(t, src, resource, data, stats)
	before, _ := os.ReadFile(src)
	disabled, err := build(h, []addon{{ID: supplierID}})
	if err != nil || len(disabled.Ops) != 0 {
		t.Fatalf("disabled supplier: %v", err)
	}
	enabled := []addon{{ID: supplierID, Enabled: true}}
	result, err := build(h, enabled)
	if err != nil || len(result.Ops) != 2 {
		t.Fatalf("supplier build: %+v %v", result, err)
	}
	fragmentPath := result.Ops[0]["source"].(map[string]string)["path"]
	out, err := os.ReadFile(filepath.Join(h.CacheDir, filepath.FromSlash(fragmentPath)))
	if err != nil || !bytes.Contains(out, []byte(angle)) || !bytes.Contains(out, []byte("13")) {
		t.Fatal("missing angle or changed performance", err)
	}
	after, _ := os.ReadFile(src)
	if !bytes.Equal(before, after) {
		t.Fatal("source archive modified")
	}
	repeated, err := build(h, enabled)
	if err != nil || repeated.Ops[0]["source"].(map[string]string)["path"] != fragmentPath {
		t.Fatal("non-deterministic rebuild")
	}
	// A disabled supplier's stale cached car is ignored.
	raw = []byte(`{"schema_version":2,"engines":[]}`)
	os.WriteFile(filepath.Join(supplier, "suppliers.json"), raw, 0644)
	empty, err := build(h, enabled)
	if err != nil || len(empty.Ops) != 0 {
		t.Fatal("stale disabled engine patched", err)
	}
}

func TestMalformedVTF(t *testing.T) {
	data, stats := fixtureVTF()
	for _, bad := range [][]byte{nil, data[:10], bytes.ReplaceAll(data, []byte("DRSRotationAngleRadians"), []byte("OtherRotationAngleField"))} {
		if _, _, err := patchVTF(bad, stats); err == nil {
			t.Fatal("invalid VTF accepted")
		}
	}
	if _, _, err := patchVTF(data, nil); err == nil {
		t.Fatal("invalid stats accepted")
	}
}

func TestSupplierSnapshotIsOptional(t *testing.T) {
	called := false
	host := func(string, json.RawMessage) (json.RawMessage, error) { called = true; return nil, nil }
	result, err := supplierBuild(hello{}, nil, nil, []addon{{ID: supplierID, Enabled: false}}, host)
	if err != nil || len(result.Ops) != 0 || called {
		t.Fatal("disabled supplier invoked helper", err)
	}
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "swofty.json"), []byte(`{"version":"2.0.0","launcher":{"program":{"windows":"bin/more-engine-suppliers.exe"}}}`), 0644)
	if _, err = supplierBuild(hello{}, nil, nil, []addon{{ID: supplierID, Enabled: true, Dir: root}}, host); err == nil {
		t.Fatal("unsupported provider version accepted without review")
	}
}
