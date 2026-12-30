package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// Obscure queries /core/obscure to encrypt/obscure a plaintext password for storage.
func (c *RcloneClient) Obscure(ctx context.Context, clear string) (string, error) {
	if clear == "" {
		return "", nil
	}
	policy := CallPolicy{
		Idempotent: false,
		Timeout:    5 * time.Second,
		UseGrace:   false,
	}
	resp, body, err := c.postWithPolicy(ctx, "core/obscure", map[string]string{"clear": clear}, policy)
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", ExtractRCError("core/obscure", resp.StatusCode, body)
	}

	var res struct {
		Obscured string `json:"obscured"`
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return "", fmt.Errorf("failed to unmarshal obscure response: %w", err)
	}
	return res.Obscured, nil
}

// DumpConfig returns all remote configurations via /config/dump.
func (c *RcloneClient) DumpConfig(ctx context.Context) (map[string]map[string]any, error) {
	resp, body, err := c.post(ctx, "config/dump", nil, 10*time.Second)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, ExtractRCError("config/dump", resp.StatusCode, body)
	}
	var dump map[string]map[string]any
	if err := json.Unmarshal(body, &dump); err != nil {
		return nil, fmt.Errorf("failed to unmarshal config/dump response: %w", err)
	}
	return dump, nil
}
