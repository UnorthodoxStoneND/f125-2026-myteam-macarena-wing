package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// Build a private snapshot through the installed supplier helper. Swofty's
// helpers run concurrently, so another helper's mutable cache is not an input.
// The supplier's normal build still owns its actual car and database operations.
func supplierBuild(h hello, helloParams, buildParams json.RawMessage, addons []addon,
	host func(string, json.RawMessage) (json.RawMessage, error)) (batch, error) {
	empty := batch{Ops: []map[string]any{}, Lines: []string{}}
	var supplier *addon
	for i := range addons {
		if addons[i].ID == supplierID && addons[i].Enabled {
			supplier = &addons[i]
		}
	}
	if supplier == nil {
		return empty, nil
	}
	var manifest struct {
		Version  string `json:"version"`
		Launcher struct {
			Program struct {
				Windows string `json:"windows"`
			} `json:"program"`
		} `json:"launcher"`
	}
	raw, err := os.ReadFile(filepath.Join(supplier.Dir, "swofty.json"))
	if err != nil {
		return empty, err
	}
	if err = json.Unmarshal(raw, &manifest); err != nil {
		return empty, err
	}
	if manifest.Version != "1.0.0" || manifest.Launcher.Program.Windows != "bin/more-engine-suppliers.exe" {
		return empty, fmt.Errorf("More Engine Suppliers %s needs a compatibility review; supported version is 1.0.0", manifest.Version)
	}
	if err = os.MkdirAll(h.CacheDir, 0755); err != nil {
		return empty, err
	}
	scratch, err := os.MkdirTemp(h.CacheDir, "supplier-snapshot-")
	if err != nil {
		return empty, err
	}
	defer os.RemoveAll(scratch)
	data := filepath.Join(scratch, "addon-data", supplierID)
	source := filepath.Join(filepath.Dir(h.DataDir), supplierID)
	if err = copyTree(source, data); err != nil {
		return empty, err
	}
	cache := filepath.Join(scratch, "cache", "addons", supplierID)
	if err = os.MkdirAll(cache, 0755); err != nil {
		return empty, err
	}
	var params map[string]any
	if err = json.Unmarshal(helloParams, &params); err != nil {
		return empty, err
	}
	params["addon"] = supplierID
	params["data_dir"] = data
	params["cache_dir"] = cache
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(supplier.Dir, "bin", "more-engine-suppliers.exe"))
	cmd.Dir = supplier.Dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return empty, err
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return empty, err
	}
	if err = cmd.Start(); err != nil {
		return empty, err
	}
	defer func() { stdin.Close(); cmd.Process.Kill(); cmd.Wait() }()
	scan := bufio.NewScanner(stdout)
	scan.Buffer(make([]byte, 4096), 16<<20)
	send := json.NewEncoder(stdin)
	request := func(id int, method string, p any) (json.RawMessage, error) {
		if err := send.Encode(map[string]any{"id": id, "method": method, "params": p}); err != nil {
			return nil, err
		}
		for scan.Scan() {
			var reply message
			if err := json.Unmarshal(scan.Bytes(), &reply); err != nil {
				return nil, err
			}
			if reply.Method != "" {
				if len(reply.ID) == 0 {
					continue
				}
				// Only read-only host calls are forwarded. A snapshot must
				// never install addons, save profile state or reorder anything.
				switch reply.Method {
				case "game_original", "game_original_lang", "game_dir", "game_build_key", "game_exe_version",
					"game_is_stock", "addons", "registry_dir", "profile_tracks", "profile_heads":
					value, err := host(reply.Method, reply.Params)
					if err != nil {
						if err = send.Encode(map[string]any{"id": reply.ID, "error": err.Error()}); err != nil {
							return nil, err
						}
						continue
					}
					if err = send.Encode(map[string]any{"id": reply.ID, "result": value}); err != nil {
						return nil, err
					}
				default:
					return nil, fmt.Errorf("supplier snapshot requested unsupported host call %s", reply.Method)
				}
				continue
			}
			if string(reply.ID) != fmt.Sprint(id) {
				return nil, fmt.Errorf("unexpected supplier reply id")
			}
			if reply.Error != "" {
				return nil, fmt.Errorf("supplier snapshot: %s", reply.Error)
			}
			return reply.Result, nil
		}
		return nil, fmt.Errorf("supplier snapshot ended: %v %s", scan.Err(), stderr.String())
	}
	if _, err = request(1, "hello", params); err != nil {
		return empty, err
	}
	if _, err = request(2, "build", buildParams); err != nil {
		return empty, err
	}
	private := hello{
		DataDir:  filepath.Join(scratch, "addon-data", addonID),
		CacheDir: filepath.Join(scratch, "cache", "addons", addonID),
	}
	result, err := build(private, addons)
	if err != nil {
		return empty, err
	}
	for _, op := range result.Ops {
		rel := op["source"].(map[string]string)["path"]
		dst := filepath.Join(h.CacheDir, filepath.FromSlash(rel))
		if err = os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
			return empty, err
		}
		fragment, err := os.ReadFile(filepath.Join(private.CacheDir, filepath.FromSlash(rel)))
		if err != nil {
			return empty, err
		}
		if err = os.WriteFile(dst, fragment, 0644); err != nil {
			return empty, err
		}
	}
	return result, nil
}

func copyTree(source, target string) error {
	if err := os.MkdirAll(target, 0755); err != nil {
		return err
	}
	return filepath.WalkDir(source, func(path string, d os.DirEntry, err error) error {
		if os.IsNotExist(err) && path == source {
			return nil
		}
		if err != nil {
			return err
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("supplier settings contain a symbolic link")
		}
		rel, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		dst := filepath.Join(target, rel)
		if d.IsDir() {
			return os.MkdirAll(dst, 0755)
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.Create(dst)
		if err != nil {
			return err
		}
		_, err = io.Copy(out, in)
		closeErr := out.Close()
		if err != nil {
			return err
		}
		return closeErr
	})
}
