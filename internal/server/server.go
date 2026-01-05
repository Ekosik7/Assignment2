package server

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"assignment2/internal/model"
	"assignment2/internal/store"
)

type RequestCounter struct {
	mu    sync.Mutex
	count int64
}

func NewRequestCounter() *RequestCounter {
	return &RequestCounter{}
}

func (r *RequestCounter) Inc() {
	r.mu.Lock()
	r.count++
	r.mu.Unlock()
}

func (r *RequestCounter) Get() int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.count
}

func NewMux(st *store.Store[string, string], rc *RequestCounter, start time.Time) *http.ServeMux {
	mux := http.NewServeMux()

	mux.HandleFunc("/data", func(w http.ResponseWriter, req *http.Request) {
		rc.Inc()
		if req.Method == http.MethodPost {
			// read body for better error handling and support for different JSON shapes
			body, err := io.ReadAll(req.Body)
			if err != nil {
				http.Error(w, "unable to read body", http.StatusBadRequest)
				return
			}

			var kv model.KV
			// first attempt: direct unmarshal
			if err := json.Unmarshal(body, &kv); err != nil {
				// try to unquote escaped JSON (PowerShell may send escaped strings)
				if len(body) > 1 && body[0] == '"' && body[len(body)-1] == '"' {
					if s, err2 := strconv.Unquote(string(body)); err2 == nil {
						body = []byte(s)
					}
				}
				// try unmarshal again into kv
				if err2 := json.Unmarshal(body, &kv); err2 != nil {
					// final fallback: unmarshal into generic map and extract keys case-insensitively
					var m map[string]interface{}
					if err3 := json.Unmarshal(body, &m); err3 != nil {
						log.Printf("invalid json body: %s; err: %v", string(body), err3)
						_ = os.WriteFile("last_bad_body.txt", body, 0644)
						http.Error(w, "invalid json", http.StatusBadRequest)
						return
					}
					for k, v := range m {
						lk := strings.ToLower(k)
						if lk == "key" {
							if s, ok := v.(string); ok {
								kv.Key = s
							}
						}
						if lk == "value" {
							if s, ok := v.(string); ok {
								kv.Value = s
							}
						}
					}
				}
			}
			if strings.TrimSpace(kv.Key) == "" || strings.TrimSpace(kv.Value) == "" {
				http.Error(w, "missing key or value", http.StatusBadRequest)
				return
			}
			st.Set(kv.Key, kv.Value)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(kv)
			return
		}
		if req.Method == http.MethodGet {
			snap := st.Snapshot()
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(snap)
			return
		}
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	})

	mux.HandleFunc("/data/", func(w http.ResponseWriter, req *http.Request) {
		rc.Inc()
		key := strings.TrimPrefix(req.URL.Path, "/data/")
		if key == "" {
			http.Error(w, "missing key", http.StatusBadRequest)
			return
		}
		switch req.Method {
		case http.MethodGet:
			if v, ok := st.Get(key); ok {
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]string{"key": key, "value": v})
				return
			}
			http.Error(w, "not found", http.StatusNotFound)
			return
		case http.MethodDelete:
			if removed := st.Delete(key); removed {
				w.WriteHeader(http.StatusOK)
				fmt.Fprint(w, "deleted")
				return
			}
			http.Error(w, "not found", http.StatusNotFound)
			return
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
	})

	mux.HandleFunc("/stats", func(w http.ResponseWriter, req *http.Request) {
		rc.Inc()
		uptime := int(time.Since(start).Seconds())
		stats := map[string]interface{}{
			"requests":       rc.Get(),
			"keys":           st.SnapshotCount(),
			"uptime_seconds": uptime,
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(stats)
	})

	return mux
}
