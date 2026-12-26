package cloudflare

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

var (
	errInvalidIP   = errors.New("cloudflare: invalid IP address")
	errInvalidPath = errors.New("cloudflare: path not in allowed set")
)

// allowedPaths is the complete hardcoded set of paths that may ever appear in a
// WAF rule expression. Using an allowlist rather than sanitising arbitrary input
// eliminates expression injection regardless of what callers pass.
var allowedPaths = map[string]struct{}{
	"/api/v1/auth/matrix-verify":  {},
	"/api/v1/auth/passcode-login": {},
}

const (
	apiBase          = "https://api.cloudflare.com/client/v4"
	closedExpression = "(ip.src eq 0.0.0.0)" // This expression means "no real IP" and effectively blocks all traffic.
	httpTimeout      = 10 * time.Second
)

// WAFClient manages a single dynamic Cloudflare WAF rule whose expression is
// rewritten on each state transition. All traffic is blocked by default;
// knocks open a narrow window for one IP + one path.
type WAFClient struct {
	apiToken   string
	zoneID     string
	ruleID     string
	httpClient *http.Client
	logger     *logging.Logger
}

func NewWAFClient(apiToken, zoneID, ruleID string, logger *logging.Logger) *WAFClient {
	return &WAFClient{
		apiToken:   apiToken,
		zoneID:     zoneID,
		ruleID:     ruleID,
		httpClient: &http.Client{Timeout: httpTimeout},
		logger:     logger,
	}
}

// OpenWindow rewrites the WAF rule to allow traffic from ip to any path.
// Used after Flow A knock succeeds (opens /passcode-login).
func (c *WAFClient) OpenWindow(ctx context.Context, ip string) error {
	if net.ParseIP(ip) == nil {
		return errInvalidIP
	}
	expr := fmt.Sprintf("(ip.src eq %s)", ip)
	c.logger.WithField("ip", ip).WithField("activity", "OpenWindow").Security(types.MsgSecurityCFRuleUpdated)
	return c.patchRule(ctx, expr)
}

// OpenWindowForPath rewrites the WAF rule to allow traffic from ip only to the given path.
// Used after Flow B np-knock (opens /matrix-verify only).
// path must be one of the values in allowedPaths — arbitrary strings are rejected.
func (c *WAFClient) OpenWindowForPath(ctx context.Context, ip, path string) error {
	if net.ParseIP(ip) == nil {
		return errInvalidIP
	}
	if _, ok := allowedPaths[path]; !ok {
		return errInvalidPath
	}
	expr := fmt.Sprintf(`(ip.src eq %s and http.request.uri.path eq "%s")`, ip, path)
	c.logger.WithField("ip", ip).WithField("path", path).WithField("activity", "OpenWindowForPath").Security(types.MsgSecurityCFRuleUpdated)
	return c.patchRule(ctx, expr)
}

// OpenSetupWindow rewrites the WAF rule to allow traffic only to the /api/v1/setup/* prefix.
// Used during first boot when no root passcode exists. The expression is fully hardcoded —
// no caller-supplied data reaches the WAF API.
func (c *WAFClient) OpenSetupWindow(ctx context.Context) error {
	const expr = `(http.request.uri.path matches "^/api/v1/setup/")`
	c.logger.WithField("activity", "OpenSetupWindow").Security(types.MsgSecurityCFSetupWindowOpened)
	return c.patchRule(ctx, expr)
}

// CloseWindow resets the WAF rule to the default closed expression that matches no real IP.
// Called on auth failure, session issuance, or WAF teardown.
func (c *WAFClient) CloseWindow(ctx context.Context) error {
	c.logger.WithField("activity", "CloseWindow").Security(types.MsgSecurityCFRuleReset)
	return c.patchRule(ctx, closedExpression)
}

func (c *WAFClient) patchRule(ctx context.Context, expression string) error {
	if c.apiToken == "" || c.zoneID == "" || c.ruleID == "" {
		return nil // CF credentials not set — WAF calls are no-ops (dev mode)
	}

	url := fmt.Sprintf("%s/zones/%s/firewall/rules/%s", apiBase, c.zoneID, c.ruleID)

	body, err := json.Marshal(map[string]any{
		"filter": map[string]string{"expression": expression},
	})
	if err != nil {
		return fmt.Errorf("cloudflare: marshal failed: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPatch, url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("cloudflare: request build failed: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.apiToken)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("cloudflare: API call failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		c.logger.WithField("status", resp.StatusCode).WithField("activity", "PatchRule").Error(types.MsgSecurityCFRuleUpdateFailed)
		return fmt.Errorf("cloudflare: unexpected status %d", resp.StatusCode)
	}

	return nil
}
