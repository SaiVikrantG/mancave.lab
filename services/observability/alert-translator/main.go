// alert-translator — Alertmanager webhook -> ntfy translator.
//
// Alertmanager POSTs its standard JSON payload here; we format each contained
// alert into a readable ntfy notification (title + body + priority + tags) and
// POST to ntfy.sh. Stateless; standard library only; intentionally tiny.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

type Alert struct {
	Status      string            `json:"status"`
	Labels      map[string]string `json:"labels"`
	Annotations map[string]string `json:"annotations"`
}

type Payload struct {
	Alerts []Alert `json:"alerts"`
}

var (
	severityToPriority = map[string]string{
		"critical": "urgent",
		"warning":  "high",
		"info":     "default",
	}
	severityToEmoji = map[string]string{
		"critical": "🚨",
		"warning":  "⚠️",
		"info":     "ℹ️",
	}
)

var httpClient = &http.Client{Timeout: 10 * time.Second}

func forward(ntfyURL string, a Alert) error {
	sev := a.Labels["severity"]
	if sev == "" {
		sev = "info"
	}
	alertName := a.Labels["alertname"]
	if alertName == "" {
		alertName = "?"
	}

	var title, priority, tags string
	if a.Status == "resolved" {
		title = fmt.Sprintf("✅ [RESOLVED] %s", alertName)
		priority = "default"
		tags = "white_check_mark"
	} else {
		emoji, ok := severityToEmoji[sev]
		if !ok {
			emoji = "🔔"
		}
		title = fmt.Sprintf("%s [%s] %s", emoji, strings.ToUpper(sev), alertName)
		priority = severityToPriority[sev]
		if priority == "" {
			priority = "default"
		}
		if sev == "critical" {
			tags = "rotating_light"
		} else {
			tags = "warning"
		}
	}

	body := a.Annotations["description"]
	if body == "" {
		body = a.Annotations["summary"]
	}
	if body == "" {
		body = "No description"
	}
	if instance := a.Labels["instance"]; instance != "" {
		body = fmt.Sprintf("%s\n\ninstance: %s", body, instance)
	}

	req, err := http.NewRequest(http.MethodPost, ntfyURL, bytes.NewBufferString(body))
	if err != nil {
		return err
	}
	req.Header.Set("Title", title)
	req.Header.Set("Priority", priority)
	req.Header.Set("Tags", tags)

	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)

	log.Printf("ntfy %d for %s (sev=%s status=%s)", resp.StatusCode, alertName, sev, a.Status)
	if resp.StatusCode >= 400 {
		return fmt.Errorf("ntfy returned %d", resp.StatusCode)
	}
	return nil
}

func webhook(ntfyURL string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var p Payload
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
			log.Printf("decode: %v", err)
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		for _, a := range p.Alerts {
			if err := forward(ntfyURL, a); err != nil {
				log.Printf("forward: %v", err)
			}
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func main() {
	ntfyURL := os.Getenv("NTFY_URL")
	if ntfyURL == "" {
		log.Fatal("NTFY_URL env var required (e.g. https://ntfy.sh/your-topic)")
	}
	addr := os.Getenv("LISTEN_ADDR")
	if addr == "" {
		addr = ":5000"
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", webhook(ntfyURL))
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte("ok"))
	})

	log.Printf("alert-translator listening on %s, forwarding to %s", addr, ntfyURL)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}
