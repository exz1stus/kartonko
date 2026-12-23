package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	stderrors "errors"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"server/internal/errors"
)

// botAPI calls the Telegram Bot API. Its addresses contain the token, so they
// must not end up in errors.
type botAPI struct {
	baseURL string
	token   string
	client  *http.Client
}

func newBotAPI(baseURL, token string) *botAPI {
	return &botAPI{baseURL: baseURL, token: token, client: &http.Client{
		Timeout:       2 * timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// refusedError is an answer that will not change by trying again.
type refusedError struct{ description string }

func (e *refusedError) Error() string { return "Telegram: " + e.description }

func (b *botAPI) do(ctx context.Context, method, path string, body io.Reader, limit int64) (int, []byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, b.baseURL+path, body)
	if err != nil {
		return 0, nil, fmt.Errorf("%w: invalid Telegram request", errors.ErrUnavailable)
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := b.client.Do(req)
	if err != nil {
		var withAddress *url.Error
		if stderrors.As(err, &withAddress) {
			err = withAddress.Err
		}
		return 0, nil, fmt.Errorf("%w: %v", errors.ErrUnavailable, err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return 0, nil, fmt.Errorf("%w: %v", errors.ErrUnavailable, err)
	}
	if int64(len(data)) > limit {
		return 0, nil, fmt.Errorf("%w: response is too large", errors.ErrUnavailable)
	}
	return res.StatusCode, data, nil
}

func (b *botAPI) call(ctx context.Context, method string, params, result any) error {
	body, err := json.Marshal(params)
	if err != nil {
		return err
	}
	status, data, err := b.do(ctx, http.MethodPost, "/bot"+b.token+"/"+method, bytes.NewReader(body), maxPageSize)
	if err != nil {
		return err
	}
	var response struct {
		OK          bool            `json:"ok"`
		Result      json.RawMessage `json:"result"`
		Description string          `json:"description"`
	}
	if err := json.Unmarshal(data, &response); err != nil || status == http.StatusTooManyRequests || status >= 500 {
		return fmt.Errorf("%w: Telegram answered %s with status %d", errors.ErrUnavailable, method, status)
	}
	if !response.OK {
		return &refusedError{response.Description}
	}
	return json.Unmarshal(response.Result, result)
}

// file downloads a file by its ID.
func (b *botAPI) file(ctx context.Context, fileID string) ([]byte, error) {
	var file struct {
		Path string `json:"file_path"`
	}
	err := b.call(ctx, "getFile", map[string]string{"file_id": fileID}, &file)
	var refused *refusedError
	if stderrors.As(err, &refused) {
		return nil, fmt.Errorf("%w: %v", errors.ErrNotFound, err)
	}
	if err != nil {
		return nil, err
	}
	status, data, err := b.do(ctx, http.MethodGet, "/file/bot"+b.token+"/"+file.Path, nil, maxImageSize)
	if err != nil {
		return nil, err
	}
	switch status {
	case http.StatusOK:
		return data, nil
	case http.StatusNotFound:
		return nil, errors.ErrNotFound
	default:
		return nil, fmt.Errorf("%w: image status %d", errors.ErrUnavailable, status)
	}
}

type botInfo struct {
	Username string `json:"username"`
	// ReadsAll is false if the bot has to be an admin to see messages.
	ReadsAll bool `json:"can_read_all_group_messages"`
}
